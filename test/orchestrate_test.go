package test

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/tools"
	solomonmcp "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/mcp"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/sandbox/compile"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/tooling"
)

func TestAgentModeBlocksDirectMCP(t *testing.T) {
	mgr := solomonmcp.NewManagerWithRemoteTools([]solomonmcp.RemoteTool{{
		OpenAIName:  "MCP.github.create_issue",
		ServerName:  "github",
		ToolName:    "create_issue",
		Description: "Create issue",
		Schema:      map[string]any{"type": "object", "properties": map[string]any{}},
	}})
	env := &tools.Env{MCP: mgr}
	_, err := tools.Exec(context.Background(), env, "agent", tooling.Invocation{
		Name: "MCP.github.create_issue",
		Args: json.RawMessage(`{"intent":"test direct MCP guard"}`),
	})
	if err == nil {
		t.Fatal("expected direct MCP tool to be blocked in agent mode")
	}
	if !strings.Contains(err.Error(), "not available") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestOrchestrateSelectsProjectToolchain(t *testing.T) {
	// Neither a globally pinned old release nor an unrelated workspace may
	// override the toolchain selected from Solomon's embedded go.mod.
	t.Setenv("GOTOOLCHAIN", "go1.27.0")
	t.Setenv("GOWORK", filepath.Join(t.TempDir(), "missing.work"))
	root, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}
	wasm, err := compile.BuildWASM(compile.Options{
		Source:     "package main\nfunc main() {}\n",
		ModuleRoot: root,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(wasm) < 4 || string(wasm[:4]) != "\x00asm" {
		t.Fatal("expected a compiled WASM module")
	}
}
