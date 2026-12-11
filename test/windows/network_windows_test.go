package windows_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/isolation"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/usage"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/webaccess"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/webbridge"
)

func TestWindowsWebChild(t *testing.T) {
	for i, arg := range os.Args {
		if arg == "--usage-web-child" {
			if err := webbridge.RunRequest(context.Background(), os.Args[i+1:], os.Stdout); err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(2)
			}
			os.Exit(0)
		}
	}
}

func TestWindowsWebGateway(t *testing.T) {
	root := t.TempDir()
	t.Setenv("SOLOMON_HOME", t.TempDir())
	var calls atomic.Int32
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { calls.Add(1); fmt.Fprint(w, "approved-body") }))
	defer target.Close()
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for _, mode := range []string{"none", "ask"} {
		t.Run(mode, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			approvals := 0
			ctx = webaccess.WithPolicy(ctx, mode, func(_ context.Context, req webaccess.Request, _ string) error {
				approvals++
				if req.URL != target.URL+"/" {
					t.Errorf("wrong target %s", req.URL)
				}
				return nil
			})
			ctx = usage.WithPolicy(ctx, usage.Policy{Level: "ask-execution", Backend: "internal", Root: root, Files: "workspace"})
			cmd := exec.CommandContext(ctx, executable, "-test.run=^TestWindowsWebChild$", "--", "--usage-web-child", target.URL)
			cmd.Dir = root
			close, err := isolation.Prepare(ctx, cmd, false)
			if err != nil {
				t.Fatal(err)
			}
			defer close()
			before := calls.Load()
			out, err := isolation.CombinedOutput(cmd)
			if mode == "none" {
				if err == nil || calls.Load() != before {
					t.Fatalf("blocked Web escaped: %v %s", err, out)
				}
			} else {
				if err != nil || !strings.Contains(string(out), "approved-body") || approvals != 1 {
					t.Fatalf("gateway: %v approvals=%d output=%s", err, approvals, out)
				}
			}
		})
	}
}

func TestWindowsExternalFiles(t *testing.T) {
	root := t.TempDir()
	outside := filepath.Join(t.TempDir(), "outside.txt")
	if err := os.WriteFile(outside, []byte("external-content"), 0600); err != nil {
		t.Fatal(err)
	}
	run := func(timeout time.Duration, script string) (string, error) {
		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		defer cancel()
		ctx = usage.WithPolicy(ctx, usage.Policy{Level: "ask-execution", Backend: "internal", Root: root, Files: "workspace"})
		cmd := exec.CommandContext(ctx, filepath.Join(os.Getenv("SystemRoot"), "System32", "cmd.exe"), "/d", "/c", script)
		cmd.Dir = root
		close, err := isolation.Prepare(ctx, cmd, false)
		if err != nil {
			return "", err
		}
		defer close()
		out, err := isolation.CombinedOutput(cmd)
		return string(out), err
	}
	if out, err := run(15*time.Second, `type "`+outside+`"`); err == nil || strings.Contains(out, "external-content") {
		t.Fatalf("external file escaped: %v %s", err, out)
	}
}

func TestWindowsHostRequiresEnforcedWebPolicy(t *testing.T) {
	ctx := webaccess.WithPolicy(context.Background(), "ask", nil)
	ctx = usage.WithPolicy(ctx, usage.Policy{Level: "ask-execution", Backend: "internal", Root: t.TempDir(), Files: "workspace"})
	cmd := exec.CommandContext(ctx, "cmd.exe", "/c", "echo unsafe-host")
	if close, err := isolation.Prepare(ctx, cmd, true); err == nil {
		close()
		t.Fatal("unrestricted Windows host command bypasses managed Web")
	}
}
