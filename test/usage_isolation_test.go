package test

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/cmd/solomonh/agentpermissions"
	agenttools "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/tools"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/isolation"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/tooling"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/usage"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/webaccess"
)

func TestUsagePolicy(t *testing.T) {
	policy := config.CompiledAgentPermissionPolicy()
	for _, value := range []string{"read-only", "ask", "ask-execution"} {
		if _, err := policy.ResolveUsage(value); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := policy.ResolveUsage("full"); err == nil {
		t.Fatal("maximum did not reject full")
	}
	state := agentpermissions.State{Files: "workspace", MaxFiles: "workspace"}
	next, err := state.WithPermission("usage", "read-only", false)
	if err != nil || next.Policy().Usage != "read-only" || next.Policy().MaxUsage != "read-only" || next.Previous != state.Digest() {
		t.Fatalf("lower maximum: %+v %v", next, err)
	}
	for _, value := range []string{"internal", "docker", "podman"} {
		if _, err := state.WithPermission("backend", value, true); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := state.WithPermission("backend", "unknown", true); err == nil {
		t.Fatal("accepted unknown backend")
	}
}

func TestUsageBlocksAndApprovesExactAction(t *testing.T) {
	root := t.TempDir()
	env := &agenttools.Env{ProjRoot: root, FileAccess: "workspace", AllowDeferredTools: true, ParentToolName: "orchestrate", ParentToolCallID: "parent"}
	invocation := tooling.Invocation{Name: "createDir", ToolCallID: "child", Args: json.RawMessage(`{"path":"created","intent":"create directory"}`)}
	ctx := usage.WithPolicy(context.Background(), usage.Policy{Level: "read-only"})
	if _, err := agenttools.Exec(ctx, env, "agent", invocation); err == nil {
		t.Fatal("read only allowed a mutation")
	}
	if _, err := os.Stat(filepath.Join(root, "created")); !os.IsNotExist(err) {
		t.Fatal("mutation executed")
	}
	count := 0
	ctx = usage.WithPolicy(context.Background(), usage.Policy{Level: "ask", Approve: func(_ context.Context, req usage.Request) error {
		count++
		if req.ToolCallID != "parent" || req.ParentTool != "orchestrate" || string(req.Arguments) != string(invocation.Args) {
			t.Fatalf("wrong approval: %+v", req)
		}
		return nil
	}})
	if _, err := agenttools.Exec(ctx, env, "agent", invocation); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("approval count %d", count)
	}
	host := usage.WithPolicy(context.Background(), usage.Policy{Level: "ask-execution", Approve: func(_ context.Context, req usage.Request) error { count++; return nil }})
	if err := usage.Check(host, usage.Request{Host: false}); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatal("sandbox action asked")
	}
	if err := usage.Check(host, usage.Request{Host: true}); err != nil {
		t.Fatal(err)
	}
	if count != 2 {
		t.Fatal("host execution did not ask")
	}
	if err := usage.Check(ctx, usage.Request{Host: true}); err == nil {
		t.Fatal("ask first allowed host escape")
	}
}

func TestUsageBrokerDecision(t *testing.T) {
	var broker webaccess.Broker
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() {
		done <- broker.UsageApprover("chat")(ctx, usage.Request{Tool: "shell", Arguments: json.RawMessage(`{"command":"pwd"}`), Host: true})
	}()
	var pending []webaccess.Pending
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		pending = broker.Pending("chat")
		if len(pending) > 0 {
			break
		}
		time.Sleep(time.Millisecond)
	}
	if len(pending) != 1 || pending[0].Kind != "usage" || !pending[0].Host {
		t.Fatalf("pending %+v", pending)
	}
	if err := broker.Decide("other", pending[0].ID, "once", ""); err == nil {
		t.Fatal("cross-chat approval accepted")
	}
	if err := broker.Decide("chat", pending[0].ID, "link", ""); err == nil {
		t.Fatal("reusable Usage grant accepted")
	}
	if err := broker.Decide("chat", pending[0].ID, "once", ""); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if err := broker.Decide("chat", pending[0].ID, "once", ""); err == nil {
		t.Fatal("approval replay accepted")
	}
}

func TestUsageIsolationRuntime(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("Linux runtime integration")
	}
	for _, backend := range []string{"internal", "docker", "podman"} {
		t.Run(backend, func(t *testing.T) {
			binary := backend
			if backend == "internal" {
				binary = "bwrap"
			}
			if _, err := exec.LookPath(binary); err != nil {
				t.Skipf("%s unavailable", binary)
			}
			if backend != "internal" {
				if err := exec.Command(backend, "info").Run(); err != nil {
					t.Skipf("%s unavailable", backend)
				}
			}
			root := t.TempDir()
			outside := t.TempDir()
			sentinel := filepath.Join(outside, "secret")
			if err := os.WriteFile(sentinel, []byte("outside"), 0600); err != nil {
				t.Fatal(err)
			}
			t.Setenv("SOLOMON_UNRELATED_SECRET", "hidden")
			script := `test "$SOLOMON_TEST_VALUE" = injected; test -z "${SOLOMON_UNRELATED_SECRET:-}"; printf sandbox-ok; printf allowed > result; test ! -e ` + sentinel + `; test ! -e /run/docker.sock; test ! -e /proc/1/root` + sentinel
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			ctx = usage.WithPolicy(ctx, usage.Policy{Level: "ask-execution", Backend: backend, Root: root, Files: "workspace"})
			cmd := exec.CommandContext(ctx, "/bin/sh", "-ec", script)
			cmd.Dir = root
			close, err := isolation.Prepare(ctx, cmd, false, map[string]string{"SOLOMON_TEST_VALUE": "injected"})
			if err != nil {
				t.Fatal(err)
			}
			defer close()
			out, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("%s: %v\n%s", backend, err, out)
			}
			if string(out) != "sandbox-ok" {
				t.Fatalf("output %q", out)
			}
			data, err := os.ReadFile(filepath.Join(root, "result"))
			if err != nil || strings.TrimSpace(string(data)) != "allowed" {
				t.Fatalf("workspace mutation: %q %v", data, err)
			}
		})
	}
}

func TestUsageIsolationFilesScope(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("Linux integration")
	}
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
			home := t.TempDir()
			setSolomonHome(t, home)
			t.Setenv("HOME", home)
			attached := filepath.Join(home, "attachment")
			secret := filepath.Join(home, "config.toml")
			if err := os.WriteFile(attached, []byte("attachment"), 0600); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(secret, []byte("secret"), 0600); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(root, "project"), []byte("workspace"), 0600); err != nil {
				t.Fatal(err)
			}
			for _, files := range []string{"none", "workspace", "user", "system"} {
				t.Run(files, func(t *testing.T) {
					script := `test ! -e ` + secret + `; test "$(cat ` + attached + `)" = attachment; printf attachment > ` + attached + `; `
					if files == "user" || files == "system" {
						script += `test "$HOME" = "` + home + `"; `
					} else {
						script += `test "$HOME" != "` + home + `"; `
					}
					if files == "none" {
						script += `test ! -e project`
					} else {
						script += `test "$(cat project)" = workspace`
					}
					ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
					defer cancel()
					ctx = usage.WithPolicy(ctx, usage.Policy{Level: "ask-execution", Backend: backend, Root: root, Files: files, Allowed: []string{attached}})
					cmd := exec.CommandContext(ctx, "/bin/sh", "-ec", script)
					cmd.Dir = root
					close, err := isolation.Prepare(ctx, cmd, false, map[string]string{"SOLOMON_TEST_VALUE": "injected"})
					if err != nil {
						t.Fatal(err)
					}
					defer close()
					out, err := isolation.CombinedOutput(cmd)
					if err != nil {
						t.Fatalf("%s %s: %v\n%s", backend, files, err, out)
					}
				})
			}
		})
	}
}

func TestUsageCannotApproveThroughAgentWebRequests(t *testing.T) {
	called := false
	ctx := webaccess.WithPolicy(context.Background(), "ask", func(context.Context, webaccess.Request, string) error { called = true; return nil })
	for _, path := range []string{"/__solomon/web-access/pending", "/__solomon/agent-permissions", "/__solomon/projects/project/chats/chat/permissions", "/__solomon/projects/project/chats/chat/messages"} {
		if err := webaccess.Check(ctx, webaccess.Request{URL: "http://127.0.0.1:8080" + path}); err == nil {
			t.Fatalf("agent can reach control API %s", path)
		}
	}
	if called {
		t.Fatal("reserved API was offered as an approvable site")
	}
}
