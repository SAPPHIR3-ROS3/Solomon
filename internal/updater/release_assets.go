package updater

import (
	"context"
	"crypto/ed25519"
	"crypto/x509"
	"encoding/pem"
	"fmt"
	"net/http"
	"time"
)

// Signed-release primitives for other executables published with Solomon,
// such as the Agent Permissions helper in cmd/solomonh.

// SignedManifest returns the verified checksum manifest of the current
// release. A non-empty version must name that release.
func SignedManifest(ctx context.Context, version string) (string, []byte, error) {
	return currentSignedManifest(ctx, version)
}

// CurrentSignedManifest returns the current release tag and its verified
// checksum manifest.
func CurrentSignedManifest(ctx context.Context) (string, []byte, error) {
	return currentSignedManifest(ctx, "")
}

// ReleaseManifest returns the verified checksum manifest of one release, which
// need not be the current one, with its signature.
func ReleaseManifest(ctx context.Context, tag string) (manifest, signature []byte, err error) {
	if !IsReleaseTag(tag) {
		return nil, nil, fmt.Errorf("%q is not a published Solomon release", tag)
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	return downloadSignedManifest(ctx, tag)
}

// IsReleaseTag reports whether tag has the exact form of a release tag, which
// is also safe in a file name.
func IsReleaseTag(tag string) bool {
	return tag != "" && releaseBase(tag) == tag || IsNightlyTag(tag)
}

// VerifyManifestSignature checks a checksum manifest against the release key.
func VerifyManifestSignature(manifest, signature []byte) error {
	block, _ := pem.Decode(releaseSigningKey)
	if block == nil {
		return fmt.Errorf("invalid release verification key")
	}
	key, err := x509.ParsePKIXPublicKey(block.Bytes)
	if err != nil {
		return err
	}
	public, ok := key.(ed25519.PublicKey)
	if !ok || !ed25519.Verify(public, manifest, signature) {
		return fmt.Errorf("invalid release manifest signature")
	}
	return nil
}

// FileSHA256 returns the hex SHA-256 of a file.
func FileSHA256(path string) (string, error) { return fileSHA256Hex(path) }

// DownloadReleaseAsset fetches one asset of a release.
func DownloadReleaseAsset(ctx context.Context, tag, asset string) (*http.Response, error) {
	return httpDownload(ctx, releaseDownloadURL(tag, asset))
}
