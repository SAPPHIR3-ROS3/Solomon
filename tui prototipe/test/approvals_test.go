package test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"solomon-tui-prototypes/daemon"
)

func TestWebApprovalClient(t *testing.T) { testApprovalClient(t, false) }

func TestUsageApprovalClient(t *testing.T) { testApprovalClient(t, true) }

func testApprovalClient(t *testing.T, usage bool) {
	t.Helper()
	home := t.TempDir()
	dir := filepath.Join(home, "run", "server")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "web-approval-token"), []byte("test-token"), 0600); err != nil {
		t.Fatal(err)
	}
	state := daemon.State{PID: 123, Home: home, StartedAt: time.Now()}
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/health" {
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "server": state})
			return
		}
		if r.URL.Path != "/__solomon/web-access/pending" || r.URL.Query().Get("project") != "project" || r.URL.Query().Get("chat") != "chat" {
			t.Errorf("wrong approval request: %s", r.URL)
		}
		if r.Header.Get("Authorization") != "Bearer test-token" || r.Header.Get("Origin") != "" {
			t.Error("expected local daemon credentials")
		}
		if r.Method == http.MethodGet {
			if usage {
				fmt.Fprint(w, `[{"id":"test","mode":"usage","kind":"usage","tool":"shell","parentTool":"orchestrate","toolCallId":"parent","host":true,"arguments":{"command":"pwd","trueshell":true}}]`)
				return
			}
			fmt.Fprint(w, `[{"id":"test","mode":"ask-new-links","url":"https://example.com/docs/topic","reusable":true,"sections":["https://example.com/docs"],"redirects":[{"from":"https://example.org","to":"https://example.com/docs/topic","status":302}]}]`)
			return
		}
		expectedAction, expectedSection := "chat-section", "https://example.com/docs"
		if usage {
			expectedAction, expectedSection = "once", ""
		}
		var decision map[string]string
		if err := json.NewDecoder(r.Body).Decode(&decision); err != nil || decision["id"] != "test" || decision["action"] != expectedAction || decision["section"] != expectedSection {
			t.Errorf("wrong decision: %+v, %v", decision, err)
		}
		w.WriteHeader(http.StatusNoContent)
	})
	server := httptest.NewServer(handler)
	defer server.Close()
	state.URL = server.URL
	data, err := json.Marshal(state)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "state.json"), data, 0600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	client, err := daemon.Discover(ctx, home)
	if err != nil {
		t.Fatal(err)
	}
	pending, err := client.WebApprovals(ctx, "project", "chat")
	if usage {
		if err != nil || len(pending) != 1 || pending[0].Kind != "usage" || pending[0].Tool != "shell" || pending[0].ParentTool != "orchestrate" || pending[0].ToolCallID != "parent" || !pending[0].Host || len(pending[0].Arguments) == 0 {
			t.Fatalf("Usage approval: %+v %v", pending, err)
		}
		if err := client.DecideWebApproval(ctx, "project", "chat", pending[0].ID, "once", ""); err != nil {
			t.Fatal(err)
		}
		return
	}
	if err != nil || len(pending) != 1 || !pending[0].Reusable || len(pending[0].Redirects) != 1 || len(pending[0].Sections) != 1 {
		t.Fatalf("pending approvals: %+v, %v", pending, err)
	}
	if err := client.DecideWebApproval(ctx, "project", "chat", pending[0].ID, "chat-section", pending[0].Sections[0]); err != nil {
		t.Fatal(err)
	}
}
