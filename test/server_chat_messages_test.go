package test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	serverruntime "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/server"
	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestServerRuntime_sendChatMessageKeepsServerAlive(t *testing.T) {
	for _, tc := range []struct{ content, title string }{
		{"hello", "hello"},
		{"/home/user/Pictures/Screenshots/Screenshot 2026-10-28.png", "home-user-pictures-screenshots-screenshot-2026-10-28-png"},
	} {
		t.Run(tc.content, func(t *testing.T) {
			content := tc.content
			sse := anthropicSSEBody(
				map[string]any{
					"type": "message_start",
					"message": map[string]any{
						"usage": map[string]any{"input_tokens": 1},
					},
				},
				map[string]any{
					"type":  "content_block_delta",
					"index": 0,
					"delta": map[string]any{"type": "text_delta", "text": "ok"},
				},
				map[string]any{
					"type":  "message_delta",
					"usage": map[string]any{"output_tokens": 1},
					"delta": map[string]any{"stop_reason": "end_turn"},
				},
			)
			provider := newAnthropicMockServer(t, "/v1/messages", nil, sse, 0)
			defer provider.Close()

			server, stop := startServerForTest(t, serverruntime.Options{})
			defer stop()
			home := os.Getenv("SOLOMON_HOME")
			if err := os.WriteFile(filepath.Join(home, "config.toml"), []byte(fmt.Sprintf(`[current]
provider = "test"
model = "claude-test"

[providers.test]
base_url = %q
api_key = "test-key"
api_protocol = "anthropic"
`, provider.URL)), 0o600); err != nil {
				t.Fatal(err)
			}

			projectRoot := t.TempDir()
			projectResponse := postJSONForServerTest(t, server.URL+"/__solomon/projects", map[string]string{"path": projectRoot})
			if projectResponse.StatusCode != http.StatusCreated {
				projectResponse.Body.Close()
				t.Fatalf("create project status = %d", projectResponse.StatusCode)
			}
			var created struct {
				Project struct {
					ID string `json:"id"`
				} `json:"project"`
			}
			decodeServerTestJSON(t, projectResponse, &created)

			chatResponse := postJSONForServerTest(t, server.URL+"/__solomon/projects/"+created.Project.ID+"/chats", map[string]string{})
			if chatResponse.StatusCode != http.StatusCreated {
				chatResponse.Body.Close()
				t.Fatalf("create chat status = %d", chatResponse.StatusCode)
			}
			var createdChat struct {
				ID string `json:"id"`
			}
			decodeServerTestJSON(t, chatResponse, &createdChat)

			body, err := json.Marshal(map[string]string{"content": content})
			if err != nil {
				t.Fatal(err)
			}
			request, err := http.NewRequest(http.MethodPost, server.URL+"/__solomon/projects/"+created.Project.ID+"/chats/"+createdChat.ID+"/messages", bytes.NewReader(body))
			if err != nil {
				t.Fatal(err)
			}
			request.Header.Set("Content-Type", "application/json")
			request.Header.Set("Accept", "text/event-stream")
			client := &http.Client{Timeout: 30 * time.Second}
			response, err := client.Do(request)
			if err != nil {
				t.Fatal(err)
			}
			responseBody, readErr := io.ReadAll(response.Body)
			response.Body.Close()
			if readErr != nil {
				t.Fatal(readErr)
			}
			if response.StatusCode != http.StatusOK {
				t.Fatalf("send message status = %d body=%s", response.StatusCode, responseBody)
			}
			if !bytes.Contains(responseBody, []byte(`"type":"chat_snapshot"`)) {
				t.Fatalf("send message response has no final snapshot: %s", responseBody)
			}
			if !bytes.Contains(responseBody, []byte(`"title":`+strconv.Quote(tc.title))) {
				t.Fatalf("final snapshot has no generated fallback title: %s", responseBody)
			}

			getHealthForTest(t, server.URL)

		})
	}
}

func TestServerRuntime_sendChatMessageWithMCPKeepsServerAlive(t *testing.T) {
	sse := anthropicSSEBody(
		map[string]any{
			"type": "message_start",
			"message": map[string]any{
				"usage": map[string]any{"input_tokens": 1},
			},
		},
		map[string]any{
			"type":  "content_block_delta",
			"index": 0,
			"delta": map[string]any{"type": "text_delta", "text": "ok"},
		},
		map[string]any{
			"type":  "message_delta",
			"usage": map[string]any{"output_tokens": 1},
			"delta": map[string]any{"stop_reason": "end_turn"},
		},
	)
	provider := newAnthropicMockServer(t, "/v1/messages", nil, sse, 0)
	defer provider.Close()

	mcpServer := sdkmcp.NewServer(&sdkmcp.Implementation{Name: "test-mcp", Version: "1"}, nil)
	sdkmcp.AddTool(mcpServer, &sdkmcp.Tool{Name: "ping", Description: "ping"}, func(context.Context, *sdkmcp.CallToolRequest, map[string]any) (*sdkmcp.CallToolResult, struct{}, error) {
		return &sdkmcp.CallToolResult{Content: []sdkmcp.Content{&sdkmcp.TextContent{Text: "pong"}}}, struct{}{}, nil
	})
	mcpHTTP := httptest.NewServer(sdkmcp.NewStreamableHTTPHandler(func(*http.Request) *sdkmcp.Server {
		return mcpServer
	}, nil))
	defer mcpHTTP.Close()

	server, stop := startServerForTest(t, serverruntime.Options{})
	defer stop()
	home := os.Getenv("SOLOMON_HOME")
	if err := os.WriteFile(filepath.Join(home, "config.toml"), []byte(fmt.Sprintf(`[current]
provider = "test"
model = "claude-test"

[providers.test]
base_url = %q
api_key = "test-key"
api_protocol = "anthropic"
`, provider.URL)), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, "mcp.json"), []byte(fmt.Sprintf(`{"mcpServers":{"test":{"type":"streamable-http","url":%q}}}`, mcpHTTP.URL)), 0o600); err != nil {
		t.Fatal(err)
	}

	projectRoot := t.TempDir()
	projectResponse := postJSONForServerTest(t, server.URL+"/__solomon/projects", map[string]string{"path": projectRoot})
	if projectResponse.StatusCode != http.StatusCreated {
		projectResponse.Body.Close()
		t.Fatalf("create project status = %d", projectResponse.StatusCode)
	}
	var created struct {
		Project struct {
			ID string `json:"id"`
		} `json:"project"`
	}
	decodeServerTestJSON(t, projectResponse, &created)

	chatResponse := postJSONForServerTest(t, server.URL+"/__solomon/projects/"+created.Project.ID+"/chats", map[string]string{})
	if chatResponse.StatusCode != http.StatusCreated {
		chatResponse.Body.Close()
		t.Fatalf("create chat status = %d", chatResponse.StatusCode)
	}
	var createdChat struct {
		ID string `json:"id"`
	}
	decodeServerTestJSON(t, chatResponse, &createdChat)

	body := bytes.NewBufferString(`{"content":"hello"}`)
	request, err := http.NewRequest(http.MethodPost, server.URL+"/__solomon/projects/"+created.Project.ID+"/chats/"+createdChat.ID+"/messages", body)
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "text/event-stream")
	response, err := (&http.Client{Timeout: 30 * time.Second}).Do(request)
	if err != nil {
		t.Fatal(err)
	}
	responseBody, readErr := io.ReadAll(response.Body)
	response.Body.Close()
	if readErr != nil {
		t.Fatal(readErr)
	}
	if response.StatusCode != http.StatusOK {
		t.Fatalf("send message status = %d body=%s", response.StatusCode, responseBody)
	}
	getHealthForTest(t, server.URL)
}

func TestServerRuntime_sendChatMessageWithNativeToolKeepsServerAlive(t *testing.T) {
	first := anthropicSSEBody(
		map[string]any{
			"type": "message_start",
			"message": map[string]any{
				"usage": map[string]any{"input_tokens": 1},
			},
		},
		map[string]any{
			"type":  "content_block_start",
			"index": 0,
			"content_block": map[string]any{
				"type": "tool_use",
				"id":   "toolu_list",
				"name": "listSubAgents",
			},
		},
		map[string]any{
			"type":  "content_block_delta",
			"index": 0,
			"delta": map[string]any{"type": "input_json_delta", "partial_json": `{}`},
		},
		map[string]any{
			"type":  "message_delta",
			"usage": map[string]any{"output_tokens": 1},
			"delta": map[string]any{"stop_reason": "tool_use"},
		},
	)
	second := anthropicSSEBody(
		map[string]any{
			"type": "message_start",
			"message": map[string]any{
				"usage": map[string]any{"input_tokens": 1},
			},
		},
		map[string]any{
			"type":  "content_block_delta",
			"index": 0,
			"delta": map[string]any{"type": "text_delta", "text": "done"},
		},
		map[string]any{
			"type":  "message_delta",
			"usage": map[string]any{"output_tokens": 1},
			"delta": map[string]any{"stop_reason": "end_turn"},
		},
	)
	var providerCalls atomic.Int32
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if respondToAnthropicTitle(w, r) {
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		if providerCalls.Add(1) == 1 {
			_, _ = io.WriteString(w, first)
			return
		}
		_, _ = io.WriteString(w, second)
	}))
	defer provider.Close()

	server, stop := startServerForTest(t, serverruntime.Options{})
	defer stop()
	home := os.Getenv("SOLOMON_HOME")
	if err := os.WriteFile(filepath.Join(home, "config.toml"), []byte(fmt.Sprintf(`[current]
provider = "test"
model = "claude-test"

[providers.test]
base_url = %q
api_key = "test-key"
api_protocol = "anthropic"
`, provider.URL)), 0o600); err != nil {
		t.Fatal(err)
	}

	projectRoot := t.TempDir()
	projectResponse := postJSONForServerTest(t, server.URL+"/__solomon/projects", map[string]string{"path": projectRoot})
	if projectResponse.StatusCode != http.StatusCreated {
		projectResponse.Body.Close()
		t.Fatalf("create project status = %d", projectResponse.StatusCode)
	}
	var created struct {
		Project struct {
			ID string `json:"id"`
		} `json:"project"`
	}
	decodeServerTestJSON(t, projectResponse, &created)

	chatResponse := postJSONForServerTest(t, server.URL+"/__solomon/projects/"+created.Project.ID+"/chats", map[string]string{})
	if chatResponse.StatusCode != http.StatusCreated {
		chatResponse.Body.Close()
		t.Fatalf("create chat status = %d", chatResponse.StatusCode)
	}
	var createdChat struct {
		ID string `json:"id"`
	}
	decodeServerTestJSON(t, chatResponse, &createdChat)

	request, err := http.NewRequest(http.MethodPost, server.URL+"/__solomon/projects/"+created.Project.ID+"/chats/"+createdChat.ID+"/messages", bytes.NewBufferString(`{"content":"hello"}`))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "text/event-stream")
	response, err := (&http.Client{Timeout: 5 * time.Second}).Do(request)
	if err != nil {
		t.Fatal(err)
	}
	responseBody, readErr := io.ReadAll(response.Body)
	response.Body.Close()
	if readErr != nil {
		t.Fatal(readErr)
	}
	if response.StatusCode != http.StatusOK {
		t.Fatalf("send message status = %d body=%s", response.StatusCode, responseBody)
	}
	if providerCalls.Load() < 2 {
		t.Fatalf("provider calls = %d, want at least 2", providerCalls.Load())
	}
	if !bytes.Contains(responseBody, []byte(`"type":"tool_result"`)) || !bytes.Contains(responseBody, []byte(`"id":"toolu_list"`)) || !bytes.Contains(responseBody, []byte(`missing tool intent`)) {
		t.Fatalf("rejected native tool call did not get a terminal SSE result: %s", responseBody)
	}
	getHealthForTest(t, server.URL)
}

func respondToAnthropicTitle(w http.ResponseWriter, r *http.Request) bool {
	var request struct {
		Stream bool `json:"stream"`
	}
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return true
	}
	if request.Stream {
		return false
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = io.WriteString(w, `{"content":[{"type":"text","text":"Test chat"}]}`)
	return true
}
