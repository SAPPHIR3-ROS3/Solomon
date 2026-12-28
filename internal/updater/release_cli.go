package updater

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
)

func DownloadReleaseCLI(ctx context.Context, tag, path string, progress io.Writer) error {
	manifest, _, err := ReleaseManifest(ctx, tag)
	if err != nil {
		return err
	}
	asset := fmt.Sprintf("solomon-%s-%s-%s", tag, runtime.GOOS, runtime.GOARCH)
	if runtime.GOOS == "windows" {
		asset += ".exe"
	}
	digest, ok := expectedChecksum(string(manifest), asset)
	if !ok {
		return fmt.Errorf("release %s has no %s", tag, asset)
	}
	response, err := httpDownload(ctx, releaseDownloadURL(tag, asset))
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("download %s: HTTP %d", asset, response.StatusCode)
	}
	stage, err := os.CreateTemp(filepath.Dir(path), ".download-*")
	if err != nil {
		return err
	}
	defer os.Remove(stage.Name())
	if progress == nil {
		progress = io.Discard
	}
	_, err = io.Copy(stage, trackDownload(response.Body, response.ContentLength, progress))
	if closeErr := stage.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	if actual, err := fileSHA256Hex(stage.Name()); err != nil || actual != digest {
		return fmt.Errorf("the download of %s does not match the signed release", asset)
	}
	if err := os.Chmod(stage.Name(), 0o755); err != nil {
		return err
	}
	return os.Rename(stage.Name(), path)
}
