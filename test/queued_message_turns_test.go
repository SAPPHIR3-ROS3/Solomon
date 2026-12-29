package test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/runs"
	serverruntime "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/server"
)

func TestInboxKeepsPostedMessagesWhenTheTurnEnds(t *testing.T) {
	inbox := &runs.Inbox{}
	inbox.Begin()
	inbox.Begin()
	inbox.Post(runs.Message{Text: "hello", RequestID: "waiting"})
	inbox.EndTurn("next")
	inbox.Finish(runs.Message{Text: "finished"})
	taken, err := inbox.Take(t.Context(), true)
	if err != nil || len(taken) != 1 || taken[0].Text != "finished" {
		t.Fatalf("taken=%+v err=%v: a message was delivered to a turn that will not answer it", taken, err)
	}
	if !inbox.Withdraw("next") {
		t.Fatal("the end of the turn was not taken back")
	}
	if taken, err = inbox.Take(t.Context(), true); err != nil || len(taken) != 1 || taken[0].RequestID != "waiting" {
		t.Fatalf("taken=%+v err=%v: the posted message was lost", taken, err)
	}
}

// The next message must be accepted as soon as the chat reads as idle, after a
// stop and after a turn that ended for a queued message.
func TestServerAcceptsTheQueuedMessageAfterTheTurnCloses(t *testing.T) {
	for _, stopped := range []bool{true, false} {
		t.Run(map[bool]string{true: "stopped", false: "ended"}[stopped], func(t *testing.T) {
			requests, replies, done := make(chan string, 4), make(chan []map[string]any), make(chan struct{})
			provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				raw, _ := io.ReadAll(r.Body)
				var request struct{ Stream bool }
				if json.Unmarshal(raw, &request) != nil || !request.Stream {
					w.Header().Set("Content-Type", "application/json")
					_, _ = io.WriteString(w, `{"content":[{"type":"text","text":"title"}],"usage":{"input_tokens":1,"output_tokens":1}}`)
					return
				}
				requests <- string(raw)
				select {
				case blocks := <-replies:
					w.Header().Set("Content-Type", "text/event-stream")
					_, _ = io.WriteString(w, anthropicSSEBody(blocks...))
				case <-r.Context().Done():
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
			send := func(id, content string) <-chan string {
				streamed := make(chan string, 1)
				go func() {
					response, err := http.Post(chatURL+"/messages", "application/json", strings.NewReader(`{"content":"`+content+`","request_id":"`+id+`"}`))
					if err != nil {
						streamed <- err.Error()
						return
					}
					defer response.Body.Close()
					body, _ := io.ReadAll(response.Body)
					streamed <- response.Status + "\n" + string(body)
				}()
				return streamed
			}
			receive := func(from <-chan string, what string) string {
				t.Helper()
				select {
				case value := <-from:
					return value
				case <-time.After(20 * time.Second):
					t.Fatal(what)
					return ""
				}
			}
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

			first := send("first", "look around")
			receive(requests, "the model was not called")
			if stopped {
				postJSONForServerTest(t, chatURL+"/stop?subagents=true&request_id=first", map[string]string{}).Body.Close()
				for deadline := time.Now().Add(20 * time.Second); ; time.Sleep(5 * time.Millisecond) {
					response, err := http.Get(chatURL)
					if err != nil {
						t.Fatal(err)
					}
					var chat postedChat
					decodeServerTestJSON(t, response, &chat)
					if chat.Status != "running" {
						break
					}
					if time.Now().After(deadline) {
						t.Fatal("the chat did not stop")
					}
				}
			} else {
				request, _ := http.NewRequest(http.MethodPut, chatURL+"/posted-messages/next", nil)
				response, err := http.DefaultClient.Do(request)
				if err != nil {
					t.Fatal(err)
				}
				response.Body.Close()
				reply("tool_use",
					map[string]any{"type": "content_block_start", "index": 0, "content_block": map[string]any{"type": "tool_use", "id": "search", "name": "searchTools"}},
					map[string]any{"type": "content_block_delta", "index": 0, "delta": map[string]any{"type": "input_json_delta", "partial_json": searchToolsArgs()}})
				receive(first, "the turn did not end")
			}

			next := send("next", "change of plan")
			asked := receive(requests, "the queued message did not reach the model")
			if !strings.Contains(asked, "look around") || !strings.Contains(asked, "change of plan") || strings.Contains(asked, "tool_result") == stopped {
				t.Fatalf("unexpected request: %s", asked)
			}
			reply("end_turn", map[string]any{"type": "content_block_delta", "index": 0, "delta": map[string]any{"type": "text_delta", "text": "new answer"}})
			if body := receive(next, "the next turn did not end"); !strings.HasPrefix(body, "200") || !strings.Contains(body, "new answer") || !strings.Contains(body, `"exit_code":0`) {
				t.Fatalf("the queued message was not answered: %s", body)
			}
		})
	}
}
