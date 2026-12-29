package test

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/auth/openai/codex"
	serverruntime "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/server"
)

func setForTest[T any](t *testing.T, target *T, value T) {
	t.Helper()
	previous := *target
	*target = value
	t.Cleanup(func() { *target = previous })
}

func chatSuggestion(t *testing.T, chatURL string) string {
	t.Helper()
	response, err := (&http.Client{Timeout: 10 * time.Second}).Get(chatURL + "/suggestion")
	if err != nil {
		t.Fatal(err)
	}
	var body struct{ Suggestion string }
	decodeServerTestJSON(t, response, &body)
	return body.Suggestion
}

func sendForSuggestion(t *testing.T, chatURL, content string) {
	t.Helper()
	body, _ := json.Marshal(map[string]string{"content": content, "surface": "web"})
	response, err := (&http.Client{Timeout: 20 * time.Second}).Post(chatURL+"/messages", "application/json", strings.NewReader(string(body)))
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if stream, err := io.ReadAll(response.Body); err != nil || response.StatusCode != http.StatusOK {
		t.Fatalf("status=%d err=%v body=%s", response.StatusCode, err, stream)
	}
}

func TestChatGPTSuggestionsComeFromTheNewestLuna(t *testing.T) {
	var mu sync.Mutex
	var suggestionRequests []map[string]any
	answer := "Run the tests"
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/latest":
			_, _ = io.WriteString(w, `{"version":"0.999.0"}`)
		case "/codex/models":
			_, _ = io.WriteString(w, `{"models":[{"slug":"gpt-5.6-luna","visibility":"list","priority":10},{"slug":"gpt-6-luna","visibility":"list","priority":9},{"slug":"gpt-6.2-sol","visibility":"list","priority":3}]}`)
		case "/codex/responses":
			var request map[string]any
			if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
				t.Errorf("decode request: %v", err)
			}
			text := "The function is ready."
			mu.Lock()
			if instructions, _ := request["instructions"].(string); strings.HasPrefix(instructions, "You predict the message") {
				suggestionRequests = append(suggestionRequests, request)
				text = answer
			}
			mu.Unlock()
			w.Header().Set("Content-Type", "text/event-stream")
			delta, _ := json.Marshal(map[string]any{"type": "response.output_text.delta", "delta": text})
			_, _ = fmt.Fprintf(w, "data: %s\n\n", delta)
			_, _ = io.WriteString(w, `data: {"type":"response.completed","response":{"id":"r","status":"completed","usage":{"input_tokens":1,"output_tokens":1,"total_tokens":2}}}`+"\n\n")
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(upstream.Close)
	setForTest(t, &codex.CodexVersionRegistryURL, upstream.URL+"/latest")
	setForTest(t, &codex.ChatGPTSubAPIBase, upstream.URL+"/codex")
	setForTest(t, &codex.ChatGPTResponsesURL, upstream.URL+"/codex/responses")

	server, stop := startServerForTest(t, serverruntime.Options{})
	t.Cleanup(stop)
	config := fmt.Sprintf("[current]\nprovider = \"ChatGPT Sub\"\nmodel = \"gpt-6.2-sol\"\n\n[providers.\"ChatGPT Sub\"]\nbase_url = %q\nauth_kind = \"oauth_chatgpt\"\noauth_access_token = \"token\"\noauth_refresh_token = \"refresh\"\noauth_expires_at = %q\noauth_account_id = \"suggestion-test\"\n", upstream.URL+"/codex", time.Now().Add(24*time.Hour).UTC().Format(time.RFC3339))
	if err := os.WriteFile(filepath.Join(os.Getenv("SOLOMON_HOME"), "config.toml"), []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}
	projectID, chatID := createServerTestChat(t, server.URL)
	chatURL := server.URL + "/__solomon/projects/" + projectID + "/chats/" + chatID

	if got := chatSuggestion(t, chatURL); got != "" {
		t.Fatalf("suggestion of an empty chat = %q", got)
	}
	sendForSuggestion(t, chatURL, "Write a function")
	if got := chatSuggestion(t, chatURL); got != "Run the tests" {
		t.Fatalf("suggestion = %q", got)
	}
	mu.Lock()
	if len(suggestionRequests) != 1 {
		t.Fatalf("suggestion requests = %d", len(suggestionRequests))
	}
	request := suggestionRequests[0]
	answer = "NONE"
	mu.Unlock()
	reasoning, _ := request["reasoning"].(map[string]any)
	tools, _ := request["tools"].([]any)
	input, _ := json.Marshal(request["input"])
	if request["model"] != "gpt-6-luna" || reasoning["effort"] != "low" || len(tools) != 0 {
		t.Fatalf("model=%v reasoning=%v tools=%d", request["model"], reasoning, len(tools))
	}
	if !strings.Contains(string(input), "Write a function") || !strings.Contains(string(input), "The function is ready.") {
		t.Fatalf("transcript = %s", input)
	}

	sendForSuggestion(t, chatURL, "Now document it")
	if got := chatSuggestion(t, chatURL); got != "" {
		t.Fatalf("suggestion without an obvious next message = %q", got)
	}
}

func TestNewestLunaIgnoresOtherModels(t *testing.T) {
	if got := codex.NewestLuna([]string{"gpt-6.2-sol", "gpt-5.6-luna", "gpt-6-luna", "gpt-6.3-astra"}); got != "gpt-6-luna" {
		t.Fatalf("luna = %q", got)
	}
	if got := codex.NewestLuna([]string{"gpt-6.2-sol"}); got != "" {
		t.Fatalf("luna = %q", got)
	}
}
