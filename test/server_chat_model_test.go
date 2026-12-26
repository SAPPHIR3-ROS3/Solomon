package test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/chatstore"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/database"
	serverruntime "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/server"
)

type chatModelProviders struct {
	server  serverruntime.State
	one     chan string
	two     chan string
	chatURL string
	project string
	chat    string
}

func startChatModelProviders(t *testing.T, limited bool) chatModelProviders {
	t.Helper()
	fixture := chatModelProviders{one: make(chan string, 16), two: make(chan string, 16)}
	provider := func(models chan string, limited bool) string {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var request struct{ Model string }
			if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			select {
			case models <- request.Model:
			default:
			}
			if limited {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusTooManyRequests)
				_, _ = io.WriteString(w, `{"type":"error","error":{"type":"rate_limit_error","message":"usage limit reached"}}`)
				return
			}
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = io.WriteString(w, anthropicSSEBody(
				map[string]any{"type": "message_start", "message": map[string]any{"usage": map[string]any{"input_tokens": 1}}},
				map[string]any{"type": "content_block_delta", "index": 0, "delta": map[string]any{"type": "text_delta", "text": "done"}},
				map[string]any{"type": "message_delta", "usage": map[string]any{"output_tokens": 1}, "delta": map[string]any{"stop_reason": "end_turn"}},
			))
		}))
		t.Cleanup(server.Close)
		return server.URL
	}
	oneURL, twoURL := provider(fixture.one, false), provider(fixture.two, limited)
	server, stop := startServerForTest(t, serverruntime.Options{})
	t.Cleanup(stop)
	fixture.server = server
	writeChatModelConfig(t, oneURL, twoURL)
	fixture.project, fixture.chat = createServerTestChat(t, server.URL)
	fixture.chatURL = server.URL + "/__solomon/projects/" + fixture.project + "/chats/" + fixture.chat
	return fixture
}

func writeChatModelConfig(t *testing.T, oneURL, twoURL string) {
	t.Helper()
	body := "[current]\nprovider = \"one\"\nmodel = \"claude-one\"\n"
	for name, url := range map[string]string{"one": oneURL, "two": twoURL} {
		body += "\n[providers." + name + "]\nbase_url = \"" + url + "\"\napi_key = \"test-key\"\napi_protocol = \"anthropic\"\n"
	}
	if err := os.WriteFile(filepath.Join(os.Getenv("SOLOMON_HOME"), "config.toml"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func (f chatModelProviders) send(t *testing.T, message map[string]string) (int, string) {
	t.Helper()
	response := postJSONForServerTest(t, f.chatURL+"/messages", message)
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	return response.StatusCode, string(body)
}

func (f chatModelProviders) putModel(t *testing.T, provider, model string) int {
	t.Helper()
	body, _ := json.Marshal(map[string]string{"provider": provider, "model": model})
	request, err := http.NewRequest(http.MethodPut, f.chatURL+"/model", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/json")
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	return response.StatusCode
}

func expectChatModelRequest(t *testing.T, models chan string, want string) {
	t.Helper()
	select {
	case got := <-models:
		if got != want {
			t.Fatalf("provider received model %q, want %q", got, want)
		}
	default:
		t.Fatalf("provider received no request, want model %q", want)
	}
}

func drainChatModelRequests(channels ...chan string) {
	for _, channel := range channels {
		for len(channel) > 0 {
			<-channel
		}
	}
}

func TestChatKeepsItsModelWhenTheDefaultChanges(t *testing.T) {
	fixture := startChatModelProviders(t, false)
	if status, body := fixture.send(t, map[string]string{"content": "first", "provider": "two", "model": "claude-two"}); status != http.StatusOK {
		t.Fatalf("send status=%d body=%s", status, body)
	}
	expectChatModelRequest(t, fixture.two, "claude-two")
	if len(fixture.one) != 0 {
		t.Fatalf("default provider was used for a chat with its own model")
	}
	if _, err := config.UpdateCurrentModel("one", "claude-other"); err != nil {
		t.Fatal(err)
	}
	drainChatModelRequests(fixture.one, fixture.two)
	if status, body := fixture.send(t, map[string]string{"content": "second"}); status != http.StatusOK {
		t.Fatalf("send status=%d body=%s", status, body)
	}
	expectChatModelRequest(t, fixture.two, "claude-two")
	if len(fixture.one) != 0 {
		t.Fatalf("chat followed the changed default model")
	}
	saved, err := config.LoadOptional()
	if err != nil || saved.Current != (config.Current{Provider: "one", Model: "claude-other"}) {
		t.Fatalf("default model = %+v, err = %v", saved.Current, err)
	}
}

func TestChatModelRejectsUnknownProvider(t *testing.T) {
	fixture := startChatModelProviders(t, false)
	if status := fixture.putModel(t, "missing", "model"); status != http.StatusBadRequest {
		t.Fatalf("update status = %d", status)
	}
	if status, _ := fixture.send(t, map[string]string{"content": "hello", "provider": "missing", "model": "model"}); status != http.StatusBadRequest {
		t.Fatalf("send status = %d", status)
	}
	if status, _ := fixture.send(t, map[string]string{"content": "hello", "provider": "two"}); status != http.StatusBadRequest {
		t.Fatalf("incomplete model status = %d", status)
	}
	if err := chatstore.UpdateModel(fixture.project, fixture.chat, "removed", "model"); err != nil {
		t.Fatal(err)
	}
	status, body := fixture.send(t, map[string]string{"content": "hello"})
	if status != http.StatusBadRequest || !strings.Contains(body, "removed") {
		t.Fatalf("removed provider status=%d body=%s", status, body)
	}
	if len(fixture.one)+len(fixture.two) != 0 {
		t.Fatal("a rejected model still reached a provider")
	}
}

func TestChatModelSurvivesAStaleSessionWrite(t *testing.T) {
	fixture := startChatModelProviders(t, false)
	stale, err := chatstore.ReadSession(fixture.project, fixture.chat)
	if err != nil {
		t.Fatal(err)
	}
	if status := fixture.putModel(t, "two", "claude-two"); status != http.StatusOK {
		t.Fatalf("update status = %d", status)
	}
	stale.Title = "renamed by a running turn"
	if err := chatstore.WriteSession(fixture.project, stale); err != nil {
		t.Fatal(err)
	}
	saved, err := chatstore.ReadSession(fixture.project, fixture.chat)
	if err != nil {
		t.Fatal(err)
	}
	if saved.Title != stale.Title || saved.ModelProvider != "two" || saved.ModelID != "claude-two" {
		t.Fatalf("session = %q %q/%q", saved.Title, saved.ModelProvider, saved.ModelID)
	}
}

func TestChatSlashSettingsDoNotChangeTheDefaultModel(t *testing.T) {
	fixture := startChatModelProviders(t, false)
	if status := fixture.putModel(t, "two", "claude-two"); status != http.StatusOK {
		t.Fatalf("update status = %d", status)
	}
	if status, body := fixture.send(t, map[string]string{"content": "/reasoning low"}); status != http.StatusOK {
		t.Fatalf("slash status=%d body=%s", status, body)
	}
	saved, err := config.LoadOptional()
	if err != nil {
		t.Fatal(err)
	}
	if saved.Current != (config.Current{Provider: "one", Model: "claude-one"}) {
		t.Fatalf("default model changed to %+v", saved.Current)
	}
	if got := saved.ModelModes["two"]["claude-two"].ReasoningEffort; got != "low" {
		t.Fatalf("chat model reasoning = %q", got)
	}
	if saved.ReasoningEffort == "low" {
		t.Fatal("default reasoning changed with the chat model")
	}
}

func TestRateLimitNoticeNamesTheChatProvider(t *testing.T) {
	fixture := startChatModelProviders(t, true)
	fixture.send(t, map[string]string{"content": "hello", "provider": "two", "model": "claude-two"})
	session, err := chatstore.ReadSession(fixture.project, fixture.chat)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(session.RateLimitNotice, "provider: two\n") || strings.Count(session.RateLimitNotice, "provider: ") != 1 {
		t.Fatalf("notice = %q", session.RateLimitNotice)
	}
}

func TestChatModelColumnsAreAddedToExistingDatabases(t *testing.T) {
	setSolomonHome(t, t.TempDir())
	openChatModelDatabase(t, "ALTER TABLE chat_session DROP COLUMN model_provider; ALTER TABLE chat_session DROP COLUMN model_id; PRAGMA user_version=15")
	openChatModelDatabase(t, "SELECT model_provider, model_id FROM chat_session")
}

func openChatModelDatabase(t *testing.T, statement string) {
	t.Helper()
	db, err := database.Open(context.Background(), os.Getenv("SOLOMON_HOME"), database.Data)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(statement); err != nil {
		t.Fatal(err)
	}
}
