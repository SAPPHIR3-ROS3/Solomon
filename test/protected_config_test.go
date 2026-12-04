package test

import (
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	agenttools "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/tools"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/mcp"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/paths"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/tooling"
)

func TestFileToolsProtectSolomonConfig(t *testing.T) {
	root := t.TempDir()
	home := filepath.Join(root, "profile")
	if err := os.Mkdir(home, 0700); err != nil {
		t.Fatal(err)
	}
	setSolomonHome(t, home)
	config, err := paths.ConfigPath()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(config, []byte(`user_name = "protectedMarker"`), 0600); err != nil {
		t.Fatal(err)
	}
	env := &agenttools.Env{ProjRoot: root, FileAccess: agenttools.FileAccessSystem, AllowedPaths: []string{config}}
	call := func(tool string, args map[string]any) (any, error) {
		args["intent"] = "Verify config protection"
		raw, err := json.Marshal(args)
		if err != nil {
			t.Fatal(err)
		}
		return execDeferredToolForTest(env, tooling.Invocation{Name: tool, Args: raw})
	}
	for _, tc := range []struct {
		tool string
		args map[string]any
	}{
		{"readFile", map[string]any{"path": config}},
		{"stat", map[string]any{"path": config}},
		{"editFile", map[string]any{"path": config, "newString": "replacement"}},
		{"editFile", map[string]any{"path": config, "delete": true}},
		{"editFile", map[string]any{"path": home, "renameTo": "moved"}},
		{"copyFile", map[string]any{"path": config, "destination": "copy"}},
	} {
		if _, err := call(tc.tool, tc.args); err == nil || !strings.Contains(err.Error(), "use settings") {
			t.Fatalf("%s returned %v", tc.tool, err)
		}
	}
	for name, link := range map[string]func(string, string) error{"symlink": os.Symlink, "hardlink": os.Link} {
		target := filepath.Join(home, name)
		if err := link(config, target); err == nil {
			if _, err := call("readFile", map[string]any{"path": target}); err == nil {
				t.Fatalf("read config through %s", name)
			}
		}
	}
	result, err := call("find", map[string]any{"path": home, "pattern": "protectedMarker"})
	if err != nil {
		t.Fatal(err)
	}
	if output := result.(map[string]any)["output"]; output != "" {
		t.Fatalf("unexpected search output: %v", output)
	}
	if err := os.Remove(config); err != nil {
		t.Fatal(err)
	}
	if _, err := call("createDir", map[string]any{"path": filepath.Join(config, "child")}); err == nil {
		t.Fatal("created a directory at the missing config path")
	}
}

func TestShellRejectsExplicitSolomonConfigTargets(t *testing.T) {
	root := t.TempDir()
	configHome := filepath.Join(root, "profile with spaces")
	if err := os.Mkdir(configHome, 0700); err != nil {
		t.Fatal(err)
	}
	setSolomonHome(t, configHome)
	if err := os.WriteFile(filepath.Join(configHome, "config.toml"), []byte("fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(filepath.Join(configHome, "config.toml"), filepath.Join(root, "alias.txt")); err != nil {
		t.Fatal(err)
	}
	env := &agenttools.Env{ProjRoot: root, FileAccess: agenttools.FileAccessSystem, ParentToolName: "orchestrate"}
	call := func(command string) error {
		raw, err := json.Marshal(map[string]string{"command": command, "intent": "Check shell argument protection"})
		if err != nil {
			t.Fatal(err)
		}
		_, err = execDeferredToolForTest(env, tooling.Invocation{Name: "shell", Args: raw})
		return err
	}
	for _, command := range []string{
		"echo blocked > alias.txt",
		`cd "profile with spaces" && echo blocked > config.toml`,
		`cd "profile with spaces" && cat config.*`,
		`echo blocked > "$SOLOMON_HOME/config.toml"`,
		`echo blocked > "./profile with spaces/config.toml"`,
	} {
		if err := call(command); err == nil || !strings.Contains(err.Error(), "use settings") {
			t.Fatalf("expected protected path rejection, got %v", err)
		}
	}
	if err := call("echo allowed > ordinary.txt"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "ordinary.txt")); err != nil {
		t.Fatal(err)
	}
}

func TestMCPRejectsExplicitSolomonConfigTargets(t *testing.T) {
	root := t.TempDir()
	setSolomonHome(t, root)
	server := newCatalogMCPServer(t, "read_path")
	t.Cleanup(server.Close)
	manager := mcp.NewManager(context.Background(), &mcp.Config{Servers: []mcp.ServerConfig{{
		Name: "test", Type: mcp.TransportStreamableHTTP, URL: server.URL,
	}}}, io.Discard)
	t.Cleanup(func() { _ = manager.Close() })
	env := &agenttools.Env{ProjRoot: root, MCP: manager}
	call := func(raw string) error {
		_, err := execDeferredToolForTest(env, tooling.Invocation{Name: "MCP.test.read_path", Args: json.RawMessage(raw)})
		return err
	}
	if err := call(`{"query":{"paths":["./config.toml"]},"intent":"Test protected arguments"}`); err == nil || !strings.Contains(err.Error(), "use settings") {
		t.Fatalf("expected protected path rejection, got %v", err)
	}
	if err := call(`{"query":{"paths":["./ordinary.txt"]},"intent":"Test ordinary arguments"}`); err != nil {
		t.Fatal(err)
	}
}
