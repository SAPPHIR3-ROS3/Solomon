package test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/cievents"
	agentruntime "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/runtime"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/database"
	claudeint "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/integrations/claude"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/llm"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/tooling"
	"github.com/openai/openai-go/v2"
	"github.com/openai/openai-go/v2/option"
)

type endedTurns struct {
	mu   sync.Mutex
	list []string
}

func (e *endedTurns) note(conversation, reason string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.list = append(e.list, conversation+" "+reason)
}

type sidecarStub struct {
	ended endedTurns

	mu       sync.Mutex
	keys     []string
	sessions []string
	answer   string
}

func (s *sidecarStub) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Key     string  `json:"prompt_cache_key"`
		Session *string `json:"solomon_session"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	s.mu.Lock()
	defer s.mu.Unlock()
	if body.Session != nil {
		s.keys = append(s.keys, body.Key)
		s.sessions = append(s.sessions, *body.Session)
	}
	w.Header().Set("Content-Type", "text/event-stream")
	_, _ = io.WriteString(w, s.answer)
}

func sidecarBackend(t *testing.T, stub *sidecarStub) llm.CompletionBackend {
	t.Helper()
	server := httptest.NewServer(stub)
	t.Cleanup(server.Close)
	inner := &llm.OpenAIBackend{
		Client:   openai.NewClient(option.WithBaseURL(server.URL+"/v1"), option.WithAPIKey("secret"), option.WithMaxRetries(0)),
		Sessions: claudeint.SessionStore{},
		EndTurn:  stub.ended.note,
	}
	return llm.NewResilientBackend(inner, "claude-queue-test", config.APIResiliencePolicy{MaxRetries: 1}, llm.NewCircuitRegistry())
}

func sessionChunk(session string) string {
	return `data: {"id":"chatcmpl-resilience","object":"chat.completion.chunk","created":1,"model":"test","choices":[{"index":0,"delta":{},"finish_reason":null}],"solomon_session":"` + session + `"}` + "\n\n"
}

const queuedChunks = `data: {"id":"chatcmpl-resilience","object":"chat.completion.chunk","created":1,"model":"test","choices":[{"index":0,"delta":{},"finish_reason":null}],"solomon_queue":{"position":2,"reasons":["cpu","memory"]}}` + "\n\n" +
	`data: {"id":"chatcmpl-resilience","object":"chat.completion.chunk","created":1,"model":"test","choices":[{"index":0,"delta":{},"finish_reason":null}],"solomon_queue":{"position":0,"reasons":[]}}` + "\n\n"

func TestClaudeQueueIsShownInTheChat(t *testing.T) {
	stub := &sidecarStub{answer: queuedChunks + openaiResilienceOKSSE()}
	events := &postedEvents{}
	rt := newTurnLoopRuntime(t, sidecarBackend(t, stub), nil, func(rt *agentruntime.Runtime) { rt.EventSink = events })
	if err := rt.RunAgentTurnsForTest(t.Context()); err != nil {
		t.Fatal(err)
	}
	var positions []int
	for _, event := range events.list {
		if event["type"] == cievents.TypeAssistantQueued {
			positions = append(positions, event["position"].(int))
			if len(positions) == 1 && event["message"] != "In queue, position 2: CPU and memory above 80%" {
				t.Fatalf("message=%v", event["message"])
			}
		}
	}
	if !slices.Equal(positions, []int{2, 0}) {
		t.Fatalf("positions=%v", positions)
	}
}

func TestClaudeSessionIsKeptInTheDatabase(t *testing.T) {
	const saved, next = "c2F2ZWQ=", "bmV4dA=="
	failure := "data: {\"error\":{\"message\":\"Prompt is too long\",\"code\":400}}\n\n"
	for _, test := range []struct{ name, answer, want string }{
		{"finished", openaiResilienceOKSSE(), next},
		{"failed", failure, saved},
	} {
		t.Run(test.name, func(t *testing.T) {
			stub := &sidecarStub{answer: sessionChunk(next) + test.answer}
			rt := newTurnLoopRuntime(t, sidecarBackend(t, stub), nil, nil)
			store := claudeint.SessionStore{}
			if err := store.Save(t.Context(), "turn-loop-test", saved); err != nil {
				t.Fatal(err)
			}
			if err := rt.RunAgentTurnsForTest(t.Context()); (err != nil) != (test.name == "failed") {
				t.Fatalf("turn error=%v", err)
			}
			if !slices.Equal(stub.keys, []string{"turn-loop-test"}) || !slices.Equal(stub.sessions, []string{saved}) {
				t.Fatalf("keys=%v sessions=%v", stub.keys, stub.sessions)
			}
			if kept, err := store.Load(t.Context(), "turn-loop-test"); err != nil || kept != test.want {
				t.Fatalf("session=%q err=%v", kept, err)
			}
		})
	}
}

func TestTemporaryClaudeChatStaysInMemory(t *testing.T) {
	stub := &sidecarStub{answer: sessionChunk("Zmlyc3Q=") + openaiResilienceOKSSE()}
	backend := sidecarBackend(t, stub)
	for range 2 {
		rt := newTurnLoopRuntime(t, backend, nil, func(rt *agentruntime.Runtime) { rt.EphemeralSession = true })
		if err := rt.RunAgentTurnsForTest(t.Context()); err != nil {
			t.Fatal(err)
		}
		if kept, err := (claudeint.SessionStore{}).Load(t.Context(), "turn-loop-test"); err != nil || kept != "" {
			t.Fatalf("saved=%q err=%v", kept, err)
		}
	}
	if !slices.Equal(stub.sessions, []string{"", "Zmlyc3Q="}) {
		t.Fatalf("sessions=%v", stub.sessions)
	}
}

func TestClaudeSubagentKeepsItsOwnSession(t *testing.T) {
	stub := &sidecarStub{answer: sessionChunk("Zmlyc3Q=") + openaiResilienceOKSSE()}
	rt := newTurnLoopRuntime(t, sidecarBackend(t, stub), nil, nil)
	result, err := rt.RunSubagentToolForTest(t.Context(), agentruntime.NestedRunConfig{Task: "check", ProjectHex: testProjectHex})
	if err != nil {
		t.Fatal(err)
	}
	if kept, err := (claudeint.SessionStore{}).Load(t.Context(), result.SubchatID); err != nil || result.SubchatID == "" || kept != "Zmlyc3Q=" {
		t.Fatalf("subchat=%q session=%q err=%v", result.SubchatID, kept, err)
	}
}

func TestClaudeSessionFollowsItsChatForThirtyDays(t *testing.T) {
	db := openTestDatabase(t, t.TempDir(), database.Data)
	save := func(conversation string) {
		if err := database.SaveClaudeSession(t.Context(), db, conversation, []byte("session")); err != nil {
			t.Fatal(err)
		}
	}
	for _, conversation := range []string{"newchat-1", "agent", "old", "kept"} {
		save(conversation)
	}
	for _, statement := range []string{
		"INSERT INTO chat_session(sha256, project_id, chat_id, epoch_ns, format_version, title, last_activity, last_user_activity, metadata) VALUES ('" + strings.Repeat("a", 64) + "', 'p', 'newchat-1', 1, 1, '', '', '', '{}')",
		"INSERT INTO agent_session(storage_scope, agent_id, sha256, project_id, origin, status, epoch_ns, format_version, metadata) VALUES ('s', 'agent', 'b', 'p', 'o', 'done', 1, 1, '{}')",
		"UPDATE chat_session SET chat_id = 'chat'",
		"DELETE FROM chat_session",
		"DELETE FROM agent_session",
		"UPDATE claude_session SET epoch_ns = 1 WHERE conversation = 'old'",
	} {
		if _, err := db.Exec(statement); err != nil {
			t.Fatal(err)
		}
		if strings.HasPrefix(statement, "UPDATE chat_session") {
			if content, err := database.ClaudeSession(t.Context(), db, "chat"); err != nil || string(content) != "session" {
				t.Fatalf("renamed=%q err=%v", content, err)
			}
		}
	}
	save("new")
	var left string
	if err := db.QueryRow("SELECT group_concat(conversation, ' ') FROM (SELECT conversation FROM claude_session ORDER BY conversation)").Scan(&left); err != nil || left != "kept new" {
		t.Fatalf("left=%q err=%v", left, err)
	}
}

func TestClaudeSidecarLearnsHowEachTurnEnded(t *testing.T) {
	toolCall := `data: {"id":"chatcmpl-resilience","object":"chat.completion.chunk","created":1,"model":"test","choices":[{"index":0,"delta":{"tool_calls":[{"index":0,"id":"a","type":"function","function":{"name":"searchTools","arguments":"{\"query\":\"shell\",\"intent\":\"find\"}"}}]},"finish_reason":"tool_calls"}]}` + "\n\ndata: [DONE]\n\n"
	for reason, answer := range map[string]string{
		llm.TurnFinished: openaiResilienceOKSSE(),
		llm.TurnFailed:   "data: {\"error\":{\"message\":\"Prompt is too long\",\"code\":400}}\n\n",
		llm.TurnStopped:  toolCall,
	} {
		t.Run(reason, func(t *testing.T) {
			stub := &sidecarStub{answer: answer}
			ctx, stop := context.WithCancel(t.Context())
			defer stop()
			defer agentruntime.SetExecToolHookForTest(func(context.Context, tooling.Invocation) (any, error) {
				stop()
				return nil, context.Canceled
			})()
			rt := newTurnLoopRuntime(t, sidecarBackend(t, stub), nil, nil)
			_ = rt.RunAgentTurnsForTest(ctx)
			if want := []string{"turn-loop-test " + reason}; !slices.Equal(stub.ended.list, want) {
				t.Fatalf("ended=%v want=%v", stub.ended.list, want)
			}
		})
	}
	stub := &sidecarStub{answer: openaiResilienceOKSSE()}
	rt := newTurnLoopRuntime(t, sidecarBackend(t, stub), nil, nil)
	result, err := rt.RunSubagentToolForTest(t.Context(), agentruntime.NestedRunConfig{Task: "check", ProjectHex: testProjectHex})
	if err != nil || !slices.Equal(stub.ended.list, []string{result.SubchatID + " " + llm.TurnFinished}) {
		t.Fatalf("subagent ended=%v err=%v", stub.ended.list, err)
	}
}
