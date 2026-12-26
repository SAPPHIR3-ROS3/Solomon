package test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/runs"
	agentruntime "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/runtime"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/llm"
	serverruntime "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/server"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/tooling"
)

func TestTurnEndsAfterTheCurrentToolCall(t *testing.T) {
	call := func(id, name string) llm.AssistantToolCall {
		return llm.AssistantToolCall{ID: id, Name: name, Arguments: searchToolsArgs()}
	}
	for name, test := range map[string]struct {
		calls    []llm.AssistantToolCall
		withdraw bool
		executed int
		requests int
	}{
		"one call":         {calls: []llm.AssistantToolCall{call("a", "searchTools")}, executed: 1, requests: 1},
		"sequential calls": {calls: []llm.AssistantToolCall{call("a", "settings"), call("b", "settings")}, executed: 1, requests: 1},
		"withdrawn":        {calls: []llm.AssistantToolCall{call("a", "searchTools")}, withdraw: true, executed: 1, requests: 2},
	} {
		t.Run(name, func(t *testing.T) {
			backend := &turnScriptBackend{protocol: llm.ProtocolOpenAI, turns: []llm.AssistantTurnResult{{ToolCalls: test.calls}, {Content: "done"}}}
			var rt *agentruntime.Runtime
			executed := 0
			defer agentruntime.SetExecToolHookForTest(func(context.Context, tooling.Invocation) (any, error) {
				executed++
				rt.EndTurnFor("next")
				if test.withdraw && !rt.WithdrawUserMessage("next") {
					t.Error("the request to end the turn was not withdrawn")
				}
				return map[string]any{"ok": true}, nil
			})()
			rt = newTurnLoopRuntime(t, backend, nil, nil)
			if err := rt.RunAgentTurnsForTest(t.Context()); err != nil {
				t.Fatal(err)
			}
			if executed != test.executed || backend.turnN != test.requests {
				t.Fatalf("executed=%d requests=%d", executed, backend.turnN)
			}
			results := 0
			for _, message := range rt.Session.Messages {
				if message.Role != "tool" {
					continue
				}
				results++
				if skipped := strings.Contains(message.Content, "not executed"); skipped != (results > test.executed) {
					t.Fatalf("result %d = %s", results, message.Content)
				}
			}
			if results != len(test.calls) {
				t.Fatalf("results=%d, want one for each of the %d calls", results, len(test.calls))
			}
		})
	}
}

func TestInboxStopsWaitingWhenTheTurnEnds(t *testing.T) {
	inbox := &runs.Inbox{}
	inbox.Begin()
	posted, taken := inbox.Posted(), make(chan error, 1)
	go func() {
		_, err := inbox.Take(t.Context(), true)
		taken <- err
	}()
	inbox.EndTurn("next")
	<-posted
	<-inbox.Posted()
	if err := <-taken; err != nil || !inbox.Ending() {
		t.Fatalf("ending=%v err=%v", inbox.Ending(), err)
	}
	if inbox.Withdraw("") || inbox.Withdraw("other") || !inbox.Withdraw("next") || inbox.Ending() {
		t.Fatal("only the message that ends the turn can take it back")
	}
}

func TestServerEndsTheTurnForAQueuedMessage(t *testing.T) {
	requests, release, done := make(chan struct{}, 4), make(chan struct{}), make(chan struct{})
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request struct{ Stream bool }
		if json.NewDecoder(r.Body).Decode(&request) != nil || !request.Stream {
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"content":[{"type":"text","text":"title"}],"usage":{"input_tokens":1,"output_tokens":1}}`)
			return
		}
		requests <- struct{}{}
		select {
		case <-release:
		case <-done:
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, anthropicSSEBody(
			map[string]any{"type": "message_start", "message": map[string]any{"usage": map[string]any{"input_tokens": 1}}},
			map[string]any{"type": "content_block_start", "index": 0, "content_block": map[string]any{"type": "tool_use", "id": "search", "name": "searchTools"}},
			map[string]any{"type": "content_block_delta", "index": 0, "delta": map[string]any{"type": "input_json_delta", "partial_json": searchToolsArgs()}},
			map[string]any{"type": "message_delta", "usage": map[string]any{"output_tokens": 1}, "delta": map[string]any{"stop_reason": "tool_use"}},
		))
	}))
	defer provider.Close()
	defer close(done)
	server, stop := startServerForTest(t, serverruntime.Options{})
	defer stop()
	writeChatProviderConfig(t, provider.URL)
	projectID, chatID := createServerTestChat(t, server.URL)
	chatURL := server.URL + "/__solomon/projects/" + projectID + "/chats/" + chatID
	endTurn := func() bool {
		t.Helper()
		request, err := http.NewRequest(http.MethodPut, chatURL+"/posted-messages/next", nil)
		if err != nil {
			t.Fatal(err)
		}
		response, err := http.DefaultClient.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		var result struct{ Accepted bool }
		decodeServerTestJSON(t, response, &result)
		return result.Accepted
	}
	if endTurn() {
		t.Fatal("an idle chat accepted the end of its turn")
	}
	streamed := make(chan string, 1)
	go func() {
		response, err := http.Post(chatURL+"/messages", "application/json", strings.NewReader(`{"content":"look around","request_id":"first"}`))
		if err != nil {
			streamed <- err.Error()
			return
		}
		defer response.Body.Close()
		body, _ := io.ReadAll(response.Body)
		streamed <- string(body)
	}()
	select {
	case <-requests:
	case <-time.After(20 * time.Second):
		t.Fatal("the model was not called")
	}
	if !endTurn() {
		t.Fatal("the running turn did not accept its end")
	}
	close(release)
	select {
	case body := <-streamed:
		if !strings.Contains(body, `"type":"tool_result"`) || !strings.Contains(body, `"exit_code":0`) {
			t.Fatalf("the turn did not end well after its tool call: %s", body)
		}
	case <-time.After(20 * time.Second):
		t.Fatal("the turn did not end")
	}
	if len(requests) != 0 {
		t.Fatal("the model was called again after the tool call")
	}
}
