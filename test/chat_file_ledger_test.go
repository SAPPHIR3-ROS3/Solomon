package test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"reflect"
	"testing"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/chatstore"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/database"
	serverruntime "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/server"
)

func ledgerSessionForTest(id string) *chatstore.Session {
	now := time.Unix(1700000000, 0).UTC()
	return &chatstore.Session{
		ID: id, Title: id, CreatedAt: now,
		Messages:    []chatstore.Message{{Role: "user", Content: "Edit", CreatedAt: now}, {Role: "assistant", Content: "Done", CreatedAt: now}},
		FileChanges: map[string]chatstore.FileChangeLedger{"a.go": {AddedLines: map[string]int{"line": 2}, AfterExists: true}},
	}
}

func TestChatFileLedgerIsStoredOutsideTheChatRow(t *testing.T) {
	home := t.TempDir()
	setSolomonHome(t, home)
	session := ledgerSessionForTest("ledger")
	want := session.FileChanges
	if err := chatstore.WriteSession("project", session); err != nil {
		t.Fatal(err)
	}
	db := openTestDatabase(t, home, database.Data)
	var inline, ledgers int
	if err := db.QueryRow(`SELECT (SELECT count(*) FROM chat_session WHERE instr(metadata, 'file_changes')), (SELECT count(*) FROM chat_file_ledger)`).Scan(&inline, &ledgers); err != nil || inline != 0 || ledgers != 1 {
		t.Fatalf("inline=%d ledgers=%d err=%v", inline, ledgers, err)
	}
	reopened, err := chatstore.ReadSession("project", "ledger")
	if err != nil || !reflect.DeepEqual(reopened.FileChanges, want) {
		t.Fatalf("ledger changed: %#v %v", reopened, err)
	}
	reopened.Title = "Renamed"
	if err := chatstore.WriteSession("project", reopened); err != nil {
		t.Fatal(err)
	}
	reopened.FileChangesTouched()
	reopened.FileChanges["b.go"] = chatstore.FileChangeLedger{BeforeExists: true}
	if err := chatstore.WriteSession("project", reopened); err != nil {
		t.Fatal(err)
	}
	again, err := chatstore.ReadSession("project", "ledger")
	if err != nil || again.Title != "Renamed" || !reflect.DeepEqual(again.FileChanges, reopened.FileChanges) {
		t.Fatalf("ledger update lost: %#v %v", again, err)
	}
}

func TestChatFileLedgerUpgradeMovesInlineLedgers(t *testing.T) {
	home := t.TempDir()
	setSolomonHome(t, home)
	session := ledgerSessionForTest("legacy")
	want := session.FileChanges
	if err := chatstore.WriteSession("project", session); err != nil {
		t.Fatal(err)
	}
	if err := database.ReleaseDataPool(home); err != nil {
		t.Fatal(err)
	}
	db, err := database.Open(context.Background(), home, database.Data)
	if err != nil {
		t.Fatal(err)
	}
	var metadata string
	if err := db.QueryRow("SELECT metadata FROM chat_session").Scan(&metadata); err != nil {
		t.Fatal(err)
	}
	fields := map[string]any{}
	if err := json.Unmarshal([]byte(metadata), &fields); err != nil {
		t.Fatal(err)
	}
	fields["file_changes"] = want
	inline, err := json.Marshal(fields)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("UPDATE chat_session SET metadata = ?", string(inline)); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("DROP TABLE chat_file_ledger; PRAGMA user_version=14"); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	upgraded, err := chatstore.ReadSession("project", "legacy")
	if err != nil || !reflect.DeepEqual(upgraded.FileChanges, want) || len(upgraded.Messages) != 2 {
		t.Fatalf("upgrade lost data: %#v %v", upgraded, err)
	}
	db = openTestDatabase(t, home, database.Data)
	if err := db.QueryRow("SELECT metadata FROM chat_session").Scan(&metadata); err != nil {
		t.Fatal(err)
	}
	fields = map[string]any{}
	if err := json.Unmarshal([]byte(metadata), &fields); err != nil || fields["file_changes"] != nil || fields["title"] != "legacy" {
		t.Fatalf("metadata after upgrade: %s %v", metadata, err)
	}
}

func TestChatSessionViewCannotBeSaved(t *testing.T) {
	setSolomonHome(t, t.TempDir())
	if err := chatstore.WriteSession("project", ledgerSessionForTest("view")); err != nil {
		t.Fatal(err)
	}
	view, err := chatstore.ReadSessionView("project", "view")
	if err != nil || len(view.Messages) != 2 || view.FileChanges != nil {
		t.Fatalf("unexpected view: %#v %v", view, err)
	}
	if err := chatstore.WriteSession("project", view); err == nil {
		t.Fatal("a partial view replaced the stored chat")
	}
	complete, err := chatstore.ReadSession("project", "view")
	if err != nil || len(complete.FileChanges) != 1 {
		t.Fatalf("stored chat changed: %#v %v", complete, err)
	}
}

func TestChatSnapshotSkipsKnownVersion(t *testing.T) {
	server, stop := startServerForTest(t, serverruntime.Options{})
	defer stop()
	projectID, chatID := createServerTestChat(t, server.URL)
	endpoint := server.URL + "/__solomon/projects/" + projectID + "/chats/" + chatID
	get := func(query string) (int, string) {
		t.Helper()
		response, err := http.Get(endpoint + query)
		if err != nil {
			t.Fatal(err)
		}
		defer response.Body.Close()
		body, err := io.ReadAll(response.Body)
		if err != nil {
			t.Fatal(err)
		}
		var chat struct {
			ID      string `json:"id"`
			Version string `json:"version"`
		}
		if len(body) > 0 {
			if err := json.Unmarshal(body, &chat); err != nil || chat.ID != chatID {
				t.Fatalf("snapshot %s: %v", body, err)
			}
		}
		return response.StatusCode, chat.Version
	}
	status, version := get("")
	if status != http.StatusOK || version == "" {
		t.Fatalf("first snapshot: %d %q", status, version)
	}
	if status, _ := get("?known=" + version); status != http.StatusNoContent {
		t.Fatalf("known snapshot was sent again: %d", status)
	}
	session, err := chatstore.ReadSession(projectID, chatID)
	if err != nil {
		t.Fatal(err)
	}
	session.Title = "Changed"
	if err := chatstore.WriteSession(projectID, session); err != nil {
		t.Fatal(err)
	}
	if status, next := get("?known=" + version); status != http.StatusOK || next == version {
		t.Fatalf("changed snapshot: %d %q", status, next)
	}
}
