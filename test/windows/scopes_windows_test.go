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

func TestWindowsFilesNoneAndAttachments(t *testing.T) {
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	private := t.TempDir()
	t.Setenv("SOLOMON_HOME", private)
	attached := filepath.Join(private, "attachment.txt")
	neighbor := filepath.Join(private, "neighbor.txt")
	workspace := filepath.Join(root, "workspace.txt")
	for _, path := range []string{attached, neighbor, workspace} {
		if err := os.WriteFile(path, []byte("scoped-content"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, path := range []string{attached, neighbor, workspace} {
		t.Run(filepath.Base(path), func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			ctx = usage.WithPolicy(ctx, usage.Policy{Level: "ask-execution", Backend: "internal", Root: root, Files: "none", Allowed: []string{attached}})
			cmd := exec.CommandContext(ctx, executable, "-test.run=^TestWindowsProcessChild$", "--", "--read-file-child", path)
			cmd.Dir = root
			close, err := isolation.Prepare(ctx, cmd, false)
			if err != nil {
				t.Fatal(err)
			}
			defer close()
			out, err := isolation.CombinedOutput(cmd)
			if path == attached {
				if err != nil || !strings.Contains(string(out), "scoped-content") {
					t.Fatalf("attachment inaccessible: %v %s", err, out)
				}
			} else if err == nil || strings.Contains(string(out), "scoped-content") {
				t.Fatalf("unapproved file accessible: %v %s", err, out)
			}
		})
	}
}
