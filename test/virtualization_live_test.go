package test

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/tools"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/tooling"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/virtualization"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/virtualization/qemu"
)

func virtualizationState(t *testing.T, env *tools.Env, engine, name string) string {
	t.Helper()
	result, err := callVirtualization(t, context.Background(), env, map[string]any{"action": "list", "engine": engine})
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range result["items"].([]virtualization.Item) {
		if item.Name == name {
			return item.State
		}
	}
	return ""
}

func TestVirtualizationContainersLive(t *testing.T) {
	const image = "alpine:latest"
	for _, engine := range []string{"docker", "podman"} {
		t.Run(engine, func(t *testing.T) {
			if err := exec.Command(engine, "image", "inspect", image).Run(); err != nil {
				t.Skipf("%s with a local %s image is unavailable", engine, image)
			}
			name := "solomon-test-" + strings.ToLower(rand.Text())
			t.Cleanup(func() { _ = exec.Command(engine, "rm", "--force", name).Run() })
			env := &tools.Env{ProjRoot: canonicalTempDir(t), AllowDeferredTools: true}
			run := func(action string, extra map[string]any) map[string]any {
				t.Helper()
				args := map[string]any{"action": action, "engine": engine, "name": name}
				for key, value := range extra {
					args[key] = value
				}
				result, err := callVirtualization(t, context.Background(), env, args)
				if err != nil {
					t.Fatal(err)
				}
				return result
			}
			state := func(want string) {
				t.Helper()
				if got := virtualizationState(t, env, engine, name); got != want {
					t.Fatalf("state %q, want %q", got, want)
				}
			}
			run("create", map[string]any{"image": image, "network": "none", "env": map[string]string{"WORD": "hello there"}, "command": []string{"sh", "-c", "echo \"$WORD\"; exec sleep 300"}, "args": []string{"--init"}})
			state("running")
			result := run("exec", map[string]any{"command": []string{"sh", "-c", "echo inside; exit 3"}})
			if result["exit"] != 3 || result["output"] != "inside\n" {
				t.Fatalf("exec: %v", result)
			}
			if output, _ := run("logs", nil)["output"].(string); !strings.Contains(output, "hello there") {
				t.Fatalf("logs: %q", output)
			}
			if result := run("stats", nil); result["count"] != 1 {
				t.Fatalf("stats: %v", result)
			}
			run("pause", nil)
			state("paused")
			run("resume", nil)
			state("running")
			run("kill", nil)
			state("exited")
			run("remove", nil)
			state("")
		})
	}
}

func TestVirtualizationQEMULive(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("Linux integration")
	}
	if err := qemu.Supported(); err != nil {
		t.Skip(err)
	}
	t.Setenv("SOLOMON_HOME", t.TempDir())
	env := &tools.Env{ProjRoot: canonicalTempDir(t), AllowDeferredTools: true}
	name := testVMName()
	call := func(action string, extra map[string]any) (map[string]any, error) {
		args := map[string]any{"action": action, "engine": "qemu", "name": name}
		for key, value := range extra {
			args[key] = value
		}
		return callVirtualization(t, context.Background(), env, args)
	}
	run := func(action string, extra map[string]any) string {
		t.Helper()
		result, err := call(action, extra)
		if err != nil {
			t.Fatal(err)
		}
		output, _ := result["output"].(string)
		return output
	}
	state := func(want string) {
		t.Helper()
		if got := virtualizationState(t, env, "qemu", name); got != want {
			t.Fatalf("state %q, want %q", got, want)
		}
	}
	base := filepath.Join(env.ProjRoot, "base.img")
	if output, err := exec.Command(qemu.Image, "create", "-q", "-f", "raw", base, "16M").CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, output)
	}
	if _, err := call("create", map[string]any{"image": "base.img", "args": []string{"-no-such-option"}}); err == nil {
		t.Fatal("broken options accepted")
	}
	state("")
	t.Cleanup(func() { _, _ = call("remove", map[string]any{"force": true}) })
	run("create", map[string]any{"image": "base.img", "memoryMB": 64, "cpus": 1, "network": "none"})
	state("running")
	if _, err := call("create", map[string]any{"image": "base.img"}); err == nil {
		t.Fatal("duplicate VM accepted")
	}
	run("pause", nil)
	state("paused")
	if _, err := call("stop", nil); err == nil || !strings.Contains(err.Error(), "resume it first") {
		t.Fatalf("stop of a paused VM: %v", err)
	}
	run("snapshot", map[string]any{"snapshot": "live"})
	run("resume", nil)
	state("running")
	if output := run("snapshots", nil); !strings.Contains(output, "live") {
		t.Fatalf("snapshots: %q", output)
	}
	run("restore", map[string]any{"snapshot": "live"})
	if _, err := call("restore", map[string]any{"snapshot": "missing"}); err == nil {
		t.Fatal("missing snapshot restored")
	}
	run("deleteSnapshot", map[string]any{"snapshot": "live"})
	if output := run("cli", map[string]any{"args": []string{"info", "name"}}); strings.TrimSpace(output) != name {
		t.Fatalf("monitor: %q", output)
	}
	if _, err := call("remove", nil); err == nil {
		t.Fatal("running VM removed without force")
	}
	if _, err := call("stop", map[string]any{"timeoutSeconds": 1}); err == nil || !strings.Contains(err.Error(), "kill") {
		t.Fatalf("stop without a guest system: %v", err)
	}
	run("kill", nil)
	state("stopped")
	run("snapshot", map[string]any{"snapshot": "cold"})
	if output := run("snapshots", nil); !strings.Contains(output, "cold") {
		t.Fatalf("offline snapshots: %q", output)
	}
	run("start", nil)
	state("running")
	run("remove", map[string]any{"force": true})
	state("")
}

func TestVirtualizationFromOrchestrate(t *testing.T) {
	env := &tools.Env{ProjRoot: canonicalTempDir(t), Cfg: config.EmptyRoot()}
	args, _ := json.Marshal(map[string]string{"intent": "list the engines", "source": `package main

import (
	"fmt"
	"sdk"
)

func main() {
	result, err := sdk.Virtualization(sdk.VirtualizationRequest{Action: "status"}, "check the engines")
	if err != nil {
		panic(err)
	}
	for _, item := range result.Items {
		fmt.Println(item.Engine, item.Kind, item.State)
	}
}`})
	value, err := tools.Exec(context.Background(), env, "agent", tooling.Invocation{Name: "orchestrate", Args: args})
	if err != nil {
		t.Fatal(err)
	}
	output, _ := value.(map[string]any)["output"].(string)
	for _, line := range []string{"docker container ", "podman container ", "libvirt vm ", "qemu vm ", "virtualbox vm ", "vmware vm "} {
		if !strings.Contains(output, line) {
			t.Fatalf("missing %q in %q", line, output)
		}
	}
}
