package test

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/updater"
)

func TestDevelopmentBaselineDoesNotRegress(t *testing.T) {
	for _, tc := range []struct {
		name, exact string
		dirty       bool
		candidates  []string
		want        string
	}{
		{"newer installed release", "", true, []string{"v2026.1009.0", "v2026.1011.2"}, "v2026.1011.2-dev"},
		{"repeated hot install", "", true, []string{"v2026.1009.0", "v2026.1011.2-dev-f1ba29a-dirty"}, "v2026.1011.2-dev"},
		{"newer published release", "", true, []string{"v2026.1009.0", "v2026.1011.2", "v2026.1012.0"}, "v2026.1012.0-dev"},
		{"calendar numeric ordering", "", false, []string{"v2026.930.0", "v2026.1009.0"}, "v2026.1009.0-dev"},
		{"exact clean release", "v2026.1011.2", false, []string{"v2026.1009.0"}, "v2026.1011.2"},
		{"modified exact release", "v2026.1011.2", true, nil, "v2026.1011.2-dev"},
		{"older exact checkout", "v2026.1009.0", false, []string{"v2026.1011.2"}, "v2026.1011.2-dev"},
		{"offline local fallback", "", true, []string{"v2026.1009.0"}, "v2026.1009.0-dev"},
		{"no release information", "", true, []string{"dev", "===SYSTEM===", "invalid"}, "dev"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := updater.DevelopmentBuildVersion(tc.exact, tc.dirty, tc.candidates...); got != tc.want {
				t.Fatalf("version = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestOriginTagsAndLocalFallback(t *testing.T) {
	root := t.TempDir()
	executable := filepath.Join(root, "resolver")
	if runtime.GOOS == "windows" {
		executable += ".exe"
	}
	build := exec.Command("go", "build", "-o", executable, "./scripts/build_version")
	build.Dir = repositoryRootForTestLayout(t)
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build resolver: %v\n%s", err, out)
	}
	git := func(dir string, args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	for _, name := range []string{"origin", "checkout"} {
		dir := filepath.Join(root, name)
		git(root, "init", "--quiet", dir)
		git(dir, "-c", "user.name=Version Test", "-c", "user.email=version@example.invalid", "-c", "commit.gpgsign=false", "commit", "--quiet", "--allow-empty", "-m", "initial")
	}
	origin, checkout := filepath.Join(root, "origin"), filepath.Join(root, "checkout")
	git(origin, "tag", "v2026.930.0")
	git(origin, "tag", "v2026.1023.1")
	git(origin, "tag", "v2099.1.0-rc1")
	git(checkout, "tag", "v2099.1.0")
	git(checkout, "remote", "add", "origin", origin)
	verify := func(want string) {
		t.Helper()
		cmd := exec.Command(executable)
		cmd.Dir = checkout
		out, err := cmd.Output()
		if err != nil {
			t.Fatal(err)
		}
		if got := strings.TrimSpace(string(out)); got != want {
			t.Fatalf("version = %q, want %q", got, want)
		}
	}
	verify("v2026.1023.1-dev")
	git(checkout, "remote", "set-url", "origin", filepath.Join(root, "unreachable"))
	verify("v2099.1.0")
	if err := os.WriteFile(filepath.Join(checkout, "modified"), []byte("dirty"), 0600); err != nil {
		t.Fatal(err)
	}
	verify("v2099.1.0-dev")
}
