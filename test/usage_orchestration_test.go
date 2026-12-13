package test

import (
	"context"
	"encoding/json"
	"os/exec"
	"runtime"
	"strings"
	"testing"
	"time"

	agenttools "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/tools"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/tooling"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/usage"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/webaccess"
)

func TestUsageOrchestrateShell(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("Linux integration")
	}
	for _, backend := range []string{"internal", "docker"} {
		t.Run(backend, func(t *testing.T) {
			if backend == "docker" {
				if err := exec.Command("docker", "info").Run(); err != nil {
					t.Skip("Docker unavailable")
				}
			}
			root := t.TempDir()
			approvals := 0
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			ctx = usage.WithPolicy(ctx, usage.Policy{Level: "ask-execution", Backend: backend, Root: root, Files: "workspace", Approve: func(_ context.Context, req usage.Request) error {
				approvals++
				if !req.Host || req.ParentTool != "orchestrate" || req.ToolCallID != "parent" {
					t.Errorf("wrong host approval: %+v", req)
				}
				return nil
			}})
			env := &agenttools.Env{ProjRoot: root, FileAccess: "workspace", Cfg: config.EmptyRoot(), ParentToolCallID: "parent"}
			for _, host := range []bool{false, true} {
				source := `package main
import("fmt";"sdk")
func main(){ output,err:=sdk.Shell("printf orchestrated","verify shell isolation",` + map[bool]string{false: "false", true: "true"}[host] + `);if err!=nil{panic(err)};fmt.Println(output)}`
				args, _ := json.Marshal(map[string]string{"source": source, "intent": "verify Usage orchestration"})
				value, err := agenttools.Exec(ctx, env, "agent", tooling.Invocation{Name: "orchestrate", ToolCallID: "parent", Args: args})
				if err != nil {
					t.Fatal(err)
				}
				result := value.(map[string]any)
				output, _ := result["output"].(string)
				if result["ok"] != true || !strings.Contains(strings.TrimSpace(output), "orchestrated") {
					t.Fatalf("orchestrate failed: %+v", result)
				}
			}
			if approvals != 1 {
				t.Fatalf("host approvals %d", approvals)
			}
		})
	}
}

func TestWindowsHostWebConflictFailsBeforeApproval(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows host policy")
	}
	root := t.TempDir()
	approvals := 0
	ctx := webaccess.WithPolicy(context.Background(), "ask-new-links", nil)
	ctx = usage.WithPolicy(ctx, usage.Policy{
		Level: "ask-execution", Backend: "internal", Root: root, Files: "workspace",
		Approve: func(_ context.Context, req usage.Request) error {
			approvals++
			if !req.Host {
				t.Error("sandbox command requested host approval")
			}
			return nil
		},
	})
	env := &agenttools.Env{ProjRoot: root, FileAccess: "workspace", Cfg: config.EmptyRoot(), AllowDeferredTools: true, ParentToolName: "orchestrate"}
	args := json.RawMessage(`{"command":"echo host-ok","intent":"Verify the host boundary","trueshell":true}`)
	result, err := agenttools.Exec(ctx, env, "agent", tooling.Invocation{Name: "shell", Args: args})
	if err != nil {
		t.Fatal(err)
	}
	output, _ := result.(map[string]any)["output"].(string)
	if approvals != 1 || !strings.Contains(output, "host-ok") {
		t.Fatalf("host execution approvals=%d output=%q", approvals, output)
	}
}
