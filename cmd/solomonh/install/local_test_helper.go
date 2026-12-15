package install

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/cmd/solomonh/agentpermissions"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/updater"
)

// LocalTestHelper builds the helper from the current checkout and installs it
// with a protected marker that lets only this build skip release verification.
func LocalTestHelper(ctx context.Context, output io.Writer) error {
	if runtime.GOOS != "linux" && runtime.GOOS != "windows" {
		return fmt.Errorf("the unsigned helper test mode is available only on Linux and Windows")
	}
	stage, err := os.MkdirTemp("", "solomonh-local-test-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	path := filepath.Join(stage, "solomonh")
	if runtime.GOOS == "windows" {
		path += ".exe"
	}
	build := exec.CommandContext(ctx, "go", "build", "-trimpath", "-ldflags=-X main.version="+agentpermissions.LocalTestHelperVersion, "-o", path, "./cmd/solomonh")
	build.Stdout, build.Stderr = output, output
	if err := build.Run(); err != nil {
		return err
	}
	digest, err := updater.FileSHA256(path)
	if err != nil {
		return err
	}
	fmt.Fprintln(output, "Installing an unsigned local test helper requires administrator authorization.")
	if err := installProtected(ctx, path, digest, true, TerminalElevation, output); err != nil {
		return err
	}
	installed, err := agentpermissions.InstalledHelper()
	if err != nil {
		return err
	}
	if !agentpermissions.IsLocalTestHelper(installed) {
		return fmt.Errorf("the installed helper does not match the protected test marker")
	}
	fmt.Fprintln(output, "Unsigned local test helper installed.")
	return nil
}
