package test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/daemon"
)

func TestDaemonStateIsReplacedWhileBeingRead(t *testing.T) {
	setSolomonHome(t, t.TempDir())
	if _, err := daemon.LoadState(); !os.IsNotExist(err) {
		t.Fatalf("missing state: %v", err)
	}
	if err := daemon.SaveState(daemon.State{PID: 1}); err != nil {
		t.Fatal(err)
	}
	path, err := daemon.StatePath()
	if err != nil {
		t.Fatal(err)
	}
	directory, err := os.OpenRoot(filepath.Dir(path))
	if err != nil {
		t.Fatal(err)
	}
	defer directory.Close()
	reader, err := directory.Open(filepath.Base(path))
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	if err := daemon.SaveState(daemon.State{PID: 2}); err != nil {
		t.Fatalf("replace state with an open reader: %v", err)
	}
	if state, err := daemon.LoadState(); err != nil || state.PID != 2 {
		t.Fatalf("state=%+v err=%v", state, err)
	}
}
