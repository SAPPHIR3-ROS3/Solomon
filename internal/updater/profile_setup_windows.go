//go:build windows

package updater

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/childproc"
)

// UpdateShellProfile refreshes the PowerShell functions the installer added.
func UpdateShellProfile(ctx context.Context, progress io.Writer) error {
	if ctx == nil {
		ctx = context.Background()
	}
	resp, err := httpDownload(ctx, installPS1RawURL)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("download install.ps1: %s", resp.Status)
	}
	tmp, err := os.CreateTemp("", "solomon-install-*.ps1")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	ok := false
	defer func() {
		tmp.Close()
		if !ok {
			os.Remove(tmpPath)
		}
	}()
	if _, err := io.Copy(tmp, resp.Body); err != nil {
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	ok = true
	cmd := childproc.CommandContext(ctx, windowsPowerShellExe(), "-NoProfile", "-ExecutionPolicy", "Bypass", "-File", tmpPath, "-ProfileOnly")
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		return err
	}
	if progress != nil {
		fmt.Fprintln(progress, "PowerShell profile updated.")
	}
	return nil
}
