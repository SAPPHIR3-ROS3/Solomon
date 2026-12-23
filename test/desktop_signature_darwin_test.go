package test

import (
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/updater"
)

// The test binary stands in for the desktop: it knows the record too.
func TestInstalledDesktopKeepsItsSignature(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	defer updater.SetDesktopRegistrar(func(_ context.Context, _, cli, target string, _ io.Writer) error {
		return os.Symlink(cli, filepath.Join(filepath.Dir(target), "solomon"))
	})()
	cli := filepath.Join(home, "bin", "solomon")
	source := filepath.Join(home, "build", "Solomon.app")
	binary := filepath.Join(source, "Contents", "MacOS", "solomon-desktop")
	for _, directory := range []string{filepath.Dir(cli), filepath.Dir(binary)} {
		if err := os.MkdirAll(directory, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(self)
	if err != nil {
		t.Fatal(err)
	}
	plist := `<?xml version="1.0"?><plist version="1.0"><dict><key>CFBundleExecutable</key><string>solomon-desktop</string><key>CFBundleIdentifier</key><string>org.solomon.test</string></dict></plist>`
	for path, content := range map[string][]byte{cli: []byte("cli"), binary: data, filepath.Join(source, "Contents", "Info.plist"): []byte(plist)} {
		if err := os.WriteFile(path, content, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	codesign := func(arguments ...string) {
		t.Helper()
		if output, err := exec.Command("/usr/bin/codesign", arguments...).CombinedOutput(); err != nil {
			t.Fatalf("codesign %v: %v\n%s", arguments, err, output)
		}
	}
	codesign("--force", "--sign", "-", source)

	const tag = "v2026.1005.0"
	if err := updater.InstallBuiltDesktop(context.Background(), tag, cli, source, io.Discard); err != nil {
		t.Fatal(err)
	}
	target, err := updater.DesktopExecutablePath(cli)
	if err != nil {
		t.Fatal(err)
	}
	bundle := filepath.Dir(filepath.Dir(filepath.Dir(target)))
	codesign("--verify", "--strict", bundle)
	if got := updater.DesktopCLI(target); got != cli {
		t.Fatalf("recorded CLI %q, want %q", got, cli)
	}

	// An earlier Solomon that installs this desktop leaves its files inside.
	if err := os.Rename(updater.DesktopMarkerPath(target), target+".install.json"); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(cli, filepath.Join(filepath.Dir(target), "solomon")); err != nil {
		t.Fatal(err)
	}
	if _, err := updater.EnsureDesktop(context.Background(), tag, cli, io.Discard); err != nil {
		t.Fatal(err)
	}
	codesign("--verify", "--strict", bundle)
	if got := updater.DesktopCLI(target); got != cli {
		t.Fatalf("recorded CLI after the repair %q, want %q", got, cli)
	}
}
