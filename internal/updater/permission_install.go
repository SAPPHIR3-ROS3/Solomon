package updater

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"runtime"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agentpermissions"
)

func InstallPermissionHelper(ctx context.Context, output io.Writer) error {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	tag, manifest, err := currentSignedManifest(ctx, "")
	if err != nil {
		return err
	}
	asset := fmt.Sprintf("solomonh-%s-%s-%s", tag, runtime.GOOS, runtime.GOARCH)
	if runtime.GOOS == "windows" {
		asset += ".exe"
	}
	digest, exists := expectedChecksum(string(manifest), asset)
	if !exists {
		fmt.Fprintf(output, "Agent Permissions unchanged: release %s has no signed %s helper.\n", tag, runtime.GOOS)
		return nil
	}
	if installed, err := agentpermissions.InstalledHelper(); err == nil {
		if actual, err := fileSHA256Hex(installed); err == nil && actual == digest {
			return nil
		}
	}
	response, err := httpDownload(ctx, releaseDownloadURL(tag, asset))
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
	actual, err := fileSHA256Hex(staged.Name())
	if err != nil || actual != digest {
		return fmt.Errorf("permission helper download does not match the signed release")
	}
	fmt.Fprintln(output, "Installing the signed solomonh helper requires administrator authorization.")
	if err := installProtectedPermissionHelper(ctx, staged.Name(), actual, false, output); err != nil {
		return err
	}
	installed, err := agentpermissions.InstalledHelper()
	if err != nil {
		return err
	}
	if installedDigest, err := fileSHA256Hex(installed); err != nil || installedDigest != digest {
		return fmt.Errorf("installed permission helper does not match the signed release")
	}
	fmt.Fprintln(output, "Signed solomonh helper installed.")
	return nil
}
