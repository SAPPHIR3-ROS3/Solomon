package test

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/tools"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/widgets"
)

func chatMediaTestPath(t *testing.T, chatID, path string) string {
	t.Helper()
	name, ok := widgets.MediaName(path)
	dir, err := widgets.MediaDir(widgetTestProject, chatID)
	if !ok || err != nil {
		t.Fatalf("invalid media path %q: %v", path, err)
	}
	return filepath.Join(dir, name)
}

func exportTestEnv(t *testing.T) *tools.Env {
	t.Helper()
	setSolomonHome(t, t.TempDir())
	env := &tools.Env{Cfg: config.EmptyRoot(), ProjRoot: t.TempDir(), ProjHex: widgetTestProject, ChatID: "chat-1", AllowDeferredTools: true, ParentToolName: "orchestrate"}
	media := filepath.Dir(chatMediaTestPath(t, "chat-1", "chat://fox.png"))
	if err := os.MkdirAll(media, 0o700); err != nil {
		t.Fatal(err)
	}
	writeWidgetTestImage(t, media, "fox.png")
	return env
}

func exportedTestPaths(t *testing.T, env *tools.Env, args map[string]any) []string {
	t.Helper()
	args["intent"] = "export"
	result, err := runImageTool(t, env, "exportMedia", args)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(result["files"])
	var files []struct {
		Path string `json:"path"`
	}
	if err := json.Unmarshal(raw, &files); err != nil {
		t.Fatal(err)
	}
	paths := make([]string, len(files))
	for i, file := range files {
		paths[i] = file.Path
	}
	return paths
}

func TestExportMediaNeverOverwrites(t *testing.T) {
	env := exportTestEnv(t)
	if got := exportedTestPaths(t, env, map[string]any{"paths": []string{"chat://fox.png", "chat://fox.png"}}); strings.Join(got, " ") != "fox.png fox-2.png" {
		t.Fatalf("unexpected names %v", got)
	}
	if got := exportedTestPaths(t, env, map[string]any{"paths": []string{"chat://fox.png"}, "destination": "art/hero.png"}); got[0] != "art/hero.png" {
		t.Fatalf("unexpected path %v", got)
	}
	data, err := os.ReadFile(filepath.Join(env.ProjRoot, "art", "hero.png"))
	if err != nil || !bytes.Equal(data, testPNG(t)) {
		t.Fatalf("exported copy mismatch: %v", err)
	}
	for destination, want := range map[string]string{"art/hero.png": "already exists", "art/hero.jpg": "wrong extension", "chat://copy.png": "exportMedia"} {
		if _, err := runImageTool(t, env, "exportMedia", map[string]any{"paths": []string{"chat://fox.png"}, "destination": destination, "intent": "export"}); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("destination %s: expected %q, got %v", destination, want, err)
		}
	}
}

func TestExportMediaFollowsFileAccess(t *testing.T) {
	env := exportTestEnv(t)
	outside := filepath.Join(t.TempDir(), "gallery")
	args := map[string]any{"paths": []string{"chat://fox.png"}, "destination": outside, "intent": "export"}
	for _, access := range []string{tools.FileAccessNone, tools.FileAccessWorkspace} {
		env.FileAccess = access
		if _, err := runImageTool(t, env, "exportMedia", args); err == nil {
			t.Fatalf("Files %s must refuse a folder outside the project", access)
		}
	}
	if _, err := os.Stat(outside); !os.IsNotExist(err) {
		t.Fatalf("a refused export must not create folders: %v", err)
	}
	env.FileAccess = tools.FileAccessSystem
	exportedTestPaths(t, env, args)
	if _, err := os.Stat(filepath.Join(outside, "fox.png")); err != nil {
		t.Fatal(err)
	}
}

func TestExportMediaSavesWidgets(t *testing.T) {
	env := exportTestEnv(t)
	now := time.Now()
	page, err := widgets.CreatePage(widgetTestProject, "chat-1", widgets.Details{Title: "Login Mockup", Intent: "Show a sample"}, "<h1>Hi</h1>", now)
	if err != nil {
		t.Fatal(err)
	}
	if got := exportedTestPaths(t, env, map[string]any{"widget": page.ID}); len(got) != 1 || got[0] != "login-mockup.html" {
		t.Fatalf("unexpected page export %v", got)
	}
	data, err := os.ReadFile(filepath.Join(env.ProjRoot, "login-mockup.html"))
	if err != nil || !bytes.HasPrefix(data, []byte("<!doctype html>")) || !bytes.Contains(data, []byte("<h1>Hi</h1>\"></iframe>")) || !bytes.Contains(data, []byte("--color-accent")) {
		t.Fatalf("expected a standalone page, got %q %v", data, err)
	}
	created, err := runImageTool(t, env, "createWidget", map[string]any{"items": []string{"chat://fox.png"}, "intent": "show"})
	if err != nil {
		t.Fatal(err)
	}
	stored, err := widgets.Get(widgetTestProject, "chat-1", created["id"].(string))
	if err != nil || stored.Items[0].Source != "chat://fox.png" {
		t.Fatalf("unexpected source %+v %v", stored, err)
	}
	if got := exportedTestPaths(t, env, map[string]any{"widget": created["id"], "destination": "gallery"}); len(got) != 1 || got[0] != "gallery/fox.png" {
		t.Fatalf("unexpected gallery export %v", got)
	}
	for _, args := range []map[string]any{{"intent": "x"}, {"widget": page.ID, "paths": []string{"chat://fox.png"}, "intent": "x"}, {"widget": "00000000", "intent": "x"}, {"paths": []string{"chat://../widgets/widgets.json"}, "intent": "x"}} {
		if _, err := runImageTool(t, env, "exportMedia", args); err == nil {
			t.Errorf("expected %v to be refused", args)
		}
	}
}

func TestChatMediaIsReadableButNotWritable(t *testing.T) {
	env := exportTestEnv(t)
	env.FileAccess = tools.FileAccessNone
	if result, err := runImageTool(t, env, "stat", map[string]any{"path": "chat://fox.png", "intent": "check"}); err != nil || result["exists"] != true {
		t.Fatalf("chat media must be readable at every access level: %v %v", result, err)
	}
	env.FileAccess = tools.FileAccessSystem
	for name, args := range map[string]map[string]any{
		"copyFile":  {"path": "chat://fox.png", "destination": "chat://copy.png", "intent": "x"},
		"createDir": {"path": "chat://folder", "intent": "x"},
		"editFile":  {"action": "create", "path": "chat://note.txt", "content": "x", "intent": "x"},
		"stat":      {"path": "chat://../widgets", "intent": "x"},
	} {
		if _, err := runImageTool(t, env, name, args); err == nil {
			t.Errorf("%s must refuse %v", name, args)
		}
	}
	entries, err := os.ReadDir(filepath.Dir(chatMediaTestPath(t, "chat-1", "chat://fox.png")))
	if err != nil || len(entries) != 1 {
		t.Fatalf("chat media changed: %v %v", entries, err)
	}
}

func TestChatMediaFollowsChatLifecycle(t *testing.T) {
	env := exportTestEnv(t)
	current := "chat-1"
	env.CurrentChatID = func() string { return current }
	if err := widgets.RenameChat(widgetTestProject, "chat-1", "final"); err != nil {
		t.Fatal(err)
	}
	current = "final"
	if result, err := runImageTool(t, env, "stat", map[string]any{"path": "chat://fox.png", "intent": "check"}); err != nil || result["exists"] != true {
		t.Fatalf("media must follow the renamed chat: %v %v", result, err)
	}
	if err := widgets.RemoveChat(widgetTestProject, "final"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Dir(filepath.Dir(chatMediaTestPath(t, "final", "chat://fox.png")))); !os.IsNotExist(err) {
		t.Fatalf("media must be deleted with the chat: %v", err)
	}
}
