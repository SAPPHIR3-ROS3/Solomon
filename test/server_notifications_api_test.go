package test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/logging"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/server"
)

func TestNotificationsAPIAndSlashOutput(t *testing.T) {
	logging.RecordNotification("system", "Notification API fixture")
	response := httptest.NewRecorder()
	server.NotificationsHandlerForTest()(response, httptest.NewRequest("GET", "/__solomon/notifications", nil))
	var page logging.NotificationPage
	if err := json.Unmarshal(response.Body.Bytes(), &page); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, entry := range page.Entries {
		if entry.Message == "Notification API fixture" {
			found = true
		}
	}
	if !found || response.Code != 200 {
		t.Fatal("notification missing from API")
	}
	for _, sample := range []struct{ output, want string }{
		{"===SYSTEM===\nSaved\n===SYSTEM===\n", ""},
		{"Command data\n===SYSTEM===\nSaved\n===SYSTEM===\nMore data", "Command data\n\nMore data"},
		{"\x1b[35m===SYSTEM===\x1b[0m\nNotice\n===SYSTEM===\n", ""},
	} {
		if got := server.SlashChatOutputForTest(sample.output); got != sample.want {
			t.Errorf("got %q, want %q", got, sample.want)
		}
	}
}

func TestUnknownEndpointIsNamedWithoutNotifying(t *testing.T) {
	t.Cleanup(logging.IsolateNotificationsForTest(t.TempDir()))
	response := httptest.NewRecorder()
	server.UnknownEndpointHandlerForTest()(response, httptest.NewRequest("GET", "/__solomon/not-there?chat=one", nil))
	if response.Code != http.StatusNotFound || !strings.Contains(response.Body.String(), "GET /__solomon/not-there") {
		t.Fatalf("unexpected response: %d %s", response.Code, response.Body)
	}
	entries, err := logging.ReadNotifications()
	if err != nil || len(entries) != 0 {
		t.Fatalf("unknown endpoint raised notifications: %#v, %v", entries, err)
	}
}

func TestNotificationsArePagedAndCountedForTheLastWeek(t *testing.T) {
	t.Cleanup(logging.IsolateNotificationsForTest(t.TempDir()))
	now := time.Now()
	total := logging.NotificationPageSize*2 + 7
	for index := range total {
		date := now.Add(-time.Duration(index/3) * 12 * time.Hour).Format(time.RFC3339)
		logging.RecordNotificationAtForTest(date, "system", fmt.Sprintf("Notice %d", index))
	}
	seen := map[string]bool{}
	before := ""
	for _, size := range []int{logging.NotificationPageSize, logging.NotificationPageSize, 7} {
		response := httptest.NewRecorder()
		server.NotificationsHandlerForTest()(response, httptest.NewRequest("GET", "/__solomon/notifications?before="+url.QueryEscape(before), nil))
		var page logging.NotificationPage
		if err := json.Unmarshal(response.Body.Bytes(), &page); err != nil {
			t.Fatal(err)
		}
		if len(page.Entries) != size || page.WeekCount != 14*3 {
			t.Fatalf("got %d entries and count %d, want %d and %d", len(page.Entries), page.WeekCount, size, 14*3)
		}
		for _, entry := range page.Entries {
			seen[entry.ID] = true
		}
		before = page.Next
	}
	if len(seen) != total || before != "" {
		t.Fatalf("pages covered %d of %d entries, next %q", len(seen), total, before)
	}
}

func TestNotificationPageShowsEntriesAppendedByAnotherProcess(t *testing.T) {
	dir := t.TempDir()
	t.Cleanup(logging.IsolateNotificationsForTest(dir))
	logging.RecordNotification("system", "First")
	if page, err := logging.ReadNotificationPage(""); err != nil || len(page.Entries) != 1 {
		t.Fatalf("unexpected first page: %#v, %v", page, err)
	}
	file, err := os.OpenFile(filepath.Join(dir, "notifications.jsonl"), os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if err := json.NewEncoder(file).Encode(logging.Notification{ID: "other", CreatedAt: time.Now().Format(time.RFC3339Nano), Level: "error", Message: "Second"}); err != nil {
		t.Fatal(err)
	}
	if page, err := logging.ReadNotificationPage(""); err != nil || len(page.Entries) != 2 {
		t.Fatalf("appended entry missing: %#v, %v", page, err)
	}
}
