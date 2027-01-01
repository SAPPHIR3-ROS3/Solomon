package test

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"solomon/internal/agent/tools"
	solomonmcp "solomon/internal/mcp"
	"solomon/internal/sandbox/compile"
	"solomon/internal/tooling"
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
	t.Setenv("GOROOT", t.TempDir())
	t.Setenv("GOWORK", filepath.Join(t.TempDir(), "missing.work"))
	wasm, err := compile.BuildWASM(compile.Options{Source: "package main\nfunc main() {}\n"})
	if err != nil {
		t.Fatal(err)
	}
	if len(wasm) < 4 || string(wasm[:4]) != "\x00asm" {
		t.Fatal("expected a compiled WASM module")
	}
}
