package test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/chatstore"
	serverruntime "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/server"
)

func TestServerRuntime_chatSnapshotDoesNotResurrectRejectedIntentCall(t *testing.T) {
	server, stop := startServerForTest(t, serverruntime.Options{})
	defer stop()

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

	sess, err := chatstore.ReadSession(created.Project.ID, createdChat.ID)
	if err != nil {
		t.Fatal(err)
	}
	sess.Messages = []chatstore.Message{{
		Role: "assistant",
		ToolCalls: []chatstore.ToolCall{{
			ID:        "rejected-1",
			Name:      "subagent",
			Arguments: `{"task":"inspect"}`,
		}},
	}}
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
			ToolCalls []struct {
				Result map[string]any `json:"result"`
				Status string         `json:"status"`
			} `json:"toolCalls"`
		} `json:"messages"`
	}
	if err := json.NewDecoder(response.Body).Decode(&opened); err != nil {
		t.Fatal(err)
	}
	if len(opened.Messages) != 1 || len(opened.Messages[0].ToolCalls) != 1 {
		t.Fatalf("opened chat=%+v", opened)
	}
	tool := opened.Messages[0].ToolCalls[0]
	if tool.Status != "error" || tool.Result["status"] != "error" {
		t.Fatalf("rejected tool was resurrected: %+v", tool)
	}
	if errorText, _ := tool.Result["error"].(string); !strings.Contains(errorText, "missing tool intent") {
		t.Fatalf("unexpected rejection: %+v", tool.Result)
	}
}

func TestServerRuntime_chatSnapshotIncludesNestedSubagents(t *testing.T) {
	server, stop := startServerForTest(t, serverruntime.Options{})
	defer stop()

	projectRoot := t.TempDir()
	projectResponse := postJSONForServerTest(t, server.URL+"/__solomon/projects", map[string]string{"path": projectRoot})
	var created struct {
		Project struct {
			ID string `json:"id"`
		} `json:"project"`
	}
	decodeServerTestJSON(t, projectResponse, &created)
	chatResponse := postJSONForServerTest(t, server.URL+"/__solomon/projects/"+created.Project.ID+"/chats", map[string]string{})
	var createdChat struct {
		ID string `json:"id"`
	}
	decodeServerTestJSON(t, chatResponse, &createdChat)

	sess, err := chatstore.ReadSession(created.Project.ID, createdChat.ID)
	if err != nil {
		t.Fatal(err)
	}
	sess.Messages = []chatstore.Message{{
		Role: "assistant",
		ToolCalls: []chatstore.ToolCall{{
			ID:        "parent-call",
			Name:      "subagent",
			Arguments: `{"intent":"run outer","task":"outer","run_in_background":true}`,
		}},
	}}
	if err := chatstore.WriteSession(created.Project.ID, sess); err != nil {
		t.Fatal(err)
	}
	outer := &chatstore.SubSession{
		ID:               "sub-outer",
		Origin:           chatstore.SubOriginParent,
		ParentChatID:     createdChat.ID,
		ParentToolCallID: "parent-call",
		ProjectHex:       created.Project.ID,
		Status:           chatstore.SubStatusRunning,
		Messages: []chatstore.Message{
			{
				Role: "assistant",
				ToolCalls: []chatstore.ToolCall{{
					ID:        "child-call",
					Name:      "subagent",
					Arguments: `{"intent":"run inner","task":"inner","run_in_background":true}`,
				}},
			},
			{Role: "tool", ToolCallID: "child-call", Content: `{"ok":true,"subchatId":"sub-inner","status":"running"}`},
		},
	}
	inner := &chatstore.SubSession{
		ID:               "sub-inner",
		Origin:           chatstore.SubOriginParent,
		ParentChatID:     createdChat.ID,
		ParentToolCallID: "child-call",
		ProjectHex:       created.Project.ID,
		Status:           chatstore.SubStatusRunning,
	}
	if err := chatstore.WriteSubSession(created.Project.ID, outer); err != nil {
		t.Fatal(err)
	}
	if err := chatstore.WriteSubSession(created.Project.ID, inner); err != nil {
		t.Fatal(err)
	}

	response, err := http.Get(server.URL + "/__solomon/projects/" + created.Project.ID + "/chats/" + createdChat.ID)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	var opened struct {
		Messages []struct {
			ToolCalls []struct {
				ID     string         `json:"id"`
				Name   string         `json:"name"`
				Status string         `json:"status"`
				Result map[string]any `json:"result"`
			} `json:"toolCalls"`
		} `json:"messages"`
	}
	if err := json.NewDecoder(response.Body).Decode(&opened); err != nil {
		t.Fatal(err)
	}
	if len(opened.Messages) != 1 || len(opened.Messages[0].ToolCalls) != 2 {
		t.Fatalf("tool calls = %+v", opened.Messages)
	}
	parent, child := opened.Messages[0].ToolCalls[0], opened.Messages[0].ToolCalls[1]
	if parent.ID != "parent-call" || parent.Status != "running" || child.ID != "child-call" || child.Name != "subagent" || child.Status != "running" {
		t.Fatalf("nested subagent missing: %+v", opened.Messages[0].ToolCalls)
	}
	if child.Result["subagentStatus"] != "running" {
		t.Fatalf("child status = %+v", child.Result)
	}
}

func TestServerRuntime_chatProjectAndChatLifecycle(t *testing.T) {
	server, stop := startServerForTest(t, serverruntime.Options{})
	defer stop()
	projectRoot := t.TempDir()

	projectResponse := postJSONForServerTest(t, server.URL+"/__solomon/projects", map[string]string{"path": projectRoot})
	if projectResponse.StatusCode != http.StatusCreated {
		t.Fatalf("create project status = %d", projectResponse.StatusCode)
	}
	var created struct {
		Project struct {
			ID string `json:"id"`
		} `json:"project"`
	}
	decodeServerTestJSON(t, projectResponse, &created)
	if created.Project.ID == "" {
		t.Fatal("created project has no id")
	}

	chatResponse := postJSONForServerTest(t, server.URL+"/__solomon/projects/"+created.Project.ID+"/chats", map[string]string{})
	if chatResponse.StatusCode != http.StatusCreated {
		t.Fatalf("create chat status = %d", chatResponse.StatusCode)
	}
	var createdChat struct {
		ID        string `json:"id"`
		ProjectID string `json:"projectID"`
		Title     string `json:"title"`
		Messages  []any  `json:"messages"`
	}
	decodeServerTestJSON(t, chatResponse, &createdChat)
	if createdChat.ID == "" || createdChat.ProjectID != created.Project.ID || createdChat.Title != "New chat" || len(createdChat.Messages) != 0 {
		t.Fatalf("created chat is incomplete: %+v", createdChat)
	}

	response, err := http.Get(server.URL + "/__solomon/projects/" + created.Project.ID + "/chats/" + createdChat.ID)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("open chat status = %d", response.StatusCode)
	}
	var openedChat struct {
		ID       string `json:"id"`
		Messages []any  `json:"messages"`
	}
	if err := json.NewDecoder(response.Body).Decode(&openedChat); err != nil {
		t.Fatalf("decode opened chat: %v", err)
	}
	if openedChat.ID != createdChat.ID || len(openedChat.Messages) != 0 {
		t.Fatalf("opened chat does not match created chat: %+v", openedChat)
	}

	response, err = http.Get(server.URL + "/__solomon/projects")
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("sidebar status = %d", response.StatusCode)
	}
	var sidebar struct {
		Projects []struct {
			ID    string `json:"id"`
			Chats []struct {
				ID string `json:"id"`
			} `json:"chats"`
		} `json:"projects"`
	}
	if err := json.NewDecoder(response.Body).Decode(&sidebar); err != nil {
		t.Fatalf("decode sidebar: %v", err)
	}
	if len(sidebar.Projects) != 1 || sidebar.Projects[0].ID != created.Project.ID || len(sidebar.Projects[0].Chats) != 1 || sidebar.Projects[0].Chats[0].ID != createdChat.ID {
		t.Fatalf("sidebar does not contain the created chat: %+v", sidebar.Projects)
	}
}

func TestServerRuntime_projectAtMentionSuggestionsUseCanonicalIndex(t *testing.T) {
	server, stop := startServerForTest(t, serverruntime.Options{})
	defer stop()
	projectRoot := t.TempDir()
	if err := os.WriteFile(filepath.Join(projectRoot, "main.go"), []byte("package main\n"), 0o600); err != nil {
		t.Fatal(err)
	}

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

	response, err := http.Get(server.URL + "/__solomon/projects/" + created.Project.ID + "/at-mentions?query=main")
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("at-mention status = %d", response.StatusCode)
	}
	var suggestions []struct {
		Path string `json:"path"`
		Tag  string `json:"tag"`
	}
	if err := json.NewDecoder(response.Body).Decode(&suggestions); err != nil {
		t.Fatalf("decode at-mentions: %v", err)
	}
	if len(suggestions) != 1 || suggestions[0].Path != "main.go" || suggestions[0].Tag != "@main.go" {
		t.Fatalf("unexpected at-mention suggestions: %+v", suggestions)
	}
}

func postJSONForServerTest(t *testing.T, url string, value any) *http.Response {
	t.Helper()
	body, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	response, err := http.Post(url, "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	return response
}

func decodeServerTestJSON(t *testing.T, response *http.Response, target any) {
	t.Helper()
	defer response.Body.Close()
	if err := json.NewDecoder(response.Body).Decode(target); err != nil {
		t.Fatalf("decode response: %v", err)
	}
}
