package test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/tools"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/chatstore"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/memory"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/project"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/sandbox/compile"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/sandbox/parent"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/tooling"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/tooloutput"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/usage"
)

func save(t *testing.T, project, chat string, entry memory.Entry) memory.Drawer {
	t.Helper()
	if entry.Kind == "" {
		entry.Kind = "fact"
	}
	if entry.Wing == "" {
		entry.Wing = "w"
	}
	saved, err := memory.Remember(t.Context(), memory.Origin{Project: project, Chat: chat}, entry)
	if err != nil {
		t.Fatal(err)
	}
	return saved
}

func recall(t *testing.T, scope memory.Scope, query memory.Query) *memory.Recollection {
	t.Helper()
	found, err := memory.Recall(t.Context(), scope, query)
	if err != nil {
		t.Fatal(err)
	}
	return found
}

func texts(found *memory.Recollection) string {
	var list []string
	for _, drawer := range found.Memories {
		list = append(list, drawer.Text)
	}
	return strings.Join(list, " | ")
}

func TestMemoryRecallFindsWordsAndExplains(t *testing.T) {
	setSolomonHome(t, t.TempDir())
	save(t, "a", "one", memory.Entry{Kind: "decision", Text: "Usiamo SQLite per i dati", Keywords: "database archivio storage", Room: "database"})
	save(t, "a", "one", memory.Entry{Text: "Il modello predefinito è Gemma", Room: "modelli"})
	save(t, "b", "two", memory.Entry{Text: "Il database di un altro progetto", Room: "database"})
	save(t, "b", "two", memory.Entry{Kind: "preference", Text: "Risposte brevi, perché legge dal telefono", Room: "stile", Everywhere: true})
	here := memory.Scope{Project: "a"}
	for query, want := range map[string]string{
		"quale database usiamo?": "Usiamo SQLite per i dati",
		"DATABASES":              "Usiamo SQLite per i dati",
		"i modelli":              "Il modello predefinito è Gemma",
		"perche telefoni":        "Risposte brevi, perché legge dal telefono",
		"inesistente":            "",
		"\"NEAR( OR *":           "",
	} {
		if got := texts(recall(t, here, memory.Query{Text: query})); got != want {
			t.Errorf("recall %q = %q, want %q", query, got, want)
		}
	}
	found := recall(t, here, memory.Query{Text: "sqlite archivio"}).Memories[0]
	if found.Why != "matches sqlite, archivio" || found.Project != "a" || found.Kind != "decision" || strings.Join(found.Chats, " ") != "one" {
		t.Fatalf("result = %+v", found)
	}
	if got := recall(t, memory.Scope{Project: "a", AllProjects: true}, memory.Query{Text: "database"}); len(got.Memories) != 2 {
		t.Fatalf("all projects = %q", texts(got))
	}
	if got := texts(recall(t, here, memory.Query{Kind: "preference"})); got != "Risposte brevi, perché legge dal telefono" {
		t.Fatalf("preferences = %q", got)
	}
	listed := recall(t, here, memory.Query{Room: "DATABASE"})
	if texts(listed) != "Usiamo SQLite per i dati" || len(listed.Rooms) != 3 {
		t.Fatalf("room = %q, rooms = %+v", texts(listed), listed.Rooms)
	}
	save(t, "a", "one", memory.Entry{Text: "Il database della GPU", Wing: "Hardware", Room: "schede"})
	if got := texts(recall(t, here, memory.Query{Text: "database", Wing: "hardware"})); got != "Il database della GPU" {
		t.Fatalf("one wing = %q", got)
	}
	if _, err := memory.Recall(t.Context(), here, memory.Query{Text: "?!"}); err == nil {
		t.Fatal("a query without words was accepted")
	}
}

func TestMemoryRecallFollowsLinks(t *testing.T) {
	setSolomonHome(t, t.TempDir())
	all := memory.Scope{Project: "a", AllProjects: true}
	first := save(t, "a", "one", memory.Entry{Text: "alpha", Room: "first"})
	second := save(t, "a", "one", memory.Entry{Text: "beta", Room: "second"})
	third := save(t, "b", "two", memory.Entry{Text: "gamma", Room: "third"})
	connect := func(from, to, text string) memory.Link {
		link, err := memory.Connect(t.Context(), all, from, to, text)
		if err != nil {
			t.Fatal(err)
		}
		return link
	}
	hallway := connect(second.RoomID, first.ID, "explains")
	connect(second.ID, third.RoomID, "same idea elsewhere")
	if again := connect(second.RoomID, first.ID, "motivates"); again.ID != hallway.ID {
		t.Fatalf("the same ends made two links: %+v %+v", hallway, again)
	}
	here := memory.Scope{Project: "a"}
	near := recall(t, here, memory.Query{Text: "alpha"})
	if texts(near) != "alpha | beta" || near.Memories[1].Why != "linked to "+first.ID+" by "+hallway.ID+": motivates" {
		t.Fatalf("one step = %+v", near.Memories)
	}
	if hidden := recall(t, here, memory.Query{Text: "alpha", Depth: 3}); texts(hidden) != "alpha | beta" || len(hidden.Links) != 1 {
		t.Fatalf("a link showed another project: %+v %+v", hidden.Memories, hidden.Links)
	}
	far := recall(t, all, memory.Query{Text: "alpha", Depth: 2})
	if texts(far) != "alpha | beta | gamma" || far.Memories[2].Project != "b" || len(far.Links) != 2 {
		t.Fatalf("two steps = %+v %+v", far.Memories, far.Links)
	}
	if _, err := memory.Connect(t.Context(), here, first.ID, third.ID, "hidden"); err == nil {
		t.Fatal("linked a memory of another project without asking")
	}
	if err := memory.Forget(t.Context(), here, second.ID); err != nil {
		t.Fatal(err)
	}
	if after := recall(t, here, memory.Query{Text: "alpha", Depth: 3}); texts(after) != "alpha" || len(after.Links) != 0 {
		t.Fatalf("links to a forgotten room survived: %+v", after)
	}
}

func TestMemoryTunnelsAndProjectsInOneWing(t *testing.T) {
	setSolomonHome(t, t.TempDir())
	here, all := memory.Scope{Project: "a"}, memory.Scope{Project: "a", AllProjects: true}
	first := save(t, "a", "one", memory.Entry{Text: "alpha", Wing: "kai", Room: "auth"})
	save(t, "a", "one", memory.Entry{Text: "beta", Wing: "driftwood", Room: "AUTH"})
	save(t, "a", "one", memory.Entry{Text: "gamma", Wing: "driftwood", Room: "other"})
	other := save(t, "b", "two", memory.Entry{Text: "delta", Wing: "Kai", Room: "auth"})
	if other.RoomID != first.RoomID {
		t.Fatalf("two projects split one room: %+v %+v", first, other)
	}
	found := recall(t, here, memory.Query{Text: "alpha"})
	if texts(found) != "alpha | beta" || found.Memories[1].Why != "tunnel from "+first.ID+": room AUTH is also in wing driftwood" {
		t.Fatalf("tunnel = %+v", found.Memories)
	}
	if listed := recall(t, here, memory.Query{Wing: "kai"}); texts(listed) != "alpha" || len(listed.Rooms) != 3 {
		t.Fatalf("wing = %+v", listed)
	}
	if err := memory.Forget(t.Context(), here, first.RoomID); err == nil {
		t.Fatal("deleting a room took the memories of another project")
	}
	if err := memory.Forget(t.Context(), here, other.ID); err == nil {
		t.Fatal("deleted a memory of another project")
	}
	if err := memory.ForgetProject(t.Context(), "b"); err != nil {
		t.Fatal(err)
	}
	if got := texts(recall(t, all, memory.Query{Wing: "kai"})); got != "alpha" {
		t.Fatalf("after removing the other project = %q", got)
	}
	moved, err := memory.Update(t.Context(), here, memory.Origin{Project: "a", Chat: "one"}, first.ID, memory.Entry{Wing: "people", Everywhere: true})
	if err != nil || moved.Wing != "people" || moved.Room != "auth" || moved.Project != "" {
		t.Fatalf("move = %+v, %v", moved, err)
	}
}

func TestMemoryUpdateKeepsVersionsAndRulesWait(t *testing.T) {
	setSolomonHome(t, t.TempDir())
	here, origin := memory.Scope{Project: "a"}, memory.Origin{Project: "a", Chat: "two"}
	saved := save(t, "a", "one", memory.Entry{Text: "Uses port 8080", Keywords: "porta", Room: "server"})
	if again := save(t, "a", "two", memory.Entry{Text: "uses  PORT 8080", Room: "other"}); again.ID != saved.ID || strings.Join(again.Chats, " ") != "one two" {
		t.Fatalf("the same memory was duplicated: %+v", again)
	}
	changed, err := memory.Update(t.Context(), here, origin, saved.ID, memory.Entry{Text: "Uses port 9090", Room: "network"})
	if err != nil || changed.Previous != "Uses port 8080" || changed.Room != "network" || changed.Keywords != "porta" || changed.Kind != "fact" {
		t.Fatalf("update = %+v, %v", changed, err)
	}
	if got := texts(recall(t, here, memory.Query{Text: "8080"})); got != "" {
		t.Fatalf("the old text is still searchable: %q", got)
	}
	if listed := recall(t, here, memory.Query{}); len(listed.Rooms) != 1 || listed.Rooms[0].Name != "network" {
		t.Fatalf("the empty room survived: %+v", listed.Rooms)
	}
	rule := save(t, "a", "one", memory.Entry{Kind: "rule", Text: "Never add sleeps", Room: "tests"})
	if !rule.Pending || saved.Pending {
		t.Fatalf("pending: rule %v, fact %v", rule.Pending, saved.Pending)
	}
	if turned, err := memory.Update(t.Context(), here, origin, saved.ID, memory.Entry{Kind: "rule"}); err != nil || !turned.Pending {
		t.Fatalf("a fact became a rule without waiting: %+v, %v", turned, err)
	}
	for _, id := range []string{"", "d0", "x1", "d999", rule.RoomID, "d1 OR 1=1"} {
		if _, err := memory.Update(t.Context(), here, origin, id, memory.Entry{Text: "no"}); err == nil {
			t.Errorf("update accepted %q", id)
		}
	}
	if _, err := memory.Update(t.Context(), memory.Scope{Project: "b"}, origin, rule.ID, memory.Entry{Text: "no"}); err == nil {
		t.Error("changed a memory of another project without asking")
	}
	for _, entry := range []memory.Entry{{Kind: "fact", Wing: "w", Room: "r"}, {Kind: "fact", Text: "t", Wing: "w"}, {Kind: "fact", Text: "t", Room: "r"}, {Kind: "guess", Text: "t", Wing: "w", Room: "r"}, {Kind: "fact", Text: strings.Repeat("è", 501), Wing: "w", Room: "r"}} {
		if _, err := memory.Remember(t.Context(), origin, entry); err == nil {
			t.Errorf("saved %+v", entry)
		}
	}
}

func TestDeletedChatTakesItsOwnMemories(t *testing.T) {
	home := t.TempDir()
	setSolomonHome(t, home)
	if err := memory.ForgetChats(t.Context(), "a", []string{"one"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(home, "memory.db")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("deleting a chat created the memory database: %v", err)
	}
	if err := chatstore.WriteSession("a", &chatstore.Session{ID: "one", Title: "One"}); err != nil {
		t.Fatal(err)
	}
	save(t, "a", "one", memory.Entry{Text: "only here", Room: "r"})
	save(t, "a", "one", memory.Entry{Text: "personal but only here", Room: "r", Everywhere: true})
	save(t, "a", "one", memory.Entry{Text: "confirmed", Room: "r"})
	save(t, "a", "two", memory.Entry{Text: "confirmed", Room: "r"})
	save(t, "b", "one", memory.Entry{Text: "same chat ID elsewhere", Room: "r"})
	ids, err := chatstore.DeleteChat("a", "one")
	if err != nil {
		t.Fatal(err)
	}
	if err := tooloutput.RemoveDeletedChat("a", ids); err != nil {
		t.Fatal(err)
	}
	all := memory.Scope{AllProjects: true}
	left := recall(t, all, memory.Query{})
	if texts(left) != "same chat ID elsewhere | confirmed" || strings.Join(left.Memories[1].Chats, " ") != "two" {
		t.Fatalf("left = %+v", left.Memories)
	}
	if err := memory.ForgetProject(t.Context(), "a"); err != nil {
		t.Fatal(err)
	}
	if got := texts(recall(t, all, memory.Query{})); got != "same chat ID elsewhere" {
		t.Fatalf("after removing the project = %q", got)
	}
}

func callMemory(ctx context.Context, env *tools.Env, mode, name string, args map[string]any) (map[string]any, error) {
	args["intent"] = "Check the memory"
	raw, err := json.Marshal(args)
	if err != nil {
		return nil, err
	}
	out, err := tools.Exec(ctx, env, mode, tooling.Invocation{Name: name, Args: raw, ToolCallID: "call"})
	if err != nil {
		return nil, err
	}
	if raw, err = json.Marshal(out); err != nil {
		return nil, err
	}
	var result map[string]any
	return result, json.Unmarshal(raw, &result)
}

func TestMemoryToolsModesAndApproval(t *testing.T) {
	home := t.TempDir()
	setSolomonHome(t, home)
	root, hex, err := project.Resolve(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	entry := func(text string) map[string]any {
		return map[string]any{"kind": "fact", "text": text, "wing": "w", "room": "r"}
	}
	env := &tools.Env{ProjHex: hex, ChatID: "sub", RunsChatID: func() string { return "root" }}
	if _, err := callMemory(t.Context(), env, "agent", "recall", map[string]any{}); err == nil || !strings.Contains(err.Error(), "sdk.Recall") {
		t.Fatalf("native call in agent mode: %v", err)
	}
	saved, err := callMemory(t.Context(), env, "chat", "remember", entry("one"))
	if err != nil || saved["project"] != root || saved["chats"].([]any)[0] != "root" {
		t.Fatalf("remember = %v, %v", saved, err)
	}
	for _, tc := range []struct {
		level    string
		tool     string
		args     map[string]any
		asked    int
		allChats bool
		denied   bool
	}{
		{"read-only", "recall", map[string]any{}, 0, false, false},
		{"read-only", "recall", map[string]any{"allProjects": true}, 1, true, false},
		{"read-only", "remember", entry("two"), 0, false, true},
		{"read-only", "forget", map[string]any{"id": "d1", "allProjects": true}, 0, false, true},
		{"ask", "remember", entry("three"), 1, false, false},
		{"ask-execution", "remember", entry("four"), 0, false, false},
		{"ask-execution", "update", map[string]any{"id": "d1", "text": "changed", "allProjects": true}, 1, true, false},
		{"full", "forget", map[string]any{"id": "d1", "allProjects": true}, 0, false, false},
	} {
		asked := 0
		ctx := usage.WithPolicy(t.Context(), usage.Policy{Level: tc.level, Approve: func(_ context.Context, request usage.Request) error {
			asked++
			if request.AllChats != tc.allChats || request.Host {
				t.Errorf("%s %s request = %+v", tc.level, tc.tool, request)
			}
			return nil
		}})
		_, err := callMemory(ctx, env, "chat", tc.tool, tc.args)
		if tc.level == "full" && err != nil && strings.Contains(err.Error(), "maximum") {
			continue
		}
		if (err != nil) != tc.denied || asked != tc.asked {
			t.Errorf("%s %s %v: asked %d, error %v", tc.level, tc.tool, tc.args, asked, err)
		}
	}
}

func TestMemorySDK(t *testing.T) {
	setSolomonHome(t, t.TempDir())
	wasm, err := compile.BuildWASM(compile.Options{Source: `package main
import("fmt";"sdk")
func check(err error){if err!=nil{panic(err)}}
func main(){
 one,err:=sdk.Remember(sdk.MemoryEntry{Kind:"decision",Text:"Use SQLite",Wing:"solomon",Room:"database"},"Save it");check(err)
 two,err:=sdk.Remember(sdk.MemoryEntry{Kind:"rule",Text:"Never sleep",Wing:"habits",Room:"tests",Everywhere:true},"Save it");check(err)
 link,err:=sdk.Link(one.ID,two.ID,"both matter",false,"Link them");check(err)
 _,err=sdk.Update(sdk.MemoryChange{ID:one.ID,Text:"Use SQLite 3"},"Correct it");check(err)
 found,err:=sdk.Recall(sdk.RecallOptions{Query:"sqlite"},"Find it");check(err)
 fmt.Println(found)
 check(sdk.Forget(link.ID,false,"Unlink"))
 found,err=sdk.Recall(sdk.RecallOptions{Query:"sqlite"},"Find it");check(err)
 fmt.Println("after",len(found.Memories))
 now,err:=sdk.ReadChatsNow(3,"Read now");check(err)
 fmt.Println(now)
 progress,err:=sdk.MemoryProgress("Follow it");check(err)
 fmt.Println("enabled",progress.Enabled)
}`})
	if err != nil {
		t.Fatal(err)
	}
	parent.CloseGlobal()
	t.Cleanup(parent.CloseGlobal)
	done, err := parent.RunGlobal(t.Context(), wasm, "agent", func(ctx context.Context, name string, args json.RawMessage) (json.RawMessage, error) {
		out, err := tools.Exec(ctx, &tools.Env{ProjHex: "a", ChatID: "chat", AllowDeferredTools: true}, "agent", tooling.Invocation{Name: name, Args: args})
		if err != nil {
			return nil, err
		}
		return json.Marshal(out)
	})
	if err != nil || done.Error != "" {
		t.Fatalf("SDK result = %+v, %v", done, err)
	}
	for _, want := range []string{"Use SQLite 3", "before: Use SQLite", "why: matches sqlite", "rule waiting for the user's approval", "wing habits, room tests", "| every project |", "l1 | d1 -> d2 | both matter", "(2 memories)", "after 1", "to read immediately: 3", "waiting: not started yet", "enabled false"} {
		if !strings.Contains(done.Output, want) {
			t.Errorf("printed result misses %q:\n%s", want, done.Output)
		}
	}
}
