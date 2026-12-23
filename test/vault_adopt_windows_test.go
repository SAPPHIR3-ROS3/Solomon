//go:build windows

package test

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/cmd/solomonh/vaultsvc"
)

// startFakeDaemon runs a system program from <root>\<digest>\solomon.exe.
func startFakeDaemon(t *testing.T, root, digest string) *exec.Cmd {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(os.Getenv("SystemRoot"), "System32", "PING.EXE"))
	if err != nil {
		t.Skip(err)
	}
	image := filepath.Join(root, digest, "solomon.exe")
	if err := os.MkdirAll(filepath.Dir(image), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(image, data, 0o700); err != nil {
		t.Fatal(err)
	}
	command := exec.Command(image, "-n", "120", "127.0.0.1")
	if err := command.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = command.Process.Kill()
		_ = command.Wait()
	})
	return command
}

func TestRestartedHelperRecognizesRunningDaemons(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	command := startFakeDaemon(t, root, "aaaa")
	pid := uint32(command.Process.Pid)
	record := func(unsigned bool, digest string, offset int64) {
		t.Helper()
		_ = os.Remove(filepath.Join(root, ".daemons.json"))
		if err := vaultsvc.RecordForTest(vaultsvc.NewLauncherForTest(root, unsigned), pid, digest, offset); err != nil {
			t.Fatal(err)
		}
	}
	known := func(unsigned bool) bool {
		_, ok := vaultsvc.NewLauncherForTest(root, unsigned).Caller(pid)
		return ok
	}

	if known(false) {
		t.Fatal("a daemon without a record was accepted")
	}
	record(false, "aaaa", 1)
	if known(false) {
		t.Fatal("a reused process ID was accepted")
	}
	record(false, "bbbb", 0)
	if known(false) {
		t.Fatal("another program was accepted")
	}
	record(true, "aaaa", 0)
	if known(false) {
		t.Fatal("a release helper accepted a daemon started without hardening")
	}
	if !known(true) {
		t.Fatal("the test helper lost its own daemon")
	}
	if err := os.WriteFile(filepath.Join(root, ".daemons.json"), []byte("{broken"), 0o600); err != nil {
		t.Fatal(err)
	}
	if known(false) {
		t.Fatal("a damaged record was accepted")
	}
	record(false, "aaaa", 0)
	launcher := vaultsvc.NewLauncherForTest(root, false)
	if _, ok := launcher.Caller(pid); !ok {
		t.Fatal("a restarted helper does not recognize a running daemon")
	}

	// The adopted daemon is watched like any other: once it ends it is
	// forgotten and its copy removed.
	_ = command.Process.Kill()
	_ = command.Wait()
	if _, ok := launcher.Caller(pid); ok {
		t.Fatal("an ended daemon is still accepted")
	}
	deadline := time.Now().Add(10 * time.Second)
	for {
		if _, err := os.Stat(filepath.Join(root, "aaaa")); os.IsNotExist(err) {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the copy of an ended daemon was kept")
		}
		time.Sleep(20 * time.Millisecond)
	}
}
