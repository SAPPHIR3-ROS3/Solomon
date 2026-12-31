package test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/cievents"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/runs"
	agentruntime "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/runtime"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/chatstore"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/llm"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/memory"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/usage"
)

type postedEvents struct {
	mu   sync.Mutex
	list []cievents.Event
}

func (s *postedEvents) Emit(event cievents.Event) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.list = append(s.list, event)
}
func (s *postedEvents) StreamMode() bool         { return true }
func (s *postedEvents) Events() []cievents.Event { return nil }
func (s *postedEvents) FlushReport(cievents.ReportMeta, int, string, string, any) error {
	return nil
}

func TestUserMessageIsAnsweredWhileAScriptRuns(t *testing.T) {
	started, answer := make(chan struct{}), make(chan struct{})
	finish := sync.OnceFunc(func() { close(answer) })
	begin := sync.OnceFunc(func() { close(started) })
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		begin()
		<-answer
	}))
	defer server.Close()
	defer finish()
	curl := "curl"
	if runtime.GOOS == "windows" {
		curl = "curl.exe"
	}
	var rt *agentruntime.Runtime
	turns, accepted := 0, false
	backend := &turnScriptBackend{protocol: llm.ProtocolOpenAI, turns: []llm.AssistantTurnResult{
		{ToolCalls: []llm.AssistantToolCall{scriptCall("slow", scriptWithCommand(curl+" -sS --noproxy 127.0.0.1 "+server.URL, true), map[string]any{"run_in_background": true})}},
		{Content: "started"},
		{Content: "still running"},
		{Content: "finished"},
	}, onTurn: func() {
		turns++
		if turns == 2 {
			select {
			case <-started:
			case <-t.Context().Done():
			case <-time.After(30 * time.Second):
				t.Error("the script never reached its command")
			}
			accepted = rt.PostUserMessage("request-1", "how is it going?")
		}
		if turns == 3 {
			finish()
		}
	}}
	events := &postedEvents{}
	rt = newTurnLoopRuntime(t, backend, nil, func(rt *agentruntime.Runtime) { rt.EventSink = events })
	save(t, testProjectHex, "old", memory.Entry{Text: "Progress goes in one line", Keywords: "going", Room: "style"})
	ctx := usage.WithPolicy(t.Context(), usage.Policy{Level: "ask-execution", Root: rt.ProjRoot, Files: "workspace",
		Approve: func(context.Context, usage.Request) error { return nil }})
	if err := rt.RunAgentTurnsForTest(ctx); err != nil {
		t.Fatal(err)
	}
	if !accepted {
		t.Fatal("the message was refused while a script was running")
	}
	messages := rt.Session.Messages
	at := slices.IndexFunc(messages, func(message chatstore.Message) bool { return message.RequestID == "request-1" })
	if at < 1 || messages[at].GUIHidden || messages[at].Content != "how is it going?" || !messages[at].CpSeqSet || len(messages[at].Memories) != 1 {
		t.Fatalf("user message at %d: %+v", at, messages)
	}
	progress := messages[at-1]
	for _, want := range []string{"[run-progress]", `"runId"`, "script slow", "shell: pause", "first line"} {
		if !strings.Contains(progress.Content, want) {
			t.Fatalf("missing %q in %q", want, progress.Content)
		}
	}
	if !progress.GUIHidden || messages[at+1].Content != "still running" {
		t.Fatalf("progress=%+v reply=%+v", progress, messages[at+1])
	}
	if !strings.HasPrefix(messages[at+2].Content, "[run-completed]") || messages[len(messages)-1].Content != "finished" {
		t.Fatalf("the completion notice is missing: %+v", messages[at+1:])
	}
	if !slices.ContainsFunc(events.list, func(event cievents.Event) bool { return event["type"] == cievents.TypeUserMessage }) {
		t.Fatal("the surface was not told about the delivered message")
	}
	if rt.PostUserMessage("request-2", "too late") {
		t.Fatal("a message was accepted with nothing running")
	}
}

func TestInboxPostsOnlyWhileWorkIsRunning(t *testing.T) {
	inbox := &runs.Inbox{}
	message := runs.Message{Text: "hello", RequestID: "one"}
	if inbox.Post(message) {
		t.Fatal("an idle inbox accepted a message")
	}
	inbox.Begin()
	posted := inbox.Posted()
	if !inbox.Post(message) || !inbox.Post(message) {
		t.Fatal("the message was refused")
	}
	<-posted
	<-inbox.Posted()
	if !inbox.Withdraw("one") || inbox.Withdraw("one") {
		t.Fatal("the message was not withdrawn exactly once")
	}
	inbox.Post(message)
	taken, err := inbox.Take(t.Context(), true)
	if err != nil || len(taken) != 1 || taken[0].RequestID != "one" {
		t.Fatalf("taken=%+v err=%v", taken, err)
	}
	select {
	case <-inbox.Posted():
		t.Fatal("a delivered message still interrupts waits")
	default:
	}
}
