package darwin_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/isolation"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/usage"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/webaccess"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/webbridge"
)

func TestDarwinWebChild(t *testing.T) {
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

func TestDarwinWebGateway(t *testing.T) {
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
			cmd := exec.CommandContext(ctx, executable, "-test.run=^TestDarwinWebChild$", "--", "--usage-web-child", target.URL)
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
