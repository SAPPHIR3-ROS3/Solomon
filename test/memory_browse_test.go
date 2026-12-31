package test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/commands"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/memory"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/memory/console"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/server"
)

func openPage(t *testing.T, id string) *memory.Page {
	t.Helper()
	page, err := memory.Open(t.Context(), id)
	if err != nil {
		t.Fatal(err)
	}
	return page
}

func TestMemoryBrowseAndOpen(t *testing.T) {
	setSolomonHome(t, t.TempDir())
	if empty, err := memory.Browse(t.Context()); err != nil || len(empty.Rooms)+len(empty.Waiting)+len(empty.Latest) != 0 {
		t.Fatalf("empty memory = %+v, %v", empty, err)
	}
	first := save(t, "a", "one", memory.Entry{Text: "alpha", Wing: "zeta", Room: "auth"})
	second := save(t, "b", "two", memory.Entry{Text: "beta", Wing: "Alba", Room: "Auth"})
	rule := save(t, "a", "one", memory.Entry{Kind: "rule", Text: "gamma", Wing: "zeta", Room: "style"})
	link, err := memory.Connect(t.Context(), memory.Scope{AllProjects: true}, first.ID, second.RoomID, "explains")
	if err != nil {
		t.Fatal(err)
	}
	overview, err := memory.Browse(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, room := range overview.Rooms {
		names = append(names, room.Wing+"/"+room.Name)
	}
	if strings.Join(names, " ") != "Alba/Auth zeta/auth zeta/style" || len(overview.Waiting) != 1 || overview.Waiting[0].ID != rule.ID || len(overview.Latest) != 3 {
		t.Fatalf("overview = %+v", overview)
	}
	page := openPage(t, first.ID)
	if page.Memory.Text != "alpha" || len(page.Neighbors) != 1 || page.Neighbors[0] != (memory.Neighbor{ID: second.RoomID, Link: link.ID, Outgoing: true, Why: "explains", Text: "Alba / Auth"}) {
		t.Fatalf("memory page = %+v", page)
	}
	if len(page.Sources) != 1 || page.Sources[0] != (memory.ChatKey{Project: "a", Chat: "one"}) {
		t.Fatalf("sources = %+v", page.Sources)
	}
	room := openPage(t, second.RoomID)
	if room.Room.Memories != 1 || len(room.Neighbors) != 2 || room.Neighbors[0].Text != "alpha" || room.Neighbors[0].Outgoing || room.Neighbors[1].ID != first.RoomID {
		t.Fatalf("room page = %+v", room)
	}
	for _, id := range []string{"d99", "r99", link.ID, "x"} {
		if _, err := memory.Open(t.Context(), id); err == nil {
			t.Errorf("opened %s", id)
		}
	}
}

func TestMemoryEditRestoreAndApprove(t *testing.T) {
	setSolomonHome(t, t.TempDir())
	saved := save(t, "a", "one", memory.Entry{Text: "old text", Quote: "said so", Keywords: "words", Room: "first"})
	edited, err := memory.Edit(t.Context(), saved.ID, memory.Entry{Kind: "fact", Text: "new text", Wing: "w", Room: "second", Everywhere: true})
	if err != nil || edited.Text != "new text" || edited.Quote != "said so" || edited.Keywords != "" || edited.Room != "second" || edited.Project != "" {
		t.Fatalf("edited = %+v, %v", edited, err)
	}
	restored, err := memory.Restore(t.Context(), saved.ID, -1)
	if err != nil || restored.Text != "old text" || restored.Keywords != "words" || restored.Room != "first" || restored.Project != "a" {
		t.Fatalf("restored = %+v, %v", restored, err)
	}
	if versions := openPage(t, saved.ID).Versions; len(versions) != 2 || versions[0].Text != "new text" || versions[1].Text != "old text" {
		t.Fatalf("versions = %+v", versions)
	}
	if _, err := memory.Restore(t.Context(), saved.ID, 7); err == nil {
		t.Fatal("restored a version that does not exist")
	}
	if _, err := memory.Edit(t.Context(), saved.ID, memory.Entry{Kind: "fact", Wing: "w", Room: "first"}); err == nil {
		t.Fatal("saved an empty memory")
	}

	rule := save(t, "a", "one", memory.Entry{Kind: "rule", Text: "always test", Room: "style"})
	if edited, err := memory.Edit(t.Context(), rule.ID, memory.Entry{Kind: "rule", Text: "always run tests", Wing: "w", Room: "style"}); err != nil || !edited.Pending {
		t.Fatalf("editing approved a waiting rule: %+v, %v", edited, err)
	}
	if _, err := memory.Approve(t.Context(), rule.ID, "always test"); err == nil {
		t.Fatal("approved a text that is no longer the rule")
	}
	if approved, err := memory.Approve(t.Context(), rule.ID, "always run tests"); err != nil || approved.Pending {
		t.Fatalf("approved = %+v, %v", approved, err)
	}
	if edited, err := memory.Edit(t.Context(), rule.ID, memory.Entry{Kind: "rule", Text: "always run all tests", Wing: "w", Room: "style"}); err != nil || edited.Pending {
		t.Fatalf("the user's own change waits for approval: %+v, %v", edited, err)
	}
	if first, err := memory.Restore(t.Context(), rule.ID, 0); err != nil || !first.Pending {
		t.Fatalf("restoring approved a version never approved: %+v, %v", first, err)
	}
	if _, err := memory.Approve(t.Context(), saved.ID, ""); err == nil {
		t.Fatal("approved a fact")
	}
}

func memoryCommand(t *testing.T, mayChange bool, args ...string) (string, error) {
	t.Helper()
	var out strings.Builder
	err := console.Run(t.Context(), args, &out, mayChange)
	return out.String(), err
}

func TestMemoryTerminalCommands(t *testing.T) {
	home := t.TempDir()
	setSolomonHome(t, home)
	if err := os.WriteFile(filepath.Join(home, "config.toml"), []byte("user_name = \"Sam\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	saved := save(t, "a", "one", memory.Entry{Text: "SQLite holds the data", Wing: "solomon", Room: "database"})
	other := save(t, "a", "one", memory.Entry{Text: "The page is blue", Wing: "solomon", Room: "interface"})
	rule := save(t, "a", "one", memory.Entry{Kind: "rule", Text: "Answer briefly", Wing: "solomon", Room: "style"})
	for _, step := range []struct {
		args string
		want string
	}{
		{"", "3 memories in 3 rooms"},
		{"", rule.ID + "     Answer briefly"},
		{"help", "memory search <words>"},
		{"search sqlite", saved.ID + "     SQLite holds the data"},
		{"search nothing", "no memories found"},
		{"latest 1", "Answer briefly"},
		{"open " + saved.RoomID, "solomon / database"},
		{"edit " + saved.ID + " text SQLite keeps the data", "SQLite keeps the data"},
		{"open " + saved.ID, "0      SQLite holds the data"},
		{"undo " + saved.ID, "SQLite holds the data"},
		{"everywhere " + saved.ID, "project: every project"},
		{"link " + saved.ID + " " + other.ID + " shown there", saved.ID + " -> " + other.ID + ": shown there"},
		{"open " + other.ID, "<- shown there: " + saved.ID + " SQLite holds the data"},
		{"approve " + rule.ID, "rule · solomon / style"},
		{"forget " + saved.RoomID + " --yes", saved.RoomID + " deleted"},
		{"read 3", "to read now: 3"},
		{"pause", "memory.capture = false"},
		{"pace 5", "memory.chats_per_hour = 5"},
	} {
		if got, err := memoryCommand(t, true, strings.Fields(step.args)...); err != nil || !strings.Contains(got, step.want) {
			t.Errorf("memory %s = %q, %v; want %q", step.args, got, err, step.want)
		}
	}
	cfg, err := config.LoadOptional()
	if err != nil || cfg.MemoryCapture().Enabled || cfg.MemoryCapture().ChatsPerHour != 5 {
		t.Fatalf("settings = %+v, %v", cfg.MemoryCapture(), err)
	}
	for _, args := range []string{"unknown", "open", "forget " + other.RoomID, "edit " + other.ID + " id d5", "edit " + other.RoomID + " text x", "pace 100", "read -1", "undo " + other.ID} {
		if got, err := memoryCommand(t, true, strings.Fields(args)...); err == nil {
			t.Errorf("memory %s = %q, want an error", args, got)
		}
	}
	for _, args := range []string{"approve " + rule.ID, "forget " + other.ID, "edit " + other.ID + " kind rule", "resume"} {
		if _, err := memoryCommand(t, false, strings.Fields(args)...); err == nil || !strings.Contains(err.Error(), "interactive terminal") {
			t.Errorf("memory %s without a terminal = %v", args, err)
		}
	}
	if _, err := memoryCommand(t, false, "open", other.ID); err != nil {
		t.Fatalf("reading without a terminal = %v", err)
	}
	var out strings.Builder
	deps := testDeps(nil)
	deps.Out = &out
	if err := commands.Memory(deps, []string{"memory", "open", other.ID}); err != nil || !strings.Contains(out.String(), "The page is blue") {
		t.Fatalf("/memory = %q, %v", out.String(), err)
	}
}

func TestMemoriesAPI(t *testing.T) {
	setSolomonHome(t, t.TempDir())
	saved := save(t, "a", "one", memory.Entry{Text: "alpha", Room: "first"})
	rule := save(t, "a", "one", memory.Entry{Kind: "rule", Text: "beta", Room: "first"})
	mux := http.NewServeMux()
	server.RegisterMemories(mux)
	origin := "http://127.0.0.1:1234"
	call := func(method, path, body string) (int, map[string]any) {
		t.Helper()
		request := httptest.NewRequest(method, "http://127.0.0.1:1234/__solomon/memories"+path, strings.NewReader(body))
		if origin != "" {
			request.Header.Set("Origin", origin)
		}
		response := httptest.NewRecorder()
		mux.ServeHTTP(response, request)
		var result map[string]any
		if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
			t.Fatalf("%s %s = %s", method, path, response.Body)
		}
		return response.Code, result
	}
	if status, got := call("GET", "", ""); status != 200 || len(got["rooms"].([]any)) != 1 || len(got["waiting"].([]any)) != 1 {
		t.Fatalf("overview = %d %v", status, got)
	}
	if status, got := call("GET", "?query=alpha", ""); status != 200 || len(got["memories"].([]any)) != 1 {
		t.Fatalf("search = %d %v", status, got)
	}
	if status, got := call("PATCH", "/"+saved.ID, `{"kind":"decision","text":"gamma","wing":"w","room":"first"}`); status != 200 || got["text"] != "gamma" {
		t.Fatalf("edit = %d %v", status, got)
	}
	status, got := call("GET", "/"+saved.ID, "")
	if status != 200 || got["memory"].(map[string]any)["kind"] != "decision" || got["sources"].([]any)[0].(map[string]any)["chat"] != "one" {
		t.Fatalf("page = %d %v", status, got)
	}
	if status, got := call("POST", "/"+saved.ID+"/restore", `{"position":0}`); status != 200 || got["text"] != "alpha" {
		t.Fatalf("restore = %d %v", status, got)
	}
	for _, body := range []string{"{}", `{"text":"other"}`} {
		if status, _ := call("POST", "/"+rule.ID+"/approve", body); status != 400 {
			t.Fatalf("approve %s = %d", body, status)
		}
	}
	origin = ""
	if status, _ := call("POST", "/"+rule.ID+"/approve", `{"text":"beta"}`); status != 403 {
		t.Fatalf("approval from outside the interface = %d", status)
	}
	origin = "http://127.0.0.1:1234"
	if status, got := call("POST", "/"+rule.ID+"/approve", `{"text":"beta"}`); status != 200 || got["pending"] != nil {
		t.Fatalf("approve = %d %v", status, got)
	}
	if status, got := call("POST", "/progress", `{"read_now":4}`); status != 200 || got["urgent"] != 4.0 {
		t.Fatalf("read now = %d %v", status, got)
	}
	if status, _ := call("DELETE", "/"+saved.ID, ""); status != 200 {
		t.Fatalf("delete = %d", status)
	}
	if status, _ := call("GET", "/"+saved.ID, ""); status != 400 {
		t.Fatalf("deleted memory = %d", status)
	}
}
