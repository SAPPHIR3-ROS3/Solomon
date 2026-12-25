package test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"solomon-tui-prototypes/daemon"
	"solomon-tui-prototypes/sidebar"
)

var sidebarNow = time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)

func sidebarChat(id string, age time.Duration, completed bool) daemon.Chat {
	return daemon.Chat{ID: id, Title: "Chat " + id, Completed: completed, LastMessageAt: sidebarNow.Add(-age)}
}

func sidebarState(version string) sidebar.State {
	day := 24 * time.Hour
	return sidebar.State{Open: true, Loaded: true, Data: daemon.Sidebar{Version: version, Projects: []daemon.Project{
		{ID: "one", Name: "Solomon", PinnedChats: []string{"p"}, CompletedCount: 3, Chats: []daemon.Chat{
			sidebarChat("p", 2*day, false), sidebarChat("a", time.Minute, false), sidebarChat("b", time.Hour, false), sidebarChat("live", 9*day, true),
			sidebarChat("c1", 10*day, true), sidebarChat("c2", 12*day, true)}},
		{ID: "two", Name: "Website", CompletedCount: 9, Chats: []daemon.Chat{
			sidebarChat("d1", 11*day, true), sidebarChat("d2", 13*day, true), sidebarChat("d3", 14*day, true), sidebarChat("d4", 15*day, true)}},
	}}, Activity: daemon.Activity{Working: map[string]bool{"live": true}, Subagents: map[string][]string{"live": {"openai", "anthropic"}}}}
}

func sidebarKeys(state sidebar.State) string {
	var keys []string
	for _, row := range state.Rows() {
		key := string(row.Kind)
		if row.Chat != "" {
			key = row.Chat
		} else if row.Kind == sidebar.Project {
			key = row.Project
		}
		keys = append(keys, key)
	}
	return strings.Join(keys, " ")
}

func TestSidebarVersions(t *testing.T) {
	inbox := sidebarState(daemon.SidebarInbox)
	if got := sidebarKeys(inbox); got != "one p a b live two completed c1 d1 c2 d2 d3 more" {
		t.Fatalf("inbox rows: %s", got)
	}
	completed, ok := inbox.Find("completed::")
	if !ok || completed.Count != 11 {
		t.Fatalf("completed: %+v", completed)
	}
	if got := sidebarKeys(inbox.Toggle(completed)); got != "one p a b live two completed" {
		t.Fatalf("folded completed: %s", got)
	}
	for key, want := range map[string]bool{"chat:one:p": false, "chat:one:a": true, "chat:one:live": false, "chat:one:c1": true} {
		if row, ok := inbox.Find(key); !ok || row.CanComplete() != want {
			t.Errorf("%s can complete = %v, want %v", key, row.CanComplete(), want)
		}
	}
	list := sidebarState(daemon.SidebarList)
	if got := sidebarKeys(list); got != "one p a b live c1 more two d1 d2 d3 d4" {
		t.Fatalf("list rows: %s", got)
	}
	more, _ := list.Find("more:one:")
	if got := sidebarKeys(list.Toggle(more)); got != "one p a b live c1 c2 two d1 d2 d3 d4" {
		t.Fatalf("expanded list: %s", got)
	}
	project, _ := list.Find("project:one:")
	if got := sidebarKeys(list.Toggle(project)); got != "one two d1 d2 d3 d4" {
		t.Fatalf("folded project: %s", got)
	}
}

func TestSidebarView(t *testing.T) {
	for _, version := range []string{daemon.SidebarList, daemon.SidebarInbox} {
		for _, size := range [][2]int{{36, 23}, {36, 47}, {42, 12}, {79, 30}} {
			state := sidebarState(version)
			state.Data.Projects[0].Chats[1].Title = "A long title 世界 \x1b[31m" + strings.Repeat("wide ", 30)
			state = state.Focus("a").Move(100, size[1])
			view := sidebar.View{State: state, Current: "a", Now: sidebarNow, Width: size[0], Height: size[1], Colors: sidebar.Palette{Ink: "#ffffff", Muted: "#808080", Accent: "#ffc704", Live: "#00ffff", Border: "#174875"}}.Render()
			rows := strings.Split(view, "\n")
			if len(rows) != size[1] {
				t.Errorf("%s %v: %d rows", version, size, len(rows))
			}
			for _, row := range rows {
				if lipgloss.Width(row) != size[0] {
					t.Errorf("%s %v: width %d: %q", version, size, lipgloss.Width(row), ansi.Strip(row))
				}
			}
			if !strings.Contains(ansi.Strip(view), "› ") {
				t.Errorf("%s %v: the selected row is not visible", version, size)
			}
			if strings.Contains(view, "\x1b[31m") {
				t.Errorf("%s %v: a title injected a terminal sequence", version, size)
			}
		}
	}
}

func TestSidebarSubagentIcons(t *testing.T) {
	for _, item := range []struct {
		providers []string
		want      string
	}{{nil, ""}, {[]string{"anthropic", "openai", "", "google"}, "ⒶⓄ○Ⓖ"}, {slices.Repeat([]string{"cursor"}, 6), "Ⓒ 6"}} {
		if got := sidebar.Icons(item.providers); got != item.want {
			t.Errorf("icons %v = %q, want %q", item.providers, got, item.want)
		}
	}
}

func TestDaemonSidebar(t *testing.T) {
	home := t.TempDir()
	started := time.Now().UTC().Truncate(time.Second)
	var address string
	var changes []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			var body json.RawMessage
			json.NewDecoder(r.Body).Decode(&body)
			changes = append(changes, r.Method+" "+r.URL.Path+" "+string(body))
			fmt.Fprint(w, "{}")
			return
		}
		switch r.URL.RequestURI() {
		case "/health":
			json.NewEncoder(w).Encode(map[string]any{"ok": true, "server": daemon.State{PID: 123, URL: address, Home: home, StartedAt: started}})
		case "/__solomon/projects?chat_limit=5":
			fmt.Fprint(w, `{"sidebarVersion":"v1","projects":[{"id":"p","name":"P","pinnedChats":["a"],"completedCount":2,"chatsCollapsed":true,"chats":[{"id":"a","title":"A","completed":true,"lastMessageAt":"2026-12-25T10:00:00Z"}]}]}`)
		case "/__solomon/active-agents":
			fmt.Fprint(w, `{"awaitingInput":[{"projectID":"p","chatID":"w"}],"projects":[{"agents":[{"kind":"chat","id":"a","status":"running","children":[{"kind":"subagent","id":"s","status":"running","provider":"openai","rootChatID":"a","children":[{"kind":"subagent","id":"t","status":"queued","provider":"cursor","rootChatID":"a"},{"kind":"subagent","id":"u","status":"completed","provider":"google","rootChatID":"a"}]}]}]}]}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	address = server.URL
	dir := filepath.Join(home, "run", "server")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	data, _ := json.Marshal(daemon.State{PID: 123, URL: address, Home: home, StartedAt: started})
	if err := os.WriteFile(filepath.Join(dir, "state.json"), data, 0600); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	client, err := daemon.Discover(ctx, home)
	if err != nil {
		t.Fatal(err)
	}
	loaded, err := client.Sidebar(ctx, 5)
	if err != nil || loaded.Version != "v1" || len(loaded.Projects) != 1 {
		t.Fatalf("sidebar: %+v %v", loaded, err)
	}
	project := loaded.Projects[0]
	if !project.ChatsCollapsed || project.CompletedCount != 2 || !project.Chats[0].Completed || project.Chats[0].LastMessageAt.IsZero() || project.PinnedChats[0] != "a" {
		t.Fatalf("project: %+v", project)
	}
	activity, err := client.Activity(ctx)
	if err != nil || !activity.Working["a"] || !activity.Awaiting["w"] || strings.Join(activity.Subagents["a"], " ") != "openai cursor" {
		t.Fatalf("activity: %+v %v", activity, err)
	}
	if client.SetSidebarVersion(ctx, "v3") == nil {
		t.Fatal("accepted an unknown version")
	}
	if err := client.SetSidebarVersion(ctx, "v2"); err != nil {
		t.Fatal(err)
	}
	if err := client.CompleteChat(ctx, "p", "a", true); err != nil {
		t.Fatal(err)
	}
	want := []string{`PATCH /__solomon/gui-settings {"advanced":{"sidebar_version":"v2"}}`, `POST /__solomon/projects/p/chat-completion {"chatID":"a","completed":true}`}
	if !slices.Equal(changes, want) {
		t.Fatalf("requests: %q", changes)
	}
}
