package test

import (
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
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

func TestInterruptedChatDeletionFinishesOnRestart(t *testing.T) {
	setSolomonHome(t, t.TempDir())
	for _, id := range []string{"before", "other"} {
		if err := chatstore.WriteSession(testProjectHex, &chatstore.Session{ID: id, CreatedAt: time.Now()}); err != nil {
			t.Fatal(err)
		}
	}
	original := createTestSpill(t, testProjectHex, "before")
	other := createTestSpill(t, testProjectHex, "other")
	if err := chatstore.RenameSessionFile(testProjectHex, "before", "after"); err != nil {
		t.Fatal(err)
	}
	renamed := createTestSpill(t, testProjectHex, "after")
	if _, err := chatstore.DeleteChat(testProjectHex, "after"); err != nil {
		t.Fatal(err)
	}
	if pending, err := chatstore.PendingChatDeletions(); err != nil || len(pending) != 2 {
		t.Fatalf("pending deletions %v, %v", pending, err)
	}
	tooloutput.RetryPendingDeletions()
	for _, path := range []string{original, renamed} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatalf("spill %s still present: %v", path, err)
		}
	}
	assertSpillReadable(t, testProjectHex, "other", other)
	if pending, err := chatstore.PendingChatDeletions(); err != nil || len(pending) != 0 {
		t.Fatalf("pending deletions after retry %v, %v", pending, err)
	}
}

func TestFailedSpillRemovalStaysPending(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows reports a file in place of a directory as missing")
	}
	setSolomonHome(t, t.TempDir())
	if err := chatstore.WriteSession(testProjectHex, &chatstore.Session{ID: "chat", CreatedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Dir(createTestSpill(t, testProjectHex, "chat"))
	if _, err := chatstore.DeleteChat(testProjectHex, "chat"); err != nil {
		t.Fatal(err)
	}
	moved := dir + "-moved"
	if err := os.Rename(dir, moved); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dir, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	tooloutput.RetryPendingDeletions()
	if pending, err := chatstore.PendingChatDeletions(); err != nil || len(pending) != 1 {
		t.Fatalf("pending deletions after failure %v, %v", pending, err)
	}
	if err := os.Remove(dir); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(moved, dir); err != nil {
		t.Fatal(err)
	}
	tooloutput.RetryPendingDeletions()
	if files, err := os.ReadDir(dir); err != nil || len(files) != 0 {
		t.Fatalf("files after retry %v, %v", files, err)
	}
}

func TestChatIDChangeNeverSchedulesDeletion(t *testing.T) {
	setSolomonHome(t, t.TempDir())
	if err := chatstore.WriteSession(testProjectHex, &chatstore.Session{ID: "old", CreatedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
	path := createTestSpill(t, testProjectHex, "old")
	if err := chatstore.RenameSessionFile(testProjectHex, "old", "new"); err != nil {
		t.Fatal(err)
	}
	if err := chatstore.RemoveSessionPath(testProjectHex, "old"); err != nil {
		t.Fatal(err)
	}
	if pending, err := chatstore.PendingChatDeletions(); err != nil || len(pending) != 0 {
		t.Fatalf("pending deletions %v, %v", pending, err)
	}
	tooloutput.RetryPendingDeletions()
	assertSpillReadable(t, testProjectHex, "new", path)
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
