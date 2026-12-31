package test

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/chatstore"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/llm"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/memory"
)

func relevant(t *testing.T, project, text string) string {
	t.Helper()
	notes, err := memory.Relevant(t.Context(), memory.Scope{Project: project}, text)
	if err != nil {
		t.Fatal(err)
	}
	var list []string
	for _, note := range notes {
		list = append(list, note.Text)
	}
	return strings.Join(list, " | ")
}

func TestMemoriesReachTheChatOnce(t *testing.T) {
	backend := &turnScriptBackend{protocol: llm.ProtocolOpenAI, turns: []llm.AssistantTurnResult{{Content: "one"}, {Content: "two"}, {Content: "three"}, {Content: "four"}}}
	rt := newTurnLoopRuntime(t, backend, &chatstore.Session{ID: "memories"}, nil)
	save(t, testProjectHex, "old", memory.Entry{Kind: "decision", Text: "Usiamo SQLite", Keywords: "database", Room: "dati"})
	save(t, "other", "old", memory.Entry{Text: "Altrove Postgres", Keywords: "database", Room: "dati"})
	save(t, "other", "old", memory.Entry{Kind: "preference", Text: "Risposte brevi", Room: "stile", Everywhere: true})
	save(t, testProjectHex, "old", memory.Entry{Kind: "rule", Text: "Regola in attesa", Keywords: "database", Room: "stile"})
	ask := func(line string) (string, chatstore.Message) {
		t.Helper()
		if err := rt.RunPromptOnce(t.Context(), line); err != nil {
			t.Fatal(err)
		}
		request := backend.requests[len(backend.requests)-1]
		return request.System, request.Messages[len(request.Messages)-1]
	}
	const question = "quale database usiamo?"
	system, message := ask(question)
	if !strings.Contains(system, "Risposte brevi") || strings.Contains(system, "in attesa") || strings.Contains(system, "SQLite") {
		t.Fatal("the system prompt has the wrong memories")
	}
	if message.Content != question || len(message.Memories) != 1 || message.Memories[0].Text != "Usiamo SQLite" {
		t.Fatalf("message = %+v", message)
	}
	wire, err := json.Marshal(llm.MessageParams("", []chatstore.Message{message}, nil))
	if err != nil || !strings.Contains(string(wire), question) || !strings.Contains(string(wire), "Usiamo SQLite") {
		t.Fatalf("wire = %s, %v", wire, err)
	}
	if history, err := llm.CursorAgentHistoryForTest([]chatstore.Message{message, {Role: "user", Content: "next"}}, nil); err != nil || len(history) != 1 || !strings.Contains(string(history[0]), "Usiamo SQLite") {
		t.Fatalf("cursor history = %s, %v", history, err)
	}
	if merged, err := rt.ToolEnvForTest().MergeInstructionBlock("subagent"); err != nil || !strings.Contains(merged, "Risposte brevi") || !strings.HasSuffix(merged, "subagent") {
		t.Fatalf("subagent prompt = %q, %v", merged, err)
	}
	save(t, testProjectHex, "old", memory.Entry{Kind: "preference", Text: "Tema scuro", Room: "stile"})
	for _, line := range []string{question, "ok grazie"} {
		if next, message := ask(line); next != system || len(message.Memories) != 0 {
			t.Fatalf("after %q: same prompt %v, memories %+v", line, next == system, message.Memories)
		}
	}
	chatstore.ApplyCompaction(rt.Session, "summary", time.Now())
	if system, message := ask(question); !strings.Contains(system, "Tema scuro") || len(message.Memories) != 1 {
		t.Fatalf("after compaction: %+v", message.Memories)
	}
}

func TestRelevantMemoriesNeedEnoughEvidence(t *testing.T) {
	setSolomonHome(t, t.TempDir())
	if got := relevant(t, "a", "database"); got != "" {
		t.Fatalf("empty memory = %q", got)
	}
	save(t, "a", "one", memory.Entry{Text: "La scheda grafica è una RTX", Keywords: "gpu", Room: "computer"})
	save(t, "a", "one", memory.Entry{Text: "Il colore dei bottoni è blu", Room: "interfaccia"})
	for index := range 8 {
		save(t, "a", "one", memory.Entry{Text: fmt.Sprintf("Nota %d", index), Keywords: "solomon", Room: "note"})
	}
	var filler strings.Builder
	for index := range 40 {
		fmt.Fprintf(&filler, " riempitivo%d", index)
	}
	for text, want := range map[string]string{
		"che gpu ho?":                      "La scheda grafica è una RTX",
		"cambia il bottone":                "",
		"cambia colore al bottone":         "Il colore dei bottoni è blu",
		"cambia solomon":                   "",
		"ok grazie":                        "",
		"colore bottone" + filler.String(): "",
	} {
		if got := relevant(t, "a", text); got != want {
			t.Errorf("%.30q = %q, want %q", text, got, want)
		}
	}
}

func TestRecalledMemoriesStayOutOfSkills(t *testing.T) {
	session := &chatstore.Session{ID: "skill"}
	message := chatstore.Message{Role: "user", Content: "/demo", APIContent: "Apply the agent skill \"demo\":\n\nbody", Memories: []memory.Note{{ID: "d1", Kind: "fact", Text: "ricordo"}}}
	session.Capabilities.CaptureUser(message)
	if skill := string(session.Capabilities.LoadedSkills["demo"]); !strings.Contains(skill, "body") || strings.Contains(skill, "ricordo") {
		t.Fatalf("skill = %s", skill)
	}
	session.Messages = []chatstore.Message{{Role: "assistant", ToolCalls: []chatstore.ToolCall{{Name: "remember", Arguments: "{\"text\":\"appena salvato\"}"}}}, message}
	unseen := session.UnseenMemories([]memory.Note{{Text: "ricordo"}, {Text: "appena salvato"}, {Text: "nuovo"}})
	if len(unseen) != 1 || unseen[0].Text != "nuovo" {
		t.Fatalf("unseen = %+v", unseen)
	}
}

func TestRenamedChatKeepsItsMemories(t *testing.T) {
	setSolomonHome(t, t.TempDir())
	if err := memory.RenameChat(t.Context(), "a", "temporary", "final"); err != nil {
		t.Fatal(err)
	}
	save(t, "a", "temporary", memory.Entry{Text: "alpha", Room: "r"})
	if err := memory.RenameChat(t.Context(), "a", "temporary", "final"); err != nil {
		t.Fatal(err)
	}
	if found := recall(t, memory.Scope{Project: "a"}, memory.Query{}); strings.Join(found.Memories[0].Chats, " ") != "final" {
		t.Fatalf("chats = %v", found.Memories[0].Chats)
	}
	if err := memory.ForgetChats(t.Context(), "a", []string{"final"}); err != nil {
		t.Fatal(err)
	}
	if found := recall(t, memory.Scope{Project: "a"}, memory.Query{}); len(found.Memories) != 0 {
		t.Fatalf("left = %q", texts(found))
	}
}
