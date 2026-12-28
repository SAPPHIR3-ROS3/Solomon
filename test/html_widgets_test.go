package test

import (
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/tools"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	serverruntime "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/server"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/terminalmedia"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/widgets"
)

const widgetTestPage = "<button onclick=\"solomon.reply('A')\">A</button>"

func TestCreateWidgetToolAcceptsInlineHTMLOrOnePage(t *testing.T) {
	setSolomonHome(t, t.TempDir())
	env := &tools.Env{Cfg: config.EmptyRoot(), ProjRoot: t.TempDir(), ProjHex: widgetTestProject, ChatID: "chat-1", AllowDeferredTools: true, ParentToolName: "orchestrate"}
	inline, err := runImageTool(t, env, "createWidget", map[string]any{"items": nil, "html": widgetTestPage, "title": "Pick", "intent": "ask"})
	if err != nil {
		t.Fatal(err)
	}
	if inline["type"] != widgets.TypeHTML {
		t.Fatalf("unexpected result %v", inline)
	}
	widget, err := widgets.Get(widgetTestProject, "chat-1", inline["id"].(string))
	if err != nil {
		t.Fatal(err)
	}
	if data, err := widgets.ReadItem(widgetTestProject, "chat-1", widget.Items[0]); err != nil || string(data) != widgetTestPage {
		t.Fatalf("unexpected stored page %q %v", data, err)
	}
	for _, name := range []string{"a.html", "b.HTM"} {
		if err := os.WriteFile(filepath.Join(env.ProjRoot, name), []byte(widgetTestPage), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	file, err := runImageTool(t, env, "createWidget", map[string]any{"items": []string{"b.HTM"}, "intent": "mockup"})
	if err != nil || file["type"] != widgets.TypeHTML {
		t.Fatalf("unexpected result %v %v", file, err)
	}
	writeWidgetTestImage(t, env.ProjRoot, "fox.png")
	for want, args := range map[string]map[string]any{
		"not both":           {"items": []string{"a.html"}, "html": widgetTestPage, "intent": "x"},
		"exactly one page":   {"items": []string{"a.html", "b.HTM"}, "intent": "x"},
		"same kind of media": {"items": []string{"a.html", "fox.png"}, "intent": "x"},
		"page is empty":      {"html": "  ", "intent": "x"},
		"larger than 8 MiB":  {"html": strings.Repeat("a", widgets.MaxPageBytes+1), "intent": "x"},
	} {
		if _, err := runImageTool(t, env, "createWidget", args); err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("expected %q, got %v", want, err)
		}
	}
}

func TestTerminalPointsToHTMLWidgetFile(t *testing.T) {
	setSolomonHome(t, t.TempDir())
	widget, err := widgets.CreatePage(widgetTestProject, "chat-1", widgets.Details{Title: "Mockup", Intent: "Show a sample"}, widgetTestPage, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	path, err := widgets.ItemPath(widgetTestProject, "chat-1", widget.Items[0])
	if err != nil || filepath.Ext(path) != ".html" {
		t.Fatalf("unexpected path %q %v", path, err)
	}
	got := streamThroughWidgetWriter(t, terminalmedia.WidgetScope{ProjectHex: widgetTestProject, ChatID: "chat-1"}, widgets.Embed(widget.ID)+"\n")
	if !strings.Contains(got, "Mockup · HTML page") || !strings.Contains(got, "Open in a browser: "+path) || strings.Contains(got, "to browse with") {
		t.Fatalf("unexpected output %q", got)
	}
}

func TestServerSandboxesHTMLWidgetPages(t *testing.T) {
	server, stop := startServerForTest(t, serverruntime.Options{})
	defer stop()
	var created struct {
		Project struct {
			ID string `json:"id"`
		} `json:"project"`
	}
	decodeServerTestJSON(t, postJSONForServerTest(t, server.URL+"/__solomon/projects", map[string]string{"path": t.TempDir()}), &created)
	var chat struct {
		ID string `json:"id"`
	}
	decodeServerTestJSON(t, postJSONForServerTest(t, server.URL+"/__solomon/projects/"+created.Project.ID+"/chats", map[string]string{}), &chat)
	widget, err := widgets.CreatePage(created.Project.ID, chat.ID, widgets.Details{Title: "", Intent: "Show a sample"}, widgetTestPage, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	response, err := http.Get(server.URL + "/__solomon/projects/" + created.Project.ID + "/chats/" + chat.ID + "/widgets/" + widget.ID + "/0")
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	body, _ := io.ReadAll(response.Body)
	if string(body) != widgetTestPage || response.Header.Get("Content-Security-Policy") != "sandbox" || !strings.HasPrefix(response.Header.Get("Content-Type"), "text/html") {
		t.Fatalf("unexpected response %q %v", body, response.Header)
	}
}
