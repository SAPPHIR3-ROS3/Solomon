package test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/chatstore"
	serverruntime "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/server"
)

func TestServerRuntime_chatSnapshotCompactionKeepsHistoryInScrollablePayload(t *testing.T) {
	server, stop := startServerForTest(t, serverruntime.Options{})
	defer stop()

	projectRoot := t.TempDir()
	projectResponse := postJSONForServerTest(t, server.URL+"/__solomon/projects", map[string]string{"path": projectRoot})
	var created struct {
		Project struct {
			ID string `json:"id"`
		} `json:"project"`
	}
	if projectResponse.StatusCode != http.StatusCreated {
		projectResponse.Body.Close()
		t.Fatalf("create project status = %d", projectResponse.StatusCode)
	}
	decodeServerTestJSON(t, projectResponse, &created)
	chatResponse := postJSONForServerTest(t, server.URL+"/__solomon/projects/"+created.Project.ID+"/chats", map[string]string{})
	var createdChat struct {
		ID string `json:"id"`
	}
	if chatResponse.StatusCode != http.StatusCreated {
		chatResponse.Body.Close()
		t.Fatalf("create chat status = %d", chatResponse.StatusCode)
	}
	decodeServerTestJSON(t, chatResponse, &createdChat)

	sess, err := chatstore.ReadSession(created.Project.ID, createdChat.ID)
	if err != nil {
		t.Fatal(err)
	}
	separator := "---"
	summaryBody := separator + "\n[Conversation summary]\n" + separator + "\n\nOld summary that must not stick.\n\n" + separator + "\n[Conversation summary]\n" + separator + "\n\nKeep the API history visible.\n\n" + separator + "\n[Retained messages]\n" + separator + "\n\nUser:\nEarlier question\n\nAssistant:\nEarlier answer\n\n" + separator
	currentAnswer := "La compaction usa [Conversation summary] e [Retained messages] come marcatori."
	sess.Messages = []chatstore.Message{
		{Role: "assistant", Content: summaryBody},
		{Role: "user", Content: "Current question"},
		{Role: "assistant", Content: currentAnswer},
	}
	archived := make([]chatstore.Message, 0, 10)
	for index := 0; index < 10; index++ {
		role := "assistant"
		if index%2 == 0 {
			role = "user"
		}
		archived = append(archived, chatstore.Message{Role: role, Content: fmt.Sprintf("Archived message %d", index)})
	}
	sess.UncompactedRaw = []chatstore.UncompactedDump{{Messages: archived}}
	if err := chatstore.WriteSession(created.Project.ID, sess); err != nil {
		t.Fatal(err)
	}

	response, err := http.Get(server.URL + "/__solomon/projects/" + created.Project.ID + "/chats/" + createdChat.ID)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("open chat status = %d", response.StatusCode)
	}
	var opened struct {
		Messages []struct {
			Content          string `json:"content"`
			Kind             string `json:"kind"`
			RetainedMessages []struct {
				Content string `json:"content"`
				Role    string `json:"role"`
			} `json:"retainedMessages"`
			Summary string `json:"summary"`
		} `json:"messages"`
	}
	if err := json.NewDecoder(response.Body).Decode(&opened); err != nil {
		t.Fatal(err)
	}
	if len(opened.Messages) != 3 {
		t.Fatalf("messages = %d, want the latest compaction and the current messages", len(opened.Messages))
	}
	compaction := opened.Messages[0]
	if compaction.Kind != "compaction" || compaction.Content != "" {
		t.Fatalf("unexpected compaction marker: %+v", compaction)
	}
	if compaction.Summary != "Keep the API history visible." || strings.Contains(compaction.Summary, "Old summary") {
		t.Fatalf("summary = %q", compaction.Summary)
	}
	if len(compaction.RetainedMessages) != 8 || compaction.RetainedMessages[0].Content != "Archived message 2" || compaction.RetainedMessages[7].Content != "Archived message 9" {
		t.Fatalf("retained messages = %+v", compaction.RetainedMessages)
	}
	if opened.Messages[1].Content != "Current question" || opened.Messages[2].Content != currentAnswer {
		t.Fatalf("current messages are not in the scrollable payload: %+v", opened.Messages)
	}
	historyResponse, err := http.Get(server.URL + "/__solomon/projects/" + created.Project.ID + "/chats/" + createdChat.ID + "/history")
	if err != nil {
		t.Fatal(err)
	}
	defer historyResponse.Body.Close()
	var history struct {
		Messages []struct {
			Content string `json:"content"`
			Kind    string `json:"kind"`
		} `json:"messages"`
	}
	if err := json.NewDecoder(historyResponse.Body).Decode(&history); err != nil {
		t.Fatal(err)
	}
	if len(history.Messages) != 10 || history.Messages[0].Content != "Archived message 0" || history.Messages[9].Content != "Archived message 9" || history.Messages[0].Kind == "compaction" || history.Messages[1].Kind == "compaction" {
		t.Fatalf("earlier history = %+v", history.Messages)
	}
	for index, message := range opened.Messages {
		if index == 2 {
			continue
		}
		if strings.Contains(message.Content, "[Conversation summary]") {
			t.Fatal("summary was duplicated as a regular assistant message")
		}
	}

	sess.UncompactedRaw = append(sess.UncompactedRaw, chatstore.UncompactedDump{Messages: append(append([]chatstore.Message{}, archived...), archived...)})
	if err := chatstore.WriteSession(created.Project.ID, sess); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		snapshot, before, count int
		first                   string
		more                    bool
	}{
		{1, -1, 12, "m-archive-1-8", true},
		{1, 8, 8, "m-archive-1-0", true},
		{0, -1, 10, "m-archive-0-0", false},
	} {
		response, err := http.Get(fmt.Sprintf("%s/__solomon/projects/%s/chats/%s/history?snapshot=%d&before=%d", server.URL, created.Project.ID, createdChat.ID, tc.snapshot, tc.before))
		if err != nil {
			t.Fatal(err)
		}
		var page struct {
			Messages []struct{ ID string }
			HasMore  bool
		}
		decodeServerTestJSON(t, response, &page)
		if len(page.Messages) != tc.count || page.Messages[0].ID != tc.first || page.HasMore != tc.more {
			t.Fatalf("cursor %+v returned %+v", tc, page)
		}
	}
}
