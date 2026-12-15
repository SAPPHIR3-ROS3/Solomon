package test

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/cmd/solomonh/agentpermissions"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/chatstore"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/database"
	serverruntime "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/server"
)

func TestUsageDatabaseUpgrade(t *testing.T) {
	home := t.TempDir()
	db, err := database.Open(context.Background(), home, database.Data)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("ALTER TABLE chat_session DROP COLUMN usage_access; PRAGMA user_version=12"); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	db, err = database.Open(context.Background(), home, database.Data)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var count int
	if err := db.QueryRow("SELECT count(*) FROM pragma_table_info('chat_session') WHERE name='usage_access'").Scan(&count); err != nil || count != 1 {
		t.Fatalf("Usage migration missing: %d %v", count, err)
	}
}

func TestUsageChatPermissionsPersist(t *testing.T) {
	server, stop := startServerForTest(t, serverruntime.Options{})
	defer stop()
	projectID, chatID := createServerTestChat(t, server.URL)
	endpoint := server.URL + "/__solomon/projects/" + projectID + "/chats/" + chatID
	stale, err := chatstore.ReadSession(projectID, chatID)
	if err != nil {
		t.Fatal(err)
	}
	patch := func(value string, want int) {
		t.Helper()
		req, err := http.NewRequest(http.MethodPatch, endpoint+"/permissions", strings.NewReader(`{"usageAccess":"`+value+`"}`))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != want {
			t.Fatalf("Usage PATCH %s: %d", value, resp.StatusCode)
		}
	}
	patch("read-only", http.StatusOK)
	if err := chatstore.WriteSession(projectID, stale); err != nil {
		t.Fatal(err)
	}
	response, err := http.Get(endpoint)
	if err != nil {
		t.Fatal(err)
	}
	var actual struct {
		UsageAccess string `json:"usageAccess"`
	}
	decodeServerTestJSON(t, response, &actual)
	expected := "read-only"
	if expected == agentpermissions.Active().Usage {
		expected = ""
	}
	if actual.UsageAccess != expected {
		t.Fatalf("Usage choice lost: %q", actual.UsageAccess)
	}
	patch("invalid", http.StatusBadRequest)
	patch(agentpermissions.Active().Usage, http.StatusOK)
	session, err := chatstore.ReadSession(projectID, chatID)
	if err != nil || session.UsageAccess != "" {
		t.Fatalf("default restore: %+v %v", session, err)
	}
}
