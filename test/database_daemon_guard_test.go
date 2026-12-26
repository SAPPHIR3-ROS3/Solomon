package test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/gofrs/flock"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/database"
)

func TestDatabaseIsNotMigratedUnderARunningDaemon(t *testing.T) {
	home := t.TempDir()
	setSolomonHome(t, home)
	version := func() (int, error) {
		db, err := database.Open(context.Background(), home, database.Data)
		if err != nil {
			return 0, err
		}
		defer db.Close()
		var version int
		return version, db.QueryRow("PRAGMA user_version").Scan(&version)
	}
	openChatModelDatabase(t, "ALTER TABLE chat_session DROP COLUMN model_provider; ALTER TABLE chat_session DROP COLUMN model_id; PRAGMA user_version=15")

	path := database.DaemonLockPath(home)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	daemon := flock.New(path)
	if held, err := daemon.TryLock(); err != nil || !held {
		t.Fatalf("daemon lock: %v %v", held, err)
	}
	defer daemon.Close()

	if _, err := version(); !errors.Is(err, database.ErrDaemonOutdated) {
		t.Fatalf("migration under an older daemon: %v", err)
	}
	release := database.ServeAsDaemon(home)
	if _, err := version(); err != nil {
		t.Fatalf("the daemon could not migrate its own database: %v", err)
	}
	release()
	if got, err := version(); err != nil || got <= 15 {
		t.Fatalf("current database under a running daemon: version=%d err=%v", got, err)
	}
}

func TestSuiteNeverUsesTheRealSolomonHome(t *testing.T) {
	profile, err := os.UserHomeDir()
	if err != nil {
		t.Skip(err)
	}
	home := os.Getenv("SOLOMON_HOME")
	if home == "" || filepath.Clean(home) == filepath.Join(profile, ".solomon") {
		t.Fatalf("tests run on SOLOMON_HOME=%q", home)
	}
}
