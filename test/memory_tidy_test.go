package test

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/tools"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/llm"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/memory"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/memory/capture"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/usage"
)

func saveAt(t *testing.T, project, chat string, daysAgo int, entry memory.Entry) memory.Drawer {
	t.Helper()
	entry.Wing, entry.Room = "w", "r"
	saved, err := memory.Remember(t.Context(), memory.Origin{Project: project, Chat: chat, At: captureNow.AddDate(0, 0, -daysAgo)}, entry)
	if err != nil {
		t.Fatal(err)
	}
	return saved
}

func TestMergeKeepsHistorySourcesAndLinks(t *testing.T) {
	setSolomonHome(t, t.TempDir())
	here := memory.Scope{Project: "a"}
	old := saveAt(t, "a", "one", 9, memory.Entry{Kind: "fact", Text: "Porta 7070"})
	old, err := memory.Update(t.Context(), here, memory.Origin{Project: "a", Chat: "two", At: captureNow.AddDate(0, 0, -8)}, old.ID, memory.Entry{Text: "Porta 8080"})
	if err != nil {
		t.Fatal(err)
	}
	recent := saveAt(t, "a", "three", 1, memory.Entry{Kind: "fact", Text: "Il server ascolta sulla 9090"})
	other := saveAt(t, "a", "one", 1, memory.Entry{Kind: "fact", Text: "Altro"})
	rule := saveAt(t, "a", "one", 9, memory.Entry{Kind: "rule", Text: "Regola"})
	elsewhere := saveAt(t, "b", "one", 9, memory.Entry{Kind: "fact", Text: "Altrove"})
	for _, ends := range [][2]string{{old.ID, other.ID}, {recent.ID, old.ID}} {
		if _, err := memory.Connect(t.Context(), here, ends[0], ends[1], "related"); err != nil {
			t.Fatal(err)
		}
	}
	for name, ids := range map[string][2]string{
		"recent into old": {old.ID, recent.ID}, "rule": {recent.ID, rule.ID}, "another project": {recent.ID, elsewhere.ID},
		"itself": {recent.ID, recent.ID}, "unknown": {recent.ID, "d999"}, "room": {recent.ID, recent.RoomID},
	} {
		if err := memory.Merge(t.Context(), "a", ids[0], []string{old.ID, ids[1]}, "", ""); err == nil {
			t.Errorf("merged %s", name)
		}
	}
	if got := len(recall(t, here, memory.Query{}).Memories); got != 4 {
		t.Fatalf("a refused merge changed the memories: %d", got)
	}
	if err := memory.Merge(t.Context(), "a", recent.ID, []string{old.ID}, "Il server ascolta sulla porta 9090", ""); err != nil {
		t.Fatal(err)
	}
	found := recall(t, here, memory.Query{Text: "9090"})
	merged := found.Memories[0]
	if merged.ID != recent.ID || merged.Text != "Il server ascolta sulla porta 9090" || merged.UpdatedAt != recent.UpdatedAt || strings.Join(merged.Chats, " ") != "one two three" {
		t.Fatalf("merged = %+v", merged)
	}
	if len(found.Links) != 1 || found.Links[0].From != recent.ID || found.Links[0].To != other.ID {
		t.Fatalf("links = %+v", found.Links)
	}
	if got := texts(recall(t, here, memory.Query{Text: "8080"})); got != "" {
		t.Fatalf("the merged memory is still there: %q", got)
	}
}

func TestMemoryQueueTidiesNewMemories(t *testing.T) {
	rig := newQueueRig(t)
	first := saveAt(t, "a", "one", 9, memory.Entry{Kind: "fact", Text: "Usa Postgres", Keywords: "database"})
	second := saveAt(t, "a", "two", 1, memory.Entry{Kind: "decision", Text: "Usa SQLite", Keywords: "database"})
	for index := range 17 {
		saveAt(t, "a", "one", 5, memory.Entry{Kind: "fact", Text: fmt.Sprintf("Nota %d", index)})
	}
	rig.expect("too few new memories", "")
	saveAt(t, "a", "one", 5, memory.Entry{Kind: "fact", Text: "Nota finale"})
	rig.backend.answer = func(request llm.SimpleCompletionRequest) (string, error) {
		if !strings.Contains(request.System, "merge") || !strings.Contains(request.User, first.ID+" (fact") || !strings.Contains(request.User, second.ID+" (decision") {
			t.Errorf("request = %s\n%s", request.System, request.User)
		}
		return "{\"merges\":[{\"keep\":\"d999\",\"drop\":[\"" + first.ID + "\"]},{\"keep\":\"" + second.ID + "\",\"drop\":[\"" + first.ID + "\"]}]}", nil
	}
	rig.work()
	if got := texts(recall(t, memory.Scope{Project: "a"}, memory.Query{Text: "database"})); got != "Usa SQLite" || len(rig.backend.asked) != 1 {
		t.Fatalf("memories = %q after %d requests", got, len(rig.backend.asked))
	}
	rig.chat("a", talk("chat", captureNow, questions("chat")...))
	rig.expect("tidying counts for the pace", "")
	if waiting := rig.status().Waiting; waiting != "pace" {
		t.Fatalf("waiting = %q", waiting)
	}
	rig.backend.answer = nil
	rig.now = rig.now.Add(time.Hour)
	rig.expect("then the chat", "chat")
	for index := range 20 {
		saveAt(t, "", "one", 0, memory.Entry{Kind: "fact", Text: fmt.Sprintf("Ovunque %d", index), Everywhere: true})
	}
	rig.backend.answer = func(llm.SimpleCompletionRequest) (string, error) { return "", errors.New("offline") }
	rig.now = rig.now.Add(time.Hour)
	before := len(rig.backend.asked)
	rig.work()
	rig.now = rig.now.Add(time.Hour)
	rig.work()
	if asked := len(rig.backend.asked) - before; asked != 1 {
		t.Fatalf("a failed tidying was repeated %d times", asked)
	}
}

func TestMemoryProgressTool(t *testing.T) {
	rig := newQueueRig(t)
	env := &tools.Env{ProjHex: "a", ChatID: "chat"}
	progress := func(level string, args map[string]any) (map[string]any, error) {
		return callMemory(usage.WithPolicy(t.Context(), usage.Policy{Level: level}), env, "chat", "memoryProgress", args)
	}
	if got, err := progress("read-only", map[string]any{}); err != nil || got["waiting"] != "not started yet" {
		t.Fatalf("before the start = %v, %v", got, err)
	}
	rig.chat("a", talk("one", captureNow, questions("one")...))
	rig.chat("a", talk("two", captureNow.Add(-time.Hour), questions("two")...))
	rig.expect("first", "one")
	if got, err := progress("read-only", map[string]any{}); err != nil || got["read"] != 1.0 || got["remaining"] != 1.0 || got["waiting"] != "pace" || got["next_at"] != "2026-12-30T12:30:00Z" {
		t.Fatalf("progress = %v, %v", got, err)
	}
	if _, err := progress("read-only", map[string]any{"readNow": 1}); err == nil {
		t.Fatal("a read-only chat changed the queue")
	}
	for _, chats := range []int{-1, 501} {
		if _, err := progress("ask-execution", map[string]any{"readNow": chats}); err == nil {
			t.Fatalf("readNow accepted %d", chats)
		}
	}
	if got, err := progress("ask-execution", map[string]any{"readNow": 3}); err != nil || got["urgent"] != 3.0 {
		t.Fatalf("readNow = %v, %v", got, err)
	}
	rig.expect("immediately", "two")
	if status, err := capture.ReadStatus(t.Context()); err != nil || status.Urgent != 0 || status.Read != 2 {
		t.Fatalf("status = %+v, %v", status, err)
	}
}
