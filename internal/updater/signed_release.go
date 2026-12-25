package updater

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"runtime"
	"strings"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/networkhttp"
)

//go:embed release_key.pem
var releaseSigningKey []byte

func VerifyCurrentSignedRelease(ctx context.Context, version string) error {
	return verifyCurrentSignedExecutable(ctx, version, "solomon", "solomon-standalone")
}

func verifyCurrentSignedExecutable(ctx context.Context, version string, prefixes ...string) error {
	path, err := os.Executable()
	if err != nil {
		return err
	}
	if runtime.GOOS == "linux" {
		path = "/proc/self/exe"
	}
	return verifySignedReleaseFile(ctx, path, version, prefixes...)
}

func verifySignedReleaseFile(ctx context.Context, path, version string, prefixes ...string) error {
	tag, manifest, err := currentSignedManifest(ctx, version)
	if err != nil {
		return err
	}

	executable, err := os.Open(path)
	if err != nil {
		return err
	}
	defer executable.Close()
	hash := sha256.New()
	if _, err := io.Copy(hash, executable); err != nil {
		return err
	}
	for _, prefix := range prefixes {
		asset := fmt.Sprintf("%s-%s-%s-%s", prefix, tag, runtime.GOOS, runtime.GOARCH)
		if runtime.GOOS == "windows" {
			asset += ".exe"
		}
		if digest, exists := expectedChecksum(string(manifest), asset); exists && digest == hex.EncodeToString(hash.Sum(nil)) {
			return nil
		}
	}
	return fmt.Errorf("the running executable does not match the signed release")
}

func currentSignedManifest(ctx context.Context, version string) (string, []byte, error) {
	if IsNightlyTag(version) {
		return nightlySignedManifest(ctx, version)
	}
	tag := releaseBase(version)
	if version != "" && (tag == "" || tag != "v"+strings.TrimPrefix(version, "v")) {
		return "", nil, fmt.Errorf("a published Solomon build is required")
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()

	if err := githubAPIGate(); err != nil {
		return "", nil, err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, latestReleaseAPI, nil)
	if err != nil {
		return "", nil, err
	}
	applyGitHubAPIHeaders(request)
	request.Header.Set("Cache-Control", "no-cache")
	resp, err := networkhttp.DefaultClient.Do(request)
	if err != nil {
		return "", nil, fmt.Errorf("check current release online: %w", err)
	}
	defer resp.Body.Close()
	if err := observeRateLimit(resp); err != nil {
		return "", nil, err
	}
	var latest releaseJSON
	if resp.StatusCode != http.StatusOK {
		return "", nil, fmt.Errorf("check current release online: HTTP %d", resp.StatusCode)
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&latest); err != nil {
		return "", nil, fmt.Errorf("read current release: %w", err)
	}
	if version == "" {
		tag = releaseBase(latest.TagName)
		if tag == "" || tag != latest.TagName {
			return "", nil, fmt.Errorf("invalid authorized release tag")
		}
	}
	if latest.TagName != tag {
		return "", nil, fmt.Errorf("build %s is not the currently authorized release", tag)
	}

	manifest, _, err := downloadSignedManifest(ctx, tag)
	if err != nil {
		return "", nil, err
	}
	return tag, manifest, nil
}

func nightlySignedManifest(ctx context.Context, tag string) (string, []byte, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	latest, err := latestNightlyTag(ctx)
	if err != nil {
		return "", nil, fmt.Errorf("check current release online: %w", err)
	}
	if latest != tag {
		return "", nil, fmt.Errorf("build %s is not the currently authorized release", tag)
	}
	manifest, _, err := downloadSignedManifest(ctx, tag)
	if err != nil {
		return "", nil, err
	}
	return tag, manifest, nil
}

func downloadSignedManifest(ctx context.Context, tag string) (manifest, signature []byte, err error) {
	manifest, err = downloadReleaseProof(ctx, tag, checksumsAsset, 1<<20)
	if err != nil {
		return nil, nil, err
	}
	signature, err = downloadReleaseProof(ctx, tag, checksumsAsset+".sig", ed25519.SignatureSize)
	if err != nil {
		return nil, nil, err
	}
	return manifest, signature, VerifyManifestSignature(manifest, signature)
}

func downloadReleaseProof(ctx context.Context, tag, asset string, limit int64) ([]byte, error) {
	resp, err := httpDownload(ctx, releaseDownloadURL(tag, asset))
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("download %s: HTTP %d", asset, resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("release proof %s is too large", asset)
	}
	return data, nil
}
