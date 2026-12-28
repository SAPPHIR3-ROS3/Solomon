package test

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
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
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/widgets"
)

const widgetTestProject = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"

func writeWidgetTestImage(t *testing.T, dir, name string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, testPNG(t), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestWidgetIDIsHashOfWidgetWithZeroBytesOnCollision(t *testing.T) {
	setSolomonHome(t, t.TempDir())
	source := writeWidgetTestImage(t, t.TempDir(), "fox.png")
	now := time.Date(2026, 12, 17, 15, 42, 0, 0, time.UTC)

	first, err := widgets.Create(widgetTestProject, "chat-1", widgets.Details{Title: "Foxes", Intent: "Show a sample"}, []string{source}, now)
	if err != nil {
		t.Fatal(err)
	}
	content, err := json.Marshal(widgets.Widget{Type: first.Type, Title: first.Title, Intent: first.Intent, CreatedAt: first.CreatedAt, Items: first.Items})
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(content)
	if first.ID != hex.EncodeToString(sum[:])[:widgets.IDLength] || first.Type != widgets.TypeGallery {
		t.Fatalf("unexpected widget %+v", first)
	}
	second, err := widgets.Create(widgetTestProject, "chat-1", widgets.Details{Title: "Foxes", Intent: "Show a sample"}, []string{source}, now)
	if err != nil {
		t.Fatal(err)
	}
	sum = sha256.Sum256(append(content, 0))
	if second.ID != hex.EncodeToString(sum[:])[:widgets.IDLength] {
		t.Fatalf("collision must append a zero byte, got %s", second.ID)
	}
	if widgets.Embed(first.ID) != "```widget\n"+first.ID+"\n```" {
		t.Fatalf("unexpected embed %q", widgets.Embed(first.ID))
	}
	stored, err := widgets.ItemPath(widgetTestProject, "chat-1", first.Items[0])
	if err != nil || !strings.Contains(stored, filepath.Join("chats", "chat-1", "widgets", "files")) {
		t.Fatalf("unexpected stored path %q %v", stored, err)
	}
}

func TestWidgetBecomesInvalidWhenStoredFileChanges(t *testing.T) {
	setSolomonHome(t, t.TempDir())
	source := writeWidgetTestImage(t, t.TempDir(), "fox.png")
	widget, err := widgets.Create(widgetTestProject, "chat-1", widgets.Details{Title: "", Intent: "Show a sample"}, []string{source}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(source, []byte("changed source"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := widgets.Verify(widgetTestProject, "chat-1", widget); err != nil {
		t.Fatalf("editing the original must not affect the stored copy: %v", err)
	}
	stored, _ := widgets.ItemPath(widgetTestProject, "chat-1", widget.Items[0])
	if err := os.WriteFile(stored, []byte("tampered"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := widgets.Verify(widgetTestProject, "chat-1", widget); err == nil || !strings.Contains(err.Error(), "changed") {
		t.Fatalf("expected a changed-file error, got %v", err)
	}
}

func TestWidgetRejectsNonImagesAndFollowsChatLifecycle(t *testing.T) {
	setSolomonHome(t, t.TempDir())
	dir := t.TempDir()
	text := filepath.Join(dir, "notes.txt")
	if err := os.WriteFile(text, []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := widgets.Create(widgetTestProject, "chat-1", widgets.Details{Title: "", Intent: "Show a sample"}, []string{text}, time.Now()); err == nil || !strings.Contains(err.Error(), "not an image, video, audio or 3D") {
		t.Fatalf("expected non-media items to be rejected, got %v", err)
	}
	clip := filepath.Join(dir, "clip.mp4")
	if err := os.WriteFile(clip, []byte("not really a video"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := widgets.Create(widgetTestProject, "chat-1", widgets.Details{Title: "", Intent: "Show a sample"}, []string{writeWidgetTestImage(t, dir, "a.png"), clip}, time.Now()); err == nil || !strings.Contains(err.Error(), "same kind of media") {
		t.Fatalf("expected mixed media to be rejected, got %v", err)
	}
	if _, err := widgets.Create(widgetTestProject, "chat-1", widgets.Details{Title: "", Intent: "Show a sample"}, []string{clip, clip}, time.Now()); err != nil {
		t.Fatalf("expected a video widget, got %v", err)
	}
	song := filepath.Join(dir, "song.mp3")
	if err := os.WriteFile(song, []byte("not really a song"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := widgets.Create(widgetTestProject, "chat-1", widgets.Details{Title: "", Intent: "Show a sample"}, []string{song}, time.Now()); err == nil || !strings.Contains(err.Error(), "audio widgets are not supported yet") {
		t.Fatalf("expected audio widgets to be unsupported, got %v", err)
	}
	widget, err := widgets.Create(widgetTestProject, "newchat-1", widgets.Details{Title: "", Intent: "Show a sample"}, []string{writeWidgetTestImage(t, dir, "fox.png")}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if widgets.RootChat(widgetTestProject, "newchat-1") != "newchat-1" {
		t.Fatal("a main chat must be its own root")
	}
	if err := widgets.RenameChat(widgetTestProject, "newchat-1", "final"); err != nil {
		t.Fatal(err)
	}
	if _, err := widgets.Get(widgetTestProject, "final", widget.ID); err != nil {
		t.Fatalf("widget must follow the renamed chat: %v", err)
	}
	if err := widgets.RemoveChat(widgetTestProject, "final"); err != nil {
		t.Fatal(err)
	}
	if _, err := widgets.Get(widgetTestProject, "final", widget.ID); err != widgets.ErrNotFound {
		t.Fatalf("expected the widget to be removed, got %v", err)
	}
}

func TestCreateWidgetToolReturnsEmbed(t *testing.T) {
	setSolomonHome(t, t.TempDir())
	env := &tools.Env{Cfg: config.EmptyRoot(), ProjRoot: t.TempDir(), ProjHex: widgetTestProject, ChatID: "chat-1", AllowDeferredTools: true, ParentToolName: "orchestrate"}
	writeWidgetTestImage(t, env.ProjRoot, "fox.png")

	result, err := runImageTool(t, env, "createWidget", map[string]any{"items": []string{"fox.png"}, "title": "Fox", "intent": "show fox"})
	if err != nil {
		t.Fatal(err)
	}
	id, _ := result["id"].(string)
	if !widgets.ValidID(id) || result["embed"] != widgets.Embed(id) || result["type"] != widgets.TypeGallery {
		t.Fatalf("unexpected result %v", result)
	}
	listed, err := runImageTool(t, env, "listWidgets", map[string]any{"intent": "list"})
	if err != nil {
		t.Fatal(err)
	}
	if listed["count"] != 1 {
		t.Fatalf("unexpected list %v", listed)
	}
	if _, err := runImageTool(t, env, "createWidget", map[string]any{"items": []string{"../outside.png"}, "intent": "escape"}); err == nil {
		t.Fatal("expected paths outside the project to be refused")
	}
}

func TestServerServesVerifiedWidgets(t *testing.T) {
	server, stop := startServerForTest(t, serverruntime.Options{})
	defer stop()
	projectResponse := postJSONForServerTest(t, server.URL+"/__solomon/projects", map[string]string{"path": t.TempDir()})
	var created struct {
		Project struct {
			ID string `json:"id"`
		} `json:"project"`
	}
	decodeServerTestJSON(t, projectResponse, &created)
	chatResponse := postJSONForServerTest(t, server.URL+"/__solomon/projects/"+created.Project.ID+"/chats", map[string]string{})
	var chat struct {
		ID string `json:"id"`
	}
	decodeServerTestJSON(t, chatResponse, &chat)
	widget, err := widgets.Create(created.Project.ID, chat.ID, widgets.Details{Title: "Fox", Intent: "Show a sample"}, []string{writeWidgetTestImage(t, t.TempDir(), "fox.png")}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	base := server.URL + "/__solomon/projects/" + created.Project.ID + "/chats/" + chat.ID + "/widgets/"

	var payload struct {
		Valid bool `json:"valid"`
		Items []struct {
			URL string `json:"url"`
		} `json:"items"`
	}
	response, err := http.Get(base + widget.ID)
	if err != nil {
		t.Fatal(err)
	}
	decodeServerTestJSON(t, response, &payload)
	if !payload.Valid || len(payload.Items) != 1 {
		t.Fatalf("unexpected payload %+v", payload)
	}
	image, err := http.Get(server.URL + payload.Items[0].URL)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(image.Body)
	image.Body.Close()
	if image.StatusCode != http.StatusOK || image.Header.Get("Content-Type") != "image/png" || string(body) != string(testPNG(t)) {
		t.Fatalf("unexpected item response %d %q", image.StatusCode, image.Header.Get("Content-Type"))
	}

	stored, _ := widgets.ItemPath(created.Project.ID, chat.ID, widget.Items[0])
	if err := os.WriteFile(stored, []byte("tampered"), 0o644); err != nil {
		t.Fatal(err)
	}
	response, err = http.Get(base + widget.ID)
	if err != nil {
		t.Fatal(err)
	}
	decodeServerTestJSON(t, response, &payload)
	if payload.Valid {
		t.Fatal("expected a tampered widget to be invalid")
	}
	if image, err = http.Get(server.URL + payload.Items[0].URL); err != nil || image.StatusCode != http.StatusConflict {
		t.Fatalf("expected a conflict for a tampered item, got %v %v", image.StatusCode, err)
	}
	image.Body.Close()
	if missing, err := http.Get(base + "00000000"); err != nil || missing.StatusCode != http.StatusNotFound {
		t.Fatalf("expected an unknown widget to be missing, got %v", err)
	}
}

func TestWidgetRejectsNonMediaBeforeMixedKinds(t *testing.T) {
	setSolomonHome(t, t.TempDir())
	dir := t.TempDir()
	text := filepath.Join(dir, "notes.txt")
	if err := os.WriteFile(text, []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := widgets.Create(widgetTestProject, "chat-1", widgets.Details{Title: "", Intent: "Show a sample"}, []string{writeWidgetTestImage(t, dir, "fox.png"), text}, time.Now())
	if err == nil || !strings.Contains(err.Error(), "notes.txt is text/plain") {
		t.Fatalf("expected the non-media file to be named, got %v", err)
	}
}
