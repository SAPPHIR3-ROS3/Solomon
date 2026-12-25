package test

import (
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/chatstore"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/paths"
	serverruntime "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/server"
)

func TestServerRuntime_completedChats(t *testing.T) {
	server, stop := startServerForTest(t, serverruntime.Options{})
	defer stop()
	config, err := paths.ConfigPath()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(config, []byte("user_name='Fixture'\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	projects := server.URL + "/__solomon/projects"
	var created struct{ Project struct{ ID string } }
	decodeServerTestJSON(t, postJSONForServerTest(t, projects, map[string]string{"path": t.TempDir()}), &created)
	project := created.Project.ID
	day := 24 * time.Hour
	now := time.Now().UTC()
	ids := map[string]string{}
	write := func(title string, at time.Time) {
		t.Helper()
		if ids[title] == "" {
			ids[title] = chatstore.ChatIDHex(title, at)
		}
		if err := chatstore.WriteSession(project, &chatstore.Session{ID: ids[title], Title: title, CreatedAt: now.Add(-30 * day), LastUserMessageAt: at, LastMessageAt: at}); err != nil {
			t.Fatal(err)
		}
	}
	check := func(query, active, completed string, count int) {
		t.Helper()
		response, err := http.Get(projects + query)
		if err != nil {
			t.Fatal(err)
		}
		var sidebar struct {
			Projects []struct {
				ChatCount      int
				CompletedCount int
				Chats          []struct {
					Title     string
					Completed bool
				}
			}
		}
		decodeServerTestJSON(t, response, &sidebar)
		var gotActive, gotCompleted []string
		for _, chat := range sidebar.Projects[0].Chats {
			if chat.Completed {
				gotCompleted = append(gotCompleted, chat.Title)
			} else {
				gotActive = append(gotActive, chat.Title)
			}
		}
		got := sidebar.Projects[0]
		if strings.Join(gotActive, " ") != active || strings.Join(gotCompleted, " ") != completed || got.CompletedCount != count || got.ChatCount != 4 {
			t.Fatalf("active %v, completed %v, %d completed of %d; want %q, %q, %d", gotActive, gotCompleted, got.CompletedCount, got.ChatCount, active, completed, count)
		}
	}
	mark := func(title string, completed bool, status int) {
		t.Helper()
		response := postJSONForServerTest(t, projects+"/"+project+"/chat-completion", map[string]any{"chatID": ids[title], "completed": completed})
		defer response.Body.Close()
		if response.StatusCode != status {
			t.Fatalf("complete %s = %d, want %d", title, response.StatusCode, status)
		}
	}
	pin := func(action, title string) {
		t.Helper()
		response := postJSONForServerTest(t, projects+"/"+project+"/chat-pins", map[string]string{"action": action, "chatID": ids[title]})
		defer response.Body.Close()
		if response.StatusCode != http.StatusOK {
			t.Fatalf("%s %s = %d", action, title, response.StatusCode)
		}
	}
	setAdvanced := func(key, value string, status int) {
		t.Helper()
		request, err := http.NewRequest(http.MethodPatch, server.URL+"/__solomon/gui-settings", strings.NewReader(`{"advanced":{"`+key+`":`+value+`}}`))
		if err != nil {
			t.Fatal(err)
		}
		request.Header.Set("Content-Type", "application/json")
		response, err := http.DefaultClient.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		defer response.Body.Close()
		if response.StatusCode != status {
			t.Fatalf("set %s = %d, want %d", key, response.StatusCode, status)
		}
	}
	version := func(want string) {
		t.Helper()
		response, err := http.Get(projects)
		if err != nil {
			t.Fatal(err)
		}
		var sidebar struct{ SidebarVersion string }
		decodeServerTestJSON(t, response, &sidebar)
		if sidebar.SidebarVersion != want {
			t.Fatalf("sidebar version = %q, want %q", sidebar.SidebarVersion, want)
		}
	}
	write("today", now.Add(-time.Hour))
	write("six", now.Add(-6*day))
	write("eight", now.Add(-8*day))
	write("twenty", now.Add(-20*day))

	check("", "today six", "eight twenty", 2)
	check("?chat_limit=1", "today six", "eight", 2)

	mark("today", true, http.StatusOK)
	check("", "six", "today eight twenty", 3)
	write("today", time.Now().UTC())
	check("", "today six", "eight twenty", 2)

	mark("eight", false, http.StatusOK)
	check("", "today six eight", "twenty", 1)

	pin("pin", "twenty")
	check("", "twenty today six eight", "", 0)
	mark("twenty", true, http.StatusConflict)
	pin("unpin", "twenty")
	check("", "today six eight", "twenty", 1)

	setAdvanced("complete_chats_after_days", "5", http.StatusOK)
	check("", "today eight", "six twenty", 2)
	setAdvanced("complete_chats_after_days", "0", http.StatusOK)
	check("", "today six eight twenty", "", 0)
	mark("six", true, http.StatusOK)
	check("", "today eight twenty", "six", 1)

	version("v2")
	setAdvanced("sidebar_version", `"v1"`, http.StatusOK)
	version("v1")
	check("?chat_limit=1", "today six eight twenty", "", 0)
	setAdvanced("sidebar_version", `"v3"`, http.StatusBadRequest)
	setAdvanced("sidebar_version", `"v2"`, http.StatusOK)
	version("v2")
	check("", "today eight twenty", "six", 1)
	mark("missing", true, http.StatusBadRequest)
}
