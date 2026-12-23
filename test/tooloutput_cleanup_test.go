package test

import (
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	agentruntime "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/runtime"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/chatstore"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	serverruntime "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/server"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/tooloutput"
)

func createTestSpill(t *testing.T, projectID, chatID string) string {
	t.Helper()
	svc := tooloutput.NewService(projectID, tooloutput.Limits{MaxBytes: 10, MaxLines: 10})
	out := svc.Apply(map[string]any{"output": strings.Repeat("x", 50)}, tooloutput.Meta{SessionID: chatID, ToolCallID: "call", ToolName: "shell"})
	path, _ := out.(map[string]any)["spill_path"].(string)
	if path == "" {
		t.Fatalf("no spill created: %v", out)
	}
	return path
}

func assertSpillReadable(t *testing.T, projectID, chatID, path string) {
	t.Helper()
	f, err := tooloutput.NewService(projectID, tooloutput.DefaultLimits()).OpenSpill(chatID, path)
	if err != nil {
		t.Fatalf("open spill for %s: %v", chatID, err)
	}
	defer f.Close()
	data, err := io.ReadAll(f)
	if err != nil || string(data) != strings.Repeat("x", 50) {
		t.Fatalf("spill content %q, %v", data, err)
	}
}

func assertSpillDenied(t *testing.T, projectID, chatID, path string) {
	t.Helper()
	f, err := tooloutput.NewService(projectID, tooloutput.DefaultLimits()).OpenSpill(chatID, path)
	if f != nil {
		f.Close()
	}
	if !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("open %s for %q: got %v, want not exist", path, chatID, err)
	}
}

func TestSpillSurvivesRuntimeClose(t *testing.T) {
	setSolomonHome(t, t.TempDir())
	path := createTestSpill(t, testProjectHex, "chat")
	p := &config.Provider{Name: "p", BaseURL: "http://127.0.0.1:9", APIKey: "k"}
	cfg := &config.Root{
		Current:   config.Current{Provider: "p", Model: "m"},
		Providers: map[string]*config.Provider{"p": p},
	}
	rt := agentruntime.NewRuntime(nil, cfg, p, testProjectHex, t.TempDir(), &chatstore.Session{ID: "chat"})
	if err := rt.Close(); err != nil {
		t.Fatal(err)
	}
	assertSpillReadable(t, testProjectHex, "chat", path)
}

func TestSpillSurvivesChatRename(t *testing.T) {
	setSolomonHome(t, t.TempDir())
	for _, id := range []string{"before", "other"} {
		if err := chatstore.WriteSession(testProjectHex, &chatstore.Session{ID: id, CreatedAt: time.Now()}); err != nil {
			t.Fatal(err)
		}
	}
	path := createTestSpill(t, testProjectHex, "before")
	if err := chatstore.RenameSessionFile(testProjectHex, "before", "after"); err != nil {
		t.Fatal(err)
	}
	assertSpillReadable(t, testProjectHex, "after", path)
	assertSpillDenied(t, testProjectHex, "other", path)
}

func TestOpenSpillRejectsPathsItDoesNotOwn(t *testing.T) {
	setSolomonHome(t, t.TempDir())
	path := createTestSpill(t, testProjectHex, "chat")
	outside := filepath.Join(t.TempDir(), filepath.Base(path))
	if err := os.WriteFile(outside, []byte("secret"), 0o600); err != nil {
		t.Fatal(err)
	}
	assertSpillDenied(t, testProjectHex, "chat", outside)
	assertSpillDenied(t, testProjectHex, "", path)
	link := filepath.Join(filepath.Dir(path), "chat-link.txt")
	if err := os.Symlink(outside, link); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	assertSpillDenied(t, testProjectHex, "chat", link)
}

func TestPruneRemovesOnlyExpiredSpills(t *testing.T) {
	setSolomonHome(t, t.TempDir())
	expired := createTestSpill(t, testProjectHex, "old")
	recent := createTestSpill(t, testProjectHex, "new")
	now := time.Now()
	old := now.Add(-tooloutput.SpillRetention - time.Hour)
	if err := os.Chtimes(expired, old, old); err != nil {
		t.Fatal(err)
	}
	if err := tooloutput.PruneExpired(now); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(expired); !os.IsNotExist(err) {
		t.Fatalf("expired spill still present: %v", err)
	}
	assertSpillReadable(t, testProjectHex, "new", recent)
}

func TestDeletingChatRemovesItsSpills(t *testing.T) {
	server, stop := startServerForTest(t, serverruntime.Options{})
	defer stop()
	projectID, chatID := createServerTestChat(t, server.URL)
	original := createTestSpill(t, projectID, chatID)
	other := createTestSpill(t, projectID, "other")
	if err := chatstore.RenameSessionFile(projectID, chatID, "renamed"); err != nil {
		t.Fatal(err)
	}
	renamed := createTestSpill(t, projectID, "renamed")
	request, err := http.NewRequest(http.MethodDelete, server.URL+"/__solomon/projects/"+projectID+"/chats/renamed", nil)
	if err != nil {
		t.Fatal(err)
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != http.StatusNoContent {
		t.Fatalf("delete status %d", response.StatusCode)
	}
	for _, path := range []string{original, renamed} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatalf("spill %s still present: %v", path, err)
		}
	}
	assertSpillReadable(t, projectID, "other", other)
}
