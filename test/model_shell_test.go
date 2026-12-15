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

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/tools"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/prompt"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/tooling"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/usage"
)

func TestModelShellIgnoresLoginShell(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix model shell selection")
	}
	t.Setenv("SHELL", "/nonexistent/zsh")
	root := t.TempDir()
	ctx := context.Background()
	env := &tools.Env{ProjRoot: root, FileAccess: "workspace", Cfg: config.EmptyRoot(), AllowDeferredTools: true, ParentToolName: "orchestrate"}
	args := json.RawMessage(`{"command":"printf '%s\\n' --include=*.go \"$0\"","intent":"Check unmatched glob handling","trueshell":true}`)
	result, err := tools.Exec(ctx, env, "agent", tooling.Invocation{Name: "shell", Args: args})
	if err != nil {
		t.Fatal(err)
	}
	expected := "/bin/sh"
	for _, path := range []string{"/bin/bash", "/usr/bin/bash"} {
		if _, err := exec.LookPath(path); err == nil {
			expected = path
			break
		}
	}
	output := result.(map[string]any)
	if output["exit"] != 0 || output["output"] != "--include=*.go\n"+expected+"\n" {
		t.Fatalf("unexpected shell result: %v", output)
	}
	rendered, err := prompt.RenderAgent(prompt.Data{WorkspaceAbsolutePath: root})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(rendered, "Effective shell: "+expected+"\n") {
		t.Fatalf("agent prompt did not report shell %q", expected)
	}
	if got := tools.NewShellCommand(ctx, root, "exit").Path; got != "/nonexistent/zsh" {
		t.Fatalf("user shell changed to %q", got)
	}
}

func TestSandboxGitHubCLIAuthHint(t *testing.T) {
	command := "printf '%s\\n' 'gh: Requires authentication (HTTP 401)' >&2; exit 1"
	switch runtime.GOOS {
	case "linux":
		if _, err := exec.LookPath("bwrap"); err != nil {
			t.Skip("Bubblewrap unavailable")
		}
	case "windows":
		t.Setenv("SHELL", filepath.Join(os.Getenv("SystemRoot"), "System32", "cmd.exe"))
		command = "echo gh: Requires authentication (HTTP 401) & exit /b 1"
	default:
		t.Skip("requires Bubblewrap or Windows AppContainer")
	}
	root := t.TempDir()
	t.Setenv("SOLOMON_HOME", t.TempDir())
	ctx := usage.WithPolicy(context.Background(), usage.Policy{
		Level: "ask-execution", Backend: "internal", Root: root, Files: "workspace",
	})
	env := &tools.Env{ProjRoot: root, FileAccess: "workspace", Cfg: config.EmptyRoot(), AllowDeferredTools: true, ParentToolName: "orchestrate"}
	args, err := json.Marshal(map[string]string{"command": command, "intent": "Simulate a GitHub CLI authentication error"})
	if err != nil {
		t.Fatal(err)
	}
	result, err := tools.Exec(ctx, env, "agent", tooling.Invocation{Name: "shell", Args: args})
	if err != nil {
		t.Fatal(err)
	}
	data := result.(map[string]any)
	output := data["output"].(string)
	if data["exit"] != 1 || !strings.HasPrefix(output, "gh: Requires authentication (HTTP 401)") ||
		!strings.Contains(output, "system keyring") || !strings.Contains(output, "trueshell=true") {
		t.Fatalf("unexpected shell result: %v", data)
	}
}
