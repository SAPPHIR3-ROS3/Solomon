package test

import (
	"os/exec"
	"runtime"
	"strings"
	"testing"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/musl"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/updater"
)

func TestDesktopAssetMatchesTheSystemLibrary(t *testing.T) {
	// The ldd of musl fails for --version, but names its library.
	output, _ := exec.Command("ldd", "--version").CombinedOutput()
	if len(output) == 0 {
		t.Skip("ldd is not available")
	}
	want := strings.Contains(string(output), "musl")
	if musl.System() != want {
		t.Fatalf("musl system: %v, ldd says %v", musl.System(), want)
	}
	asset, err := updater.DesktopAssetName("v2026.1005.0", "linux", runtime.GOARCH)
	if err != nil || strings.HasSuffix(asset, "-musl") != want {
		t.Fatalf("desktop asset %q, %v", asset, err)
	}
}
