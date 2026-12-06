package test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	sandboxparent "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/sandbox/parent"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/search"
	serverruntime "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/server"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/webaccess"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/webfetch"
	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"
)

func sendSurfaceGUIMessage(t *testing.T, serverURL, projectID, chatID string, content string, approvedLinks map[string]bool) []byte {
	t.Helper()
	body, err := json.Marshal(map[string]string{"content": content, "webAccess": "ask-new-links"})
	if err != nil {
		t.Fatal(err)
	}
	request, err := http.NewRequest(http.MethodPost, serverURL+"/__solomon/projects/"+projectID+"/chats/"+chatID+"/messages", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "text/event-stream")
	// The first GUI request may initialize the MCP adapters and compile the
	// orchestrated turn. Keep the test bounded, but leave enough time for a
	// loaded Linux CI runner to complete that setup.
	response, err := (&http.Client{Timeout: 60 * time.Second}).Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("GUI message status=%d", response.StatusCode)
	}
	type readResult struct {
		body []byte
		err  error
	}
	done := make(chan readResult, 1)
	go func() { body, err := io.ReadAll(response.Body); done <- readResult{body, err} }()
	approvals := serverURL + "/__solomon/web-access/pending?" + url.Values{"project": {projectID}, "chat": {chatID}}.Encode()
	client := &http.Client{Timeout: 5 * time.Second}
	timer := time.NewTicker(20 * time.Millisecond)
	defer timer.Stop()
	for {
		select {
		case result := <-done:
			if result.err != nil {
				t.Fatal(result.err)
			}
			return result.body
		case <-timer.C:
			pendingResponse, err := client.Get(approvals)
			if err != nil {
				t.Fatal(err)
			}
			var pending []webaccess.Pending
			decodeServerTestJSON(t, pendingResponse, &pending)
			for _, approval := range pending {
				if approval.URL == "" || !approval.Reusable {
					t.Fatalf("expected reusable URL approval, got %+v", approval.Request)
				}
				payload, err := json.Marshal(map[string]string{"id": approval.ID, "action": "link"})
				if err != nil {
					t.Fatal(err)
				}
				approve, err := http.NewRequest(http.MethodPost, approvals, bytes.NewReader(payload))
				if err != nil {
					t.Fatal(err)
				}
				approve.Header.Set("Origin", serverURL)
				approve.Header.Set("Content-Type", "application/json")
				acknowledged, err := client.Do(approve)
				if err != nil {
					t.Fatal(err)
				}
				body, _ := io.ReadAll(acknowledged.Body)
				acknowledged.Body.Close()
				if acknowledged.StatusCode == http.StatusConflict && bytes.Contains(body, []byte("no longer pending")) {
					continue
				}
				if acknowledged.StatusCode != http.StatusNoContent {
					t.Fatalf("approval status=%d: %s", acknowledged.StatusCode, body)
				}
				if approvedLinks[approval.URL] {
					t.Fatalf("requested approval again for %s", approval.URL)
				}
				approvedLinks[approval.URL] = true
			}
		}
	}
}

func TestWebPermissionGUIChatUsesSearchAdaptersAndDirectFetch(t *testing.T) {
	sandboxparent.CloseGlobal()
	t.Cleanup(sandboxparent.CloseGlobal)
	var pageVisits atomic.Int32
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		pageVisits.Add(1)
		fmt.Fprintf(w, "Direct content %s", r.URL.Path)
	}))
	defer target.Close()
	var (
		exaSearchCalls      atomic.Int32
		parallelSearchCalls atomic.Int32
		exaFetchCalls       atomic.Int32
		parallelFetchCalls  atomic.Int32
		providerCalls       atomic.Int32
	)
	exaMCP := sdkmcp.NewServer(&sdkmcp.Implementation{Name: "exa-surface", Version: "1"}, nil)
	addSurfaceMCPTool(exaMCP, search.ExaSearchToolName, `{"results":[{"title":"Exa GUI result","url":"https://example.com/exa-gui","highlights":["Exa GUI excerpt"]}]}`, &exaSearchCalls)
	addSurfaceMCPTool(exaMCP, webfetch.ExaFetchToolName, "# Exa GUI\nURL: https://example.com/exa-gui\n\nExa GUI content.", &exaFetchCalls)
	exaHTTP := httptest.NewServer(sdkmcp.NewStreamableHTTPHandler(func(*http.Request) *sdkmcp.Server { return exaMCP }, &sdkmcp.StreamableHTTPOptions{Stateless: true}))
	t.Cleanup(exaHTTP.Close)

	parallelMCP := sdkmcp.NewServer(&sdkmcp.Implementation{Name: "parallel-surface", Version: "1"}, nil)
	addSurfaceMCPTool(parallelMCP, search.ParallelSearchToolName, `{"results":[{"title":"Parallel GUI result","url":"https://example.com/parallel-gui","excerpts":["Parallel GUI excerpt"]}]}`, &parallelSearchCalls)
	addSurfaceMCPTool(parallelMCP, webfetch.ParallelFetchToolName, `{"results":[{"url":"https://example.com/parallel-gui","title":"Parallel GUI page","full_content":"Parallel GUI content."}]}`, &parallelFetchCalls)
	parallelHTTP := httptest.NewServer(sdkmcp.NewStreamableHTTPHandler(func(*http.Request) *sdkmcp.Server { return parallelMCP }, &sdkmcp.StreamableHTTPOptions{Stateless: true}))
	t.Cleanup(parallelHTTP.Close)

	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("decode provider request: %v", err)
			return
		}
		if len(bytes.TrimSpace(body)) == 0 {
			// A cancelled/deferred title request can arrive after the chat run
			// has completed. It is outside the surface under test.
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{"content": []map[string]any{{"type": "text", "text": "GUI title"}}})
			return
		}
		var request map[string]any
		if err := json.Unmarshal(body, &request); err != nil {
			t.Errorf("decode provider request: %v", err)
			return
		}
		stream, _ := request["stream"].(bool)
		if !stream {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{"content": []map[string]any{{"type": "text", "text": "GUI title"}}})
			return
		}
		call := providerCalls.Add(1)
		w.Header().Set("Content-Type", "text/event-stream")
		if call%2 == 0 {
			_, _ = io.WriteString(w, surfaceAnthropicFinalSSE(fmt.Sprintf("GUI adapter run %d complete", call/2)))
			return
		}
		action := (call - 1) / 2
		switch action {
		case 0:
			_, _ = io.WriteString(w, surfaceAnthropicToolSSE("orchestrate", "gui-orchestrate-1", map[string]any{
				"source": surfaceWebOrchestrateSource("search", "GUI Exa search", "GUI Exa search"),
				"intent": "GUI Exa search through orchestrate",
			}))
		case 1:
			_, _ = io.WriteString(w, surfaceAnthropicToolSSE("orchestrate", "gui-orchestrate-2", map[string]any{
				"source": surfaceWebOrchestrateSource("search", "GUI Parallel search", "GUI Parallel search"),
				"intent": "GUI Parallel search through orchestrate",
			}))
		case 2:
			_, _ = io.WriteString(w, surfaceAnthropicToolSSE("orchestrate", "gui-orchestrate-3", map[string]any{
				"source": surfaceWebOrchestrateSource("fetch", target.URL+"/exa-gui", "GUI Exa fetch"),
				"intent": "GUI Exa fetch through orchestrate",
			}))
		case 3:
			_, _ = io.WriteString(w, surfaceAnthropicToolSSE("orchestrate", "gui-orchestrate-4", map[string]any{
				"source": surfaceWebOrchestrateSource("fetch", target.URL+"/parallel-gui", "GUI Parallel fetch"),
				"intent": "GUI Parallel fetch through orchestrate",
			}))
		default:
			t.Errorf("unexpected streamed provider call %d", call)
			_, _ = io.WriteString(w, surfaceAnthropicFinalSSE("unexpected"))
		}
	}))
	t.Cleanup(provider.Close)

	server, stop := startServerForTest(t, serverruntime.Options{})
	defer stop()
	home := os.Getenv("SOLOMON_HOME")
	configBody := fmt.Sprintf(`web_search_engine = "internal"

[current]
provider = "test"
model = "claude-test"

[providers.test]
base_url = %q
api_key = "test-key"
api_protocol = "anthropic"
`, provider.URL)
	if err := os.WriteFile(filepath.Join(home, "config.toml"), []byte(configBody), 0o600); err != nil {
		t.Fatal(err)
	}
	mcpBody := fmt.Sprintf(`{"mcpServers":{"exa-web":{"type":"streamable-http","url":%q,"internal":true,"adapter":"exa"},"parallel-web":{"type":"streamable-http","url":%q,"internal":true,"adapter":"parallel"}}}`, exaHTTP.URL, parallelHTTP.URL)
	if err := os.WriteFile(filepath.Join(home, "mcp.json"), []byte(mcpBody), 0o600); err != nil {
		t.Fatal(err)
	}
	projectID, chatID := createServerTestChat(t, server.URL)

	approvedLinks := make(map[string]bool)
	for i, prompt := range []string{"GUI search one", "GUI search two", "GUI fetch one", "GUI fetch two"} {
		body := sendSurfaceGUIMessage(t, server.URL, projectID, chatID, prompt, approvedLinks)
		if !bytes.Contains(body, []byte(`"type":"chat_snapshot"`)) {
			t.Fatalf("GUI response %d has no final snapshot: %s", i+1, body)
		}
		wantAdapter := []string{search.ExaAdapterName, search.ParallelAdapterName, "Direct content /exa-gui", "Direct content /parallel-gui"}[i]
		if !bytes.Contains(body, []byte(wantAdapter)) {
			t.Fatalf("GUI response %d does not contain adapter %q: %s", i+1, wantAdapter, body)
		}
	}
	for _, link := range []string{exaHTTP.URL + "/", parallelHTTP.URL + "/", target.URL + "/exa-gui", target.URL + "/parallel-gui"} {
		if !approvedLinks[link] {
			t.Errorf("missing approval for %s", link)
		}
	}
	if providerCalls.Load() != 8 {
		t.Fatalf("streamed provider calls=%d, want 8", providerCalls.Load())
	}
	if exaSearchCalls.Load() != 1 || parallelSearchCalls.Load() != 1 || exaFetchCalls.Load() != 0 || parallelFetchCalls.Load() != 0 || pageVisits.Load() != 2 {
		t.Fatalf("GUI adapter calls: exa search=%d fetch=%d; parallel search=%d fetch=%d; direct visits=%d", exaSearchCalls.Load(), exaFetchCalls.Load(), parallelSearchCalls.Load(), parallelFetchCalls.Load(), pageVisits.Load())
	}
}
