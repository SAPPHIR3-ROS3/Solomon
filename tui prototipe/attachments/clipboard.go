package attachments

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"solomon-tui-prototypes/daemon"
)

func desktopClipboard(ctx context.Context) (daemon.Image, error) {
	dir, err := os.MkdirTemp("", "solomon-paste-")
	if err != nil {
		return daemon.Image{}, err
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, "clipboard.png")
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.CommandContext(ctx, "osascript", "-e", "on run argv\nset targetFile to open for access POSIX file (item 1 of argv) with write permission\ntry\nset eof targetFile to 0\nwrite (the clipboard as «class PNGf») to targetFile\nclose access targetFile\non error messageText\nclose access targetFile\nerror messageText\nend try\nend run", path)
	case "windows":
		script := "Add-Type -AssemblyName System.Windows.Forms; $image = [Windows.Forms.Clipboard]::GetImage(); if ($null -eq $image) { exit 1 }; try { $image.Save('" + strings.ReplaceAll(path, "'", "''") + "', [Drawing.Imaging.ImageFormat]::Png) } finally { $image.Dispose() }"
		cmd = exec.CommandContext(ctx, "powershell", "-NoProfile", "-NonInteractive", "-STA", "-Command", script)
	default:
		return daemon.Image{}, fmt.Errorf("clipboard images are unavailable on this platform")
	}
	if err := cmd.Run(); err != nil {
		return daemon.Image{}, fmt.Errorf("cannot read clipboard image: %w", err)
	}
	images, _, err := ReadPaths(fmt.Sprintf("%q", path))
	if err != nil || len(images) != 1 {
		return daemon.Image{}, fmt.Errorf("cannot read clipboard image: %v", err)
	}
	return images[0], nil
}
