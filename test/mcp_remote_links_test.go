package test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/mcp"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/webaccess"
	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestRemoteMCPArgumentsCheckLinks(t *testing.T) {
	var calls int
	mcpServer := sdkmcp.NewServer(&sdkmcp.Implementation{Name: "links", Version: "1"}, nil)
	sdkmcp.AddTool(mcpServer, &sdkmcp.Tool{Name: "fetch", Description: "fetch"}, func(context.Context, *sdkmcp.CallToolRequest, map[string]any) (*sdkmcp.CallToolResult, struct{}, error) {
		calls++
		return &sdkmcp.CallToolResult{Content: []sdkmcp.Content{&sdkmcp.TextContent{Text: "ok"}}}, struct{}{}, nil
	})
	handler := sdkmcp.NewStreamableHTTPHandler(func(*http.Request) *sdkmcp.Server { return mcpServer }, &sdkmcp.StreamableHTTPOptions{Stateless: true})
	httpServer := httptest.NewServer(handler)
	t.Cleanup(httpServer.Close)
	mgr := mcp.NewManager(context.Background(), &mcp.Config{Servers: []mcp.ServerConfig{{
		Name: "remote",
		Type: mcp.TransportStreamableHTTP,
		URL:  httpServer.URL,
	}}}, io.Discard)
	t.Cleanup(func() { _ = mgr.Close() })

	var mu sync.Mutex
	var got []string
	ctx := webaccess.WithPolicy(context.Background(), "ask", func(_ context.Context, request webaccess.Request, _ string) error {
		mu.Lock()
		got = append(got, request.URL)
		mu.Unlock()
		return nil
	})
	if _, err := mgr.CallTool(ctx, "MCP.remote.fetch", json.RawMessage(`{"intent":"read a page","note":"see https://example.com/docs and hxxps://files[.]example.com/a plus www.cdn.example.com/b"}`)); err != nil {
		t.Fatal(err)
	}
	if calls != 1 {
		t.Fatalf("tool calls = %d", calls)
	}
	mu.Lock()
	defer mu.Unlock()
	want := map[string]bool{
		"https://example.com/docs":      false,
		"https://files.example.com/a":   false,
		"https://www.cdn.example.com/b": false,
	}
	for _, link := range got {
		if _, ok := want[link]; ok {
			want[link] = true
		}
	}
	for link, seen := range want {
		if !seen {
			t.Fatalf("missing %s in %v", link, got)
		}
	}
}
