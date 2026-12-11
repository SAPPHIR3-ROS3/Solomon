package windows_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/isolation"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/usage"
)

func TestUsageWindowsNative(t *testing.T) {
	root := t.TempDir()
	private := t.TempDir()
	t.Setenv("SOLOMON_HOME", private)
	secret := filepath.Join(private, "config.toml")
	if err := os.WriteFile(secret, []byte("private-data"), 0600); err != nil {
		t.Fatal(err)
	}
	run := func(script string) (string, error) {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		ctx = usage.WithPolicy(ctx, usage.Policy{Level: "ask-execution", Backend: "internal", Root: root, Files: "workspace"})
		cmd := exec.CommandContext(ctx, filepath.Join(os.Getenv("SystemRoot"), "System32", "cmd.exe"), "/d", "/c", script)
		cmd.Dir = root
		close, err := isolation.Prepare(ctx, cmd, false)
		if err != nil {
			return "", err
		}
		defer close()
		data, err := isolation.CombinedOutput(cmd)
		return string(data), err
	}
	out, err := run("echo allowed>result.txt & type result.txt")
	if err != nil || !strings.Contains(out, "allowed") {
		t.Fatalf("AppContainer workspace: %v\n%s", err, out)
	}
	if _, err := os.Stat(filepath.Join(root, "result.txt")); err != nil {
		t.Fatal(err)
	}
	if out, err := run(`type "` + secret + `"`); err == nil || strings.Contains(out, "private-data") {
		t.Fatalf("private file accessible: %v %s", err, out)
	}
}
