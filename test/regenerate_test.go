package test

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/chatstore"
	serverruntime "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/server"
)

func TestTruncateForRegeneration(t *testing.T) {
	s := &chatstore.Session{Messages: []chatstore.Message{
		{Role: "user", Content: "first"},
		{Role: "assistant", Content: "first reply", Provider: "ChatGPT Sub", Model: "gpt-5.4"},
		{Role: "user", Content: "question [img-1]", APIContent: "expanded question [img-1]", CheckpointSeq: 7},
		{Role: "assistant", Content: "tool call", ToolCalls: []chatstore.ToolCall{{ID: "call"}}},
		{Role: "tool", Content: "result", ToolCallID: "call"},
		{Role: "user", Content: "tool_result(legacy)"},
		{Role: "assistant", Content: "old reply", Provider: "Cursor Sub", Model: "grok-4.7"},
		{Role: "assistant", Content: "command output", GUIHidden: true, Provider: "ChatGPT Sub", Model: "gpt-5.4"},
		{Role: "user", Content: "/help", GUIHidden: true},
	}}
	original := s.Messages[2]
	if provider, model := s.RegenerationTarget(); provider != "Cursor Sub" || model != "grok-4.7" {
		t.Fatalf("unexpected original target: %q, %q", provider, model)
	}
	if err := s.TruncateForRegeneration(); err != nil {
		t.Fatal(err)
	}
	if len(s.Messages) != 3 {
		t.Fatalf("got %d messages", len(s.Messages))
	}
	got := s.Messages[2]
	if got.Content != original.Content || got.APIContent != original.APIContent || got.CheckpointSeq != 7 {
		t.Fatalf("user message changed: %+v", got)
	}
	if err := s.TruncateForRegeneration(); err != nil || len(s.Messages) != 3 {
		t.Fatal("retry must retain the same question", err)
	}
	if provider, model := s.RegenerationTarget(); provider != "Cursor Sub" || model != "grok-4.7" {
		t.Fatalf("unexpected retry target: %q, %q", provider, model)
	}
}

func TestRegenerationTargetDoesNotUseAnEarlierTurn(t *testing.T) {
	s := &chatstore.Session{Messages: []chatstore.Message{
		{Role: "user", Content: "first"},
		{Role: "assistant", Provider: "Cursor Sub", Model: "grok-4.7"},
		{Role: "user", Content: "second"},
		{Role: "assistant", Content: "legacy answer"},
	}}
	if provider, model := s.RegenerationTarget(); provider != "" || model != "" {
		t.Fatalf("unexpected legacy target: %q, %q", provider, model)
	}
}

func TestRegenerateRejectsRemovedOriginalProvider(t *testing.T) {
	server, stop := startServerForTest(t, serverruntime.Options{})
	defer stop()
	var project struct {
		Project struct{ ID string }
	}
	decodeServerTestJSON(t, postJSONForServerTest(t, server.URL+"/__solomon/projects", map[string]string{"path": t.TempDir()}), &project)
	chatsURL := server.URL + "/__solomon/projects/" + project.Project.ID + "/chats"
	var chat struct{ ID string }
	decodeServerTestJSON(t, postJSONForServerTest(t, chatsURL, map[string]string{}), &chat)
	session, err := chatstore.ReadSession(project.Project.ID, chat.ID)
	if err != nil {
		t.Fatal(err)
	}
	session.Messages = []chatstore.Message{
		{Role: "user", Content: "question"},
		{Role: "assistant", Content: "original reply", Provider: "removed-provider", Model: "original-model"},
	}
	if err := chatstore.WriteSession(project.Project.ID, session); err != nil {
		t.Fatal(err)
	}
	response := postJSONForServerTest(t, chatsURL+"/"+chat.ID+"/messages", map[string]string{"content": "/regenerate"})
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != http.StatusBadRequest || !strings.Contains(string(body), "removed-provider") {
		t.Fatalf("unexpected regenerate response: %d %s", response.StatusCode, body)
	}
	session, err = chatstore.ReadSession(project.Project.ID, chat.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(session.Messages) != 2 || session.Messages[1].Content != "original reply" {
		t.Fatalf("regenerate changed the turn: %+v", session.Messages)
	}
}

func TestTruncateForRegenerationWithoutUser(t *testing.T) {
	for _, s := range []*chatstore.Session{nil, {}, {Messages: []chatstore.Message{{Role: "assistant", Content: "summary"}}}} {
		if err := s.TruncateForRegeneration(); err == nil {
			t.Fatal("expected missing user error")
		}
	}
}
