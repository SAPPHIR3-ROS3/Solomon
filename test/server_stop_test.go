package test

import (
	"context"
	"io"
	"net/http"
	"path/filepath"
	"testing"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/database"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/logging"
	serverruntime "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/server"
)

func TestServerConfirmsStopWhileTheLogDatabaseIsBusy(t *testing.T) {
	server, stop := startServerForTest(t, serverruntime.Options{})
	defer stop()
	home := t.TempDir()
	if err := logging.Configure(logging.Config{DatabaseHome: home, Dir: filepath.Join(home, "logs"), WriteFile: true}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = logging.Configure(logging.Config{WriteConsole: true}) })
	db, err := database.Open(context.Background(), home, database.Logs)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	busy, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer busy.Rollback()

	response, err := (&http.Client{Timeout: 2 * time.Second}).Post(server.URL+"/_solomon/stop", "application/json", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	if err != nil || response.StatusCode != http.StatusAccepted || string(body) != `{"stopping":true}` {
		t.Fatalf("stop = %s %q: %v", response.Status, body, err)
	}
}
