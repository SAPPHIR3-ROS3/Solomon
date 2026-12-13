package test

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"runtime"
	"sync/atomic"
	"testing"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/isolation"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/usage"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/webaccess"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/webbridge"
)

func TestUsageWebChild(t *testing.T) {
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

func TestUsageIsolationWebPolicy(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("Linux integration")
	}
	var hits atomic.Int32
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { hits.Add(1); fmt.Fprint(w, "approved-body") }))
	defer target.Close()
	for _, backend := range []string{"internal", "docker"} {
		t.Run(backend, func(t *testing.T) {
			if backend == "docker" {
				ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				defer cancel()
				if err := exec.CommandContext(ctx, "docker", "info").Run(); err != nil {
					t.Skipf("Docker engine unavailable: %v", err)
				}
			}
			root := t.TempDir()
			var approvals atomic.Int32
			run := func(mode, script string) (string, error) {
				timeout := 15 * time.Second
				if script == "exec sleep 60" {
					timeout = time.Second
				}
				ctx, cancel := context.WithTimeout(context.Background(), timeout)
				defer cancel()
				ctx = webaccess.WithPolicy(ctx, mode, func(_ context.Context, req webaccess.Request, _ string) error {
					if req.URL != target.URL+"/" {
						t.Errorf("wrong target %s", req.URL)
					}
					approvals.Add(1)
					return nil
				})
				ctx = usage.WithPolicy(ctx, usage.Policy{Level: "ask-execution", Backend: backend, Root: root, Files: "workspace"})
				cmd := exec.CommandContext(ctx, "/bin/sh", "-ec", script)
				cmd.Dir = root
				close, err := isolation.Prepare(ctx, cmd, false)
				if err != nil {
					return "", err
				}
				defer close()
				var stdout, stderr bytes.Buffer
				cmd.Stdout, cmd.Stderr = &stdout, &stderr
				err = isolation.Start(cmd)
				if err == nil {
					err = cmd.Wait()
				}
				close()
				if backend == "docker" {
					name := ""
					for i, arg := range cmd.Args {
						if arg == "--name" && i+1 < len(cmd.Args) {
							name = cmd.Args[i+1]
						}
					}
					inspect, stop := context.WithTimeout(context.Background(), 3*time.Second)
					if probe := exec.CommandContext(inspect, "docker", "inspect", name).Run(); probe == nil {
						t.Errorf("sandbox container remained after execution: %s", name)
					}
					stop()
				}
				if err != nil && stderr.Len() > 0 {
					err = fmt.Errorf("%w: %s", err, stderr.String())
				}
				return stdout.String(), err
			}
			bridge := `/tmp/solomon-tools/solomon -test.run='^TestUsageWebChild$' -- --usage-web-child ` + target.URL
			before := hits.Load()
			if out, err := run("none", bridge); err == nil {
				t.Fatalf("blocked Web succeeded: %s", out)
			}
			if hits.Load() != before {
				t.Fatal("blocked request reached server")
			}
			if out, err := run("ask", bridge); err != nil || out != "approved-body" {
				t.Fatalf("broker request: %q %v", out, err)
			}
			if approvals.Load() != 1 {
				t.Fatalf("approvals %d", approvals.Load())
			}
			if _, err := exec.LookPath("curl"); err == nil {
				before = hits.Load()
				out, err := run("ask", "curl --max-time 2 --noproxy '*' "+target.URL)
				if err == nil {
					t.Fatalf("direct network bypassed broker: %q", out)
				}
				if hits.Load() != before {
					t.Fatal("direct request escaped isolation")
				}
			}
			out, err := run("ask", "exec sleep 60")
			if err == nil {
				t.Fatalf("timeout did not cancel: %s", out)
			}
		})
	}
}
