package test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	serverruntime "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/server"
)

type postedChat struct {
	Status   string `json:"status"`
	Messages []struct {
		Role      string `json:"role"`
		Content   string `json:"content"`
		RequestID string `json:"requestId"`
		ToolCalls []struct {
			ID     string         `json:"id"`
			Status string         `json:"status"`
			Async  bool           `json:"async"`
			Result map[string]any `json:"result"`
		} `json:"toolCalls"`
	} `json:"messages"`
}

func TestServerPostsMessagesToATurnWithABackgroundScript(t *testing.T) {
	script := scriptCall("slow", scriptWithCommand("echo waiting", true), map[string]any{"run_in_background": true})
	requests, replies, done := make(chan string), make(chan []map[string]any), make(chan struct{})
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		var request struct{ Stream bool }
		if json.Unmarshal(raw, &request) != nil || !request.Stream {
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"content":[{"type":"text","text":"title"}],"usage":{"input_tokens":1,"output_tokens":1}}`)
			return
		}
		select {
		case requests <- string(raw):
		case <-done:
			return
		}
		select {
		case blocks := <-replies:
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = io.WriteString(w, anthropicSSEBody(blocks...))
		case <-done:
		}
	}))
	defer provider.Close()
	defer close(done)
	server, stop := startServerForTest(t, serverruntime.Options{})
	defer stop()
	writeChatProviderConfig(t, provider.URL)
	projectID, chatID := createServerTestChat(t, server.URL)
	chatURL := server.URL + "/__solomon/projects/" + projectID + "/chats/" + chatID

	reply := func(stopReason string, blocks ...map[string]any) {
		t.Helper()
		events := append([]map[string]any{{"type": "message_start", "message": map[string]any{"usage": map[string]any{"input_tokens": 1}}}}, blocks...)
		events = append(events, map[string]any{"type": "message_delta", "usage": map[string]any{"output_tokens": 1}, "delta": map[string]any{"stop_reason": stopReason}})
		select {
		case replies <- events:
		case <-time.After(20 * time.Second):
			t.Fatal("the provider request ended early")
		}
	}
	text := func(content string) map[string]any {
		return map[string]any{"type": "content_block_delta", "index": 0, "delta": map[string]any{"type": "text_delta", "text": content}}
	}
	nextRequest := func() string {
		t.Helper()
		select {
		case request := <-requests:
			return request
		case <-time.After(20 * time.Second):
			t.Fatal("the model was not called")
			return ""
		}
	}
	post := func(id, content string) bool {
		t.Helper()
		var result struct{ Accepted bool }
		response := postJSONForServerTest(t, chatURL+"/posted-messages", map[string]string{"request_id": id, "content": content})
		if response.StatusCode != http.StatusOK {
			t.Fatalf("post status = %d", response.StatusCode)
		}
		decodeServerTestJSON(t, response, &result)
		return result.Accepted
	}
	read := func() postedChat {
		t.Helper()
		response, err := http.Get(chatURL)
		if err != nil {
			t.Fatal(err)
		}
		var chat postedChat
		decodeServerTestJSON(t, response, &chat)
		return chat
	}

	if post("early", "is anyone there?") {
		t.Fatal("an idle chat accepted a message")
	}
	streamed := make(chan string, 1)
	go func() {
		response, err := http.Post(chatURL+"/messages", "application/json", strings.NewReader(`{"content":"check the CI","request_id":"first"}`))
		if err != nil {
			streamed <- err.Error()
			return
		}
		defer response.Body.Close()
		body, _ := io.ReadAll(response.Body)
		streamed <- string(body)
	}()
	nextRequest()
	reply("tool_use",
		map[string]any{"type": "content_block_start", "index": 0, "content_block": map[string]any{"type": "tool_use", "id": script.ID, "name": script.Name}},
		map[string]any{"type": "content_block_delta", "index": 0, "delta": map[string]any{"type": "input_json_delta", "partial_json": script.Arguments}})
	nextRequest()
	if post("command", "/compact") {
		t.Fatal("a slash command was posted to the turn")
	}
	if !post("withdrawn", "never mind") {
		t.Fatal("the message to withdraw was refused")
	}
	request, _ := http.NewRequest(http.MethodDelete, chatURL+"/posted-messages/withdrawn", nil)
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	var withdrawal struct{ Withdrawn bool }
	decodeServerTestJSON(t, response, &withdrawal)
	if !withdrawal.Withdrawn {
		t.Fatal("the message was not withdrawn")
	}
	if !post("question", "how is it going?") {
		t.Fatal("the message was refused while a script was running")
	}
	reply("end_turn", text("started"))
	asked := nextRequest()
	if !strings.Contains(asked, "[run-progress]") || !strings.Contains(asked, "how is it going?") || strings.Contains(asked, "never mind") {
		t.Fatalf("unexpected request: %s", asked)
	}

	card := func(status string) {
		t.Helper()
		chat, cards, questions := read(), 0, 0
		for _, message := range chat.Messages {
			if strings.Contains(message.Content, "[run-") {
				t.Fatalf("hidden context is visible: %+v", message)
			}
			if message.RequestID == "question" {
				questions++
			}
			for _, tool := range message.ToolCalls {
				cards++
				if tool.ID != "slow" || !tool.Async || tool.Status != status {
					t.Fatalf("tool=%+v, want an async card with status %q", tool, status)
				}
			}
		}
		if cards != 1 || questions != 1 {
			t.Fatalf("cards=%d questions=%d in %+v", cards, questions, chat)
		}
	}
	card("running")
	stopped := postJSONForServerTest(t, chatURL+"/stop", map[string]string{})
	stopped.Body.Close()
	select {
	case body := <-streamed:
		if !strings.Contains(body, `"type":"user_message"`) {
			t.Fatalf("the stream did not carry the delivered message: %s", body)
		}
	case <-time.After(20 * time.Second):
		t.Fatal("the turn did not stop")
	}
	card("error")
}
