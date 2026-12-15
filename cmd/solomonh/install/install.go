// Package install puts the Agent Permissions helper (solomonh) in its
// protected location: the signed release build, or one built from the
// checkout for local testing. It also verifies helpers against the release.
package install

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"runtime"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/cmd/solomonh/agentpermissions"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/updater"
)

// PermissionHelper installs the current release's signed helper unless the
// installed helper already matches it. Replacing it needs administrator
// authorization.
func PermissionHelper(ctx context.Context, output io.Writer) error {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	tag, manifest, err := updater.CurrentSignedManifest(ctx)
	if err != nil {
		return err
	}
	asset := fmt.Sprintf("solomonh-%s-%s-%s", tag, runtime.GOOS, runtime.GOARCH)
	if runtime.GOOS == "windows" {
		asset += ".exe"
	}
	digest, exists := updater.ManifestChecksum(manifest, asset)
	if !exists {
		fmt.Fprintf(output, "Agent Permissions unchanged: release %s has no signed %s helper.\n", tag, runtime.GOOS)
		return nil
	}
	if installed, err := agentpermissions.InstalledHelper(); err == nil {
		if actual, err := updater.FileSHA256(installed); err == nil && actual == digest {
			return nil
		}
	}
	response, err := updater.DownloadReleaseAsset(ctx, tag, asset)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("download %s: HTTP %d", asset, response.StatusCode)
	}
	staged, err := os.CreateTemp("", "solomonh-*")
	if err != nil {
		return err
	}
	defer os.Remove(staged.Name())
	size, writeErr := io.Copy(staged, io.LimitReader(response.Body, (128<<20)+1))
	closeErr := staged.Close()
	if writeErr != nil {
		return writeErr
	}
	if closeErr != nil {
		return closeErr
	}
	if size > 128<<20 {
		return fmt.Errorf("permission helper exceeds the download size limit")
	}
	actual, err := updater.FileSHA256(staged.Name())
	if err != nil || actual != digest {
		return fmt.Errorf("permission helper download does not match the signed release")
	}
	fmt.Fprintln(output, "Installing the signed solomonh helper requires administrator authorization.")
	if err := installProtected(ctx, staged.Name(), actual, false, output); err != nil {
		return err
	}
	installed, err := agentpermissions.InstalledHelper()
	if err != nil {
		return err
	}
	if installedDigest, err := updater.FileSHA256(installed); err != nil || installedDigest != digest {
		return fmt.Errorf("installed permission helper does not match the signed release")
	}
	fmt.Fprintln(output, "Signed solomonh helper installed.")
	return nil
}
