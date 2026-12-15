package windows_test

import (
	"context"
	"crypto/rand"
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
	"golang.org/x/sys/windows"
)

func TestWindowsWebChild(t *testing.T) {
	for i, arg := range os.Args {
		if arg == "--permission-pipe-child" {
			name, err := windows.UTF16PtrFromString(os.Args[i+1])
			if err == nil {
				var handle windows.Handle
				handle, err = windows.CreateFile(name, windows.GENERIC_READ|windows.GENERIC_WRITE, 0, nil, windows.OPEN_EXISTING, 0, 0)
				if err == nil {
					_ = windows.CloseHandle(handle)
					os.Exit(0)
				}
			}
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
		if arg == "--usage-web-child" {
			if err := webbridge.RunRequest(context.Background(), os.Args[i+1:], os.Stdout); err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(2)
			}
			os.Exit(0)
		}
	}
}

func TestWindowsFullAccessWithManagedWebExcludesHostPipes(t *testing.T) {
	startFilterService(t)
	name := `\\.\pipe\solomon-permission-test-` + rand.Text()
	path, err := windows.UTF16PtrFromString(name)
	if err != nil {
		t.Fatal(err)
	}
	pipe, err := windows.CreateNamedPipe(path, windows.PIPE_ACCESS_DUPLEX, 0, 2, 4096, 4096, 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer windows.CloseHandle(pipe)
	pipe2, err := windows.CreateNamedPipe(path, windows.PIPE_ACCESS_DUPLEX, 0, 2, 4096, 4096, 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer windows.CloseHandle(pipe2)
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	t.Setenv("SOLOMON_HOME", t.TempDir())
	run := func(restricted bool) ([]byte, error) {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		ctx = usage.WithPolicy(ctx, usage.Policy{Level: "full", Backend: "internal", Root: root, Files: "workspace"})
		if restricted {
			ctx = webaccess.WithPolicy(ctx, "ask-new-links", nil)
		}
		cmd := exec.CommandContext(ctx, executable, "-test.run=^TestWindowsWebChild$", "--", "--permission-pipe-child", name)
		cmd.Dir = root
		close, err := isolation.PrepareShell(ctx, cmd, false, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer close()
		return isolation.CombinedOutput(cmd)
	}
	if out, err := run(true); err != nil {
		t.Fatalf("Full access with managed Web could not reach host pipe: %v: %s", err, out)
	}
	_ = windows.DisconnectNamedPipe(pipe)
	if out, err := run(false); err != nil {
		t.Fatalf("unrestricted Full access could not reach the same pipe: %v: %s", err, out)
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
	cmd := exec.CommandContext(ctx, "cmd.exe", "/c", "echo host-with-proxy")
	t.Setenv("SOLOMON_WFP_PIPE", `\\.\pipe\solomon-wfp-missing-`+rand.Text())
	if _, err := isolation.Prepare(ctx, cmd, true); err == nil || !strings.Contains(err.Error(), "SolomonWFP") {
		t.Fatalf("host execution without the WFP service was not refused: %v", err)
	}
	startFilterService(t)
	cmd = exec.CommandContext(ctx, "cmd.exe", "/c", "echo host-with-proxy")
	close, err := isolation.Prepare(ctx, cmd, true)
	if err != nil {
		t.Fatalf("host execution with managed Web failed: %v", err)
	}
	defer close()
	joined := strings.ToLower(strings.Join(cmd.Env, "\n"))
	if !strings.Contains(joined, "http_proxy=http://127.0.0.1:") || !strings.Contains(joined, "all_proxy=socks5h://127.0.0.1:") {
		t.Fatalf("missing proxy env on Windows host command: %s", joined)
	}
}

func TestWindowsShellPermissionMatrix(t *testing.T) {
	startFilterService(t)
	root := t.TempDir()
	t.Setenv("SOLOMON_HOME", t.TempDir())
	for _, tc := range []struct {
		name, usage, web string
		explicitHost     bool
		sandbox, reject  bool
	}{
		{"full-unrestricted-host", "full", "", false, false, false},
		{"full-web-none", "full", "none", false, false, false},
		{"full-web-ask", "full", "ask", false, false, false},
		{"full-web-ask-new-links", "full", "ask-new-links", false, false, false},
		{"full-explicit-host-managed-web", "full", "ask-new-links", true, false, false},
		{"ask-execution-host-managed-web", "ask-execution", "ask", true, false, false},
		{"ask-execution-unrestricted-host", "ask-execution", "", true, false, false},
		{"ask-first-host", "ask", "", true, false, true},
		{"read-only-shell", "read-only", "", false, false, true},
		{"read-only-host", "read-only", "", true, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			ctx = usage.WithPolicy(ctx, usage.Policy{Level: tc.usage, Backend: "internal", Root: root, Files: "workspace"})
			if tc.web != "" {
				ctx = webaccess.WithPolicy(ctx, tc.web, nil)
			}
			cmd := exec.CommandContext(ctx, filepath.Join(os.Getenv("SystemRoot"), "System32", "cmd.exe"), "/c", "echo cli-ran")
			cmd.Dir = root
			close, err := isolation.PrepareShell(ctx, cmd, tc.explicitHost, nil)
			if tc.reject {
				if err == nil {
					close()
					t.Fatal("command target was allowed")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			defer close()
			if restricted := cmd.SysProcAttr != nil && cmd.SysProcAttr.Token != 0; restricted != (tc.sandbox || tc.web != "") {
				t.Fatalf("restricted token = %v, want %v", restricted, tc.sandbox || tc.web != "")
			}
			if out, err := isolation.CombinedOutput(cmd); err != nil || !strings.Contains(string(out), "cli-ran") {
				t.Fatalf("native shell execution: %v: %s", err, out)
			}
		})
	}
}
