package test

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/chatstore"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/llm"
	serverruntime "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/server"
)

func TestRateLimitResumeUsesProviderResetAndSavedSessions(t *testing.T) {
	requests := make(chan string, 8)
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request struct{ Model string }
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		requests <- request.Model
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, anthropicSSEBody(
			map[string]any{"type": "message_start", "message": map[string]any{"usage": map[string]any{"input_tokens": 1}}},
			map[string]any{"type": "content_block_delta", "index": 0, "delta": map[string]any{"type": "text_delta", "text": "resumed"}},
			map[string]any{"type": "message_delta", "usage": map[string]any{"output_tokens": 1}, "delta": map[string]any{"stop_reason": "end_turn"}},
		))
	}))
	defer provider.Close()

	server, stop := startServerForTest(t, serverruntime.Options{})
	defer stop()
	writeChatProviderConfig(t, provider.URL)
	projectID, chatID := createServerTestChat(t, server.URL)
	chatURL := server.URL + "/__solomon/projects/" + projectID + "/chats/" + chatID
	session, err := chatstore.ReadSession(projectID, chatID)
	if err != nil {
		t.Fatal(err)
	}
	session.Messages = []chatstore.Message{{Role: "user", Content: "original task"}}
	resetAt := time.Now().Add(2 * time.Second)
	notice := "summary: rate limit reached"
	session.RateLimitNotice = notice
	session.RateLimitResume = &chatstore.RateLimitResume{Provider: "test", Model: "claude-original", ResetAt: resetAt.Add(-time.Second), ResumeParent: true}
	if err := chatstore.WriteSession(projectID, session); err != nil {
		t.Fatal(err)
	}

	for _, child := range []*chatstore.SubSession{
		{ID: "child", RoleProvider: "test", RoleModel: "claude-child", Depth: 1, RateLimitNotice: notice},
		{ID: "grandchild", ParentSubchatID: "child", RoleProvider: "test", RoleModel: "claude-grandchild", Depth: 2, RateLimitNotice: notice, RateLimitResetAt: resetAt},
		{ID: "manual-pause", RoleProvider: "test", RoleModel: "claude-manually-paused"},
	} {
		child.Origin, child.ProjectHex, child.ParentChatID = chatstore.SubOriginParent, projectID, chatID
		child.Status = chatstore.SubStatusPaused
		child.Messages = []chatstore.Message{{Role: "user", Content: "original " + child.ID + " task"}}
		if err := chatstore.WriteSubSession(projectID, child); err != nil {
			t.Fatal(err)
		}
	}
	post := func() {
		t.Helper()
		response := postJSONForServerTest(t, chatURL+"/rate-limit-resume", map[string]string{})
		var result struct{ ScheduledAt time.Time }
		decodeServerTestJSON(t, response, &result)
		if response.StatusCode != http.StatusAccepted || !result.ScheduledAt.Equal(resetAt) {
			t.Fatalf("schedule status=%d reset=%s, want %s", response.StatusCode, result.ScheduledAt, resetAt)
		}
	}
	post()
	req, err := http.NewRequest(http.MethodDelete, chatURL+"/rate-limit-resume", nil)
	if err != nil {
		t.Fatal(err)
	}
	response, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != http.StatusNoContent {
		t.Fatalf("cancel status=%d", response.StatusCode)
	}
	post()
	post()

	response, err = http.Get(chatURL)
	if err != nil {
		t.Fatal(err)
	}
	var reopened struct {
		RateLimitScheduledAt time.Time
		Status               string
	}
	decodeServerTestJSON(t, response, &reopened)
	if !reopened.RateLimitScheduledAt.Equal(resetAt) || reopened.Status == "running" {
		t.Fatalf("reopened snapshot: %+v", reopened)
	}

	const resumeTimeout = 30 * time.Second
	for _, want := range []string{"claude-grandchild", "claude-child", "claude-original"} {
		select {
		case model := <-requests:
			t.Logf("received request for %q at %s relative to reset", model, time.Since(resetAt))
			if model != want || time.Now().Before(resetAt) {
				t.Fatalf("unexpected request %q before reset or in place of %q", model, want)
			}
		case <-time.After(resumeTimeout):
			for _, id := range []string{"grandchild", "child"} {
				agent, err := chatstore.FindSubSessionByID(projectID, id)
				if err != nil {
					t.Logf("cannot read subagent %s: %v", id, err)
					continue
				}
				t.Logf("subagent %s status=%s messages=%d rate_limited=%t", id, agent.Status, len(agent.Messages), agent.RateLimitNotice != "")
			}
			parent, err := chatstore.ReadSession(projectID, chatID)
			if err != nil {
				t.Logf("cannot read parent chat: %v", err)
			} else {
				t.Logf("parent chat messages=%d rate_limited=%t", len(parent.Messages), parent.RateLimitNotice != "")
			}
			t.Fatalf("no request for %q after %s since reset", want, time.Since(resetAt))
		}
	}
	deadline := time.Now().Add(resumeTimeout)
	for {
		session, err = chatstore.ReadSession(projectID, chatID)
		if err != nil {
			t.Fatal(err)
		}
		if session.RateLimitNotice == "" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("resume did not clear the interruption")
		}
		time.Sleep(20 * time.Millisecond)
	}
	for _, message := range session.Messages {
		if message.Role == "user" && !message.GUIHidden && message.Content != "original task" {
			t.Fatalf("unexpected user message: %+v", message)
		}
	}
	manual, err := chatstore.FindSubSessionByID(projectID, "manual-pause")
	if err != nil || manual.Status != chatstore.SubStatusPaused {
		t.Fatalf("manually paused subagent changed: %+v (%v)", manual, err)
	}
}

func TestNewMessageSupersedesRateLimitedSubagents(t *testing.T) {
	var limited atomic.Bool
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if limited.Load() {
			http.Error(w, `{"type":"error","error":{"type":"rate_limit_error","message":"You've hit your 5-hour limit"}}`, http.StatusTooManyRequests)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, anthropicSSEBody(
			map[string]any{"type": "message_start", "message": map[string]any{"usage": map[string]any{"input_tokens": 1}}},
			map[string]any{"type": "content_block_delta", "index": 0, "delta": map[string]any{"type": "text_delta", "text": "answered"}},
			map[string]any{"type": "message_delta", "usage": map[string]any{"output_tokens": 1}, "delta": map[string]any{"stop_reason": "end_turn"}},
		))
	}))
	defer provider.Close()

	server, stop := startServerForTest(t, serverruntime.Options{})
	defer stop()
	writeChatProviderConfig(t, provider.URL)
	projectID, chatID := createServerTestChat(t, server.URL)
	chatURL := server.URL + "/__solomon/projects/" + projectID + "/chats/" + chatID
	session, err := chatstore.ReadSession(projectID, chatID)
	if err != nil {
		t.Fatal(err)
	}
	notice := "summary: rate limit reached"
	session.Title = "Interrupted chat"
	session.Messages = []chatstore.Message{{Role: "user", Content: "original task"}}
	session.RateLimitNotice = notice
	session.RateLimitResume = &chatstore.RateLimitResume{Provider: "test", Model: "claude-test", ResetAt: time.Now().Add(-time.Minute), ResumeParent: true}
	if err := chatstore.WriteSession(projectID, session); err != nil {
		t.Fatal(err)
	}
	child := &chatstore.SubSession{
		ID: "child", RoleProvider: "test", RoleModel: "claude-test", Depth: 1, RateLimitNotice: notice,
		Origin: chatstore.SubOriginParent, ProjectHex: projectID, ParentChatID: chatID, Status: chatstore.SubStatusPaused,
		Messages: []chatstore.Message{{Role: "user", Content: "original child task"}},
	}
	if err := chatstore.WriteSubSession(projectID, child); err != nil {
		t.Fatal(err)
	}

	for _, blocked := range []bool{true, false} {
		limited.Store(blocked)
		response := postJSONForServerTest(t, chatURL+"/messages", map[string]string{"content": "do something else"})
		_, _ = io.Copy(io.Discard, response.Body)
		response.Body.Close()
		if response.StatusCode != http.StatusOK {
			t.Fatalf("message status=%d", response.StatusCode)
		}
		session, err = chatstore.ReadSession(projectID, chatID)
		if err != nil {
			t.Fatal(err)
		}
		child, err = chatstore.FindSubSessionByID(projectID, "child")
		if err != nil {
			t.Fatal(err)
		}
		if (session.RateLimitNotice != "") != blocked || (session.RateLimitResume != nil) != blocked || (child.RateLimitNotice != "") != blocked {
			t.Fatalf("limited=%t: chat notice=%q resume=%+v child notice=%q", blocked, session.RateLimitNotice, session.RateLimitResume, child.RateLimitNotice)
		}
		if child.Status != chatstore.SubStatusPaused {
			t.Fatalf("subagent status=%s", child.Status)
		}
	}
}

func TestAnsweredChatHidesSavedSubagentRateLimit(t *testing.T) {
	server, stop := startServerForTest(t, serverruntime.Options{})
	defer stop()
	projectID, chatID := createServerTestChat(t, server.URL)
	chatURL := server.URL + "/__solomon/projects/" + projectID + "/chats/" + chatID
	notice := "summary: rate limit reached"
	limitedAt := time.Now().Add(-time.Hour)
	child := &chatstore.SubSession{
		ID: "child", RateLimitNotice: notice, CreatedAt: limitedAt, Origin: chatstore.SubOriginParent,
		ProjectHex: projectID, ParentChatID: chatID, Status: chatstore.SubStatusPaused,
	}
	if err := chatstore.WriteSubSession(projectID, child); err != nil {
		t.Fatal(err)
	}
	session, err := chatstore.ReadSession(projectID, chatID)
	if err != nil {
		t.Fatal(err)
	}
	session.RateLimitNotice = notice
	session.RateLimitResume = &chatstore.RateLimitResume{Provider: "test", Model: "claude-test"}
	original := chatstore.Message{Role: "user", Content: "original task", CreatedAt: limitedAt.Add(-time.Minute)}
	hidden := chatstore.Message{Role: "user", Content: "[run-completed]", CreatedAt: time.Now(), GUIHidden: true}
	followUp := chatstore.Message{Role: "user", Content: "do something else", CreatedAt: limitedAt.Add(time.Minute)}
	answer := chatstore.Message{Role: "assistant", Content: "answered", CreatedAt: limitedAt.Add(2 * time.Minute)}
	for _, tt := range []struct {
		name      string
		messages  []chatstore.Message
		compacted []chatstore.UncompactedDump
		visible   bool
	}{
		{"interrupted", []chatstore.Message{original, hidden}, nil, true},
		{"answered", []chatstore.Message{original, followUp, answer, hidden}, nil, false},
		{"answered and compacted", []chatstore.Message{answer, hidden}, []chatstore.UncompactedDump{{Messages: []chatstore.Message{original, followUp}}}, false},
	} {
		session.Messages, session.UncompactedRaw = tt.messages, tt.compacted
		if err := chatstore.WriteSession(projectID, session); err != nil {
			t.Fatal(err)
		}
		response, err := http.Get(chatURL)
		if err != nil {
			t.Fatal(err)
		}
		var chat struct{ RateLimitNotice string }
		decodeServerTestJSON(t, response, &chat)
		if (chat.RateLimitNotice != "") != tt.visible {
			t.Errorf("%s: notice=%q, visible want %t", tt.name, chat.RateLimitNotice, tt.visible)
		}
		if tt.visible {
			continue
		}
		response = postJSONForServerTest(t, chatURL+"/rate-limit-resume", map[string]string{})
		response.Body.Close()
		if response.StatusCode != http.StatusConflict {
			t.Errorf("%s: resume status=%d", tt.name, response.StatusCode)
		}
	}
}

func TestRateLimitDetailsUsesProviderTimestamp(t *testing.T) {
	observed := time.Unix(1770000000, 0)
	for _, tt := range []struct {
		body string
		want time.Time
	}{
		{`{"error":{"type":"usage_limit_reached","resets_at":1770000120,"resets_in_seconds":100}}`, observed.Add(2 * time.Minute)},
		{`{"error":{"type":"usage_limit_reached","resets_in_seconds":100}}`, observed.Add(100 * time.Second)},
	} {
		_, reset, ok := llm.RateLimitDetails(llm.NewProviderHTTPError(429, tt.body, 0), observed)
		if !ok || !reset.Equal(tt.want) {
			t.Fatalf("provider reset=%s, want %s", reset, tt.want)
		}
	}
}

func TestClaudeRateLimitDetails(t *testing.T) {
	observed := time.Date(2026, 12, 15, 19, 27, 0, 0, time.UTC)
	for _, tt := range []struct {
		raw  string
		want time.Time
	}{
		{`received error while streaming: {"type":"rate_limit_error","message":"Claude rate limit reached","resets_at":1797366000}`, time.Unix(1797366000, 0)},
		{`POST "http://localhost/v1/chat/completions": 429 Too Many Requests {"type":"rate_limit_error","message":"You've hit your 5-hour limit · resets 9:20pm (Europe/Rome)"}`, time.Date(2026, 12, 15, 20, 20, 0, 0, time.UTC)},
		{`received error while streaming: {"type":"rate_limit_error","message":"You've hit your limit · resets 12:15am (Europe/Rome)"}`, time.Date(2026, 12, 15, 23, 15, 0, 0, time.UTC)},
		{`received error while streaming: {"type":"rate_limit_error","message":"Claude rate limit reached"}`, time.Time{}},
	} {
		notice, reset, ok := llm.RateLimitDetails(errors.New(tt.raw), observed)
		if !ok || !reset.Equal(tt.want) {
			t.Errorf("%s: limit=%t, reset=%s, want %s", notice, ok, reset, tt.want)
		}
	}
}

func TestClaudeLegacyRateLimitOnSessionLoad(t *testing.T) {
	stamp := time.Date(2026, 12, 15, 19, 27, 0, 0, time.UTC)
	user := chatstore.Message{Role: "user", Content: "Continue"}
	limit := chatstore.Message{
		Role: "assistant", Provider: "Claude Sub", Model: "claude-opus-5-5", ReasoningEffort: "high",
		Content: "You've hit your 5-hour limit · resets 9:20pm (Europe/Rome)", CreatedAt: stamp,
		CheckpointSeq: 4, CpSeqSet: true,
	}
	s := &chatstore.Session{CheckpointCP0: true, FileAccess: "user", Messages: []chatstore.Message{user, limit}}
	if !chatstore.FinishSessionLoad(s) {
		t.Fatal("legacy limit was not repaired")
	}
	want := time.Date(2026, 12, 15, 20, 20, 0, 0, time.UTC)
	if resume := s.RateLimitResume; resume == nil || !resume.ResetAt.Equal(want) ||
		!resume.ResumeParent || resume.Provider != limit.Provider || resume.Model != limit.Model ||
		resume.ReasoningEffort != limit.ReasoningEffort || resume.FileAccess != s.FileAccess {
		t.Fatalf("unexpected resume target: %+v", resume)
	}
	if s.RateLimitNotice == "" || !s.Messages[1].GUIHidden || s.CheckpointLast != 4 ||
		len(llm.MessagesForAPI(s.Messages)) != 1 || chatstore.FinishSessionLoad(s) {
		t.Fatalf("unexpected recovered session: %+v", s)
	}
	continued := &chatstore.Session{CheckpointCP0: true, Messages: []chatstore.Message{user, limit, user}}
	chatstore.FinishSessionLoad(continued)
	if continued.RateLimitResume != nil || continued.Messages[1].GUIHidden {
		t.Fatal("a historical limit was applied to a newer turn")
	}
}
