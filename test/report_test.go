package test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/database"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/logging"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/server"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/support"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/support/delivery"
)

func TestReportRedactsAndKeepsNewestLogs(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	redacted := logging.RedactReport("user " + home + " mail a@b.co token Bearer super-secret sk-abcdefghijklmnopqrstuvwxyz from 10.1.2.3")
	if strings.Contains(redacted, home) || strings.Contains(redacted, "a@b.co") || strings.Contains(redacted, "super-secret") || strings.Contains(redacted, "sk-abcdefghijklmnopqrstuvwxyz") || strings.Contains(redacted, "10.1.2.3") {
		t.Fatalf("redaction missed data: %s", redacted)
	}
	dir := t.TempDir()
	logging.LogInit(logging.INFO_LOG_LEVEL)
	restore := logging.IsolateNotificationsForTest(dir)
	defer restore()
	if err := logging.Configure(logging.Config{Dir: dir, WriteFile: true, Retention: 7}); err != nil {
		t.Fatal(err)
	}
	var block strings.Builder
	for i := 0; i < 40; i++ {
		block.WriteString("[2026-10-20T00:00:00Z][DEBUG][a.go:1][main] skip\n")
		block.WriteString("[2026-10-20T00:00:00Z][INFO][a.go:1][main] " + strings.Repeat("i", 1000) + "\n")
	}
	if err := os.WriteFile(filepath.Join(dir, "2026-10-20.log"), []byte(block.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	logs, err := logging.ReportLogs()
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(logs, "DEBUG") || len(logs) == 0 || len(logs) > logging.ReportLogByteLimit {
		t.Fatalf("report logs = %d bytes, debug=%v", len(logs), strings.Contains(logs, "DEBUG"))
	}
}

func TestSupportReportPostsAnonymizedBodyWithoutDaemon(t *testing.T) {
	var got map[string]string
	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Error(err)
		}
		w.WriteHeader(http.StatusCreated)
	}))
	defer remote.Close()
	restore := delivery.SetDestinationForTest(remote.URL)
	defer restore()
	home := t.TempDir()
	setSolomonHome(t, home)
	logs := filepath.Join(home, "logs")
	if err := os.MkdirAll(filepath.Join(logs, "server"), 0o700); err != nil {
		t.Fatal(err)
	}
	line := "[2026-10-20T00:00:00Z][ERROR][a.go:1][main] failed at /tmp/secret-path token sk-abcdefghijklmnopqrstuvwxyz\n"
	if err := os.WriteFile(filepath.Join(logs, "2026-10-20.log"), []byte(line), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(logs, "server", "server.log"), []byte("daemon exited during startup\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	payload, err := support.Build(ctx, "see a@b.co", []string{"2026-12-15T13:28:30Z error Unable to load chat [http://127.0.0.1:64518/__solomon/projects/x/chats/y?token=abc]: connection failed"})
	if err != nil {
		t.Fatal(err)
	}
	if outcome, err := delivery.Deliver(ctx, payload); err != nil || outcome.Saved {
		t.Fatalf("%+v %v", outcome, err)
	}
	var memory map[string]any
	if err := json.Unmarshal([]byte(got["memory"]), &memory); err != nil {
		t.Fatalf("missing memory metrics: %v", err)
	}
	if got["note"] != "see a@b.co" || strings.Contains(got["logs"], "sk-abcdefghijklmnopqrstuvwxyz") || strings.Contains(got["logs"], "/tmp/secret-path") {
		t.Fatalf("payload %#v", got)
	}
	for _, want := range []string{"failed at", "[gui] ", "Unable to load chat", "daemon state: missing", "daemon exited during startup"} {
		if !strings.Contains(got["logs"], want) {
			t.Fatalf("report misses %q: %s", want, got["logs"])
		}
	}
	if strings.Contains(got["logs"], "token=abc") {
		t.Fatalf("query string leaked: %s", got["logs"])
	}
	if _, err := support.Build(ctx, strings.Repeat("x", logging.ReportNoteLimit+1), nil); err == nil {
		t.Fatal("long note accepted")
	}
}

func TestReportAPIRejectsLongNoteBeforeLaunchingSupport(t *testing.T) {
	restore := server.SetSupportExecutableForTest(filepath.Join(t.TempDir(), "missing-solomon"))
	defer restore()
	request := httptest.NewRequest(http.MethodPost, "/__solomon/report", strings.NewReader(`{"note":"`+strings.Repeat("x", logging.ReportNoteLimit+1)+`"}`))
	response := httptest.NewRecorder()
	server.ReportHandlerForTest()(response, request)
	if response.Code != http.StatusBadRequest {
		body, _ := io.ReadAll(response.Body)
		t.Fatalf("status %d %s", response.Code, body)
	}
}

func TestReportLogsPreferDatabaseErrorsAndCollapseRepeats(t *testing.T) {
	home := t.TempDir()
	setSolomonHome(t, home)
	ctx := context.Background()
	db, err := database.Open(ctx, home, database.Logs)
	if err != nil {
		t.Fatal(err)
	}
	base := time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC)
	add := func(offset int, level, message string) {
		at := base.Add(time.Duration(offset) * time.Millisecond)
		line := "[" + at.Format(time.RFC3339Nano) + "][DIAGNOSTIC][a.go:1][main] " + message
		if _, err := database.AppendLog(ctx, db, database.LogEvent{Time: at, Source: "application", Level: level, Message: line}); err != nil {
			t.Fatal(err)
		}
	}
	add(0, "ERROR", "desktop API proxy failed | map[error:dial tcp refused]")
	for i := 1; i <= 50; i++ {
		add(i, "WARNING", fmt.Sprintf("outbound HTTP request finished | map[duration_ms:%d]", i))
	}
	for i := 100; i < 2100; i++ {
		add(i, "INFO", "chat stream event "+strings.Repeat("i", 200))
	}
	db.Close()
	logs := logging.ReportLogsForHome(ctx, home)
	if len(logs) > logging.ReportLogByteLimit {
		t.Fatalf("logs exceed budget: %d", len(logs))
	}
	if !strings.Contains(logs, "desktop API proxy failed") {
		t.Fatal("old error was pushed out by info lines")
	}
	if strings.Count(logs, "outbound HTTP request finished") != 1 || !strings.Contains(logs, "repeated 50 times") {
		t.Fatalf("repeated warnings were not collapsed: %s", logs[:min(len(logs), 2000)])
	}
	if !strings.Contains(logs, "chat stream event") {
		t.Fatal("info context missing")
	}
}
