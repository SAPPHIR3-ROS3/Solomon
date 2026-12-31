package test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/tools"
	solomonmcp "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/mcp"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/tooling"
)

func TestSearchToolsListsDeferredMCPTools(t *testing.T) {
	mgr := solomonmcp.NewManagerWithRemoteTools([]solomonmcp.RemoteTool{{
		OpenAIName:  "MCP.github.create_issue",
		ServerName:  "github",
		ToolName:    "create_issue",
		Description: "Create a GitHub issue",
		Schema:      map[string]any{"type": "object", "properties": map[string]any{"title": map[string]any{"type": "string"}}},
	}})
	env := &tools.Env{MCP: mgr}
	raw, err := json.Marshal(map[string]string{"query": "mcp", "intent": "discover MCP tools"})
	if err != nil {
		t.Fatal(err)
	}
	out, err := tools.Exec(context.Background(), env, "agent", tooling.Invocation{Name: "searchTools", Args: raw})
	if err != nil {
		t.Fatal(err)
	}
	m, ok := out.(map[string]any)
	if !ok {
		t.Fatalf("unexpected type %T", out)
	}
	list, ok := m["tools"].([]map[string]string)
	if !ok {
		t.Fatalf("tools: %#v", m["tools"])
	}
	found := false
	for _, e := range list {
		if e["name"] == "MCP.github.create_issue" && e["origin_mode"] == "deferred" && e["sdk_call"] == "sdk.mcp.create_issue(intent string, args sdk.mcp.create_issue_args) (json.RawMessage, error)" {
			if e["parameters"] != "" || strings.Contains(e["args_type"], "Intent") || !strings.Contains(e["args_type"], "Title *string") {
				t.Fatalf("unexpected MCP arguments: %#v", e)
			}
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("MCP tool missing from searchTools: %#v", list)
	}
}
