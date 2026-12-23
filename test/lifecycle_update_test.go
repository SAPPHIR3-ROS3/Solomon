package test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/lifecycle"
	serverruntime "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/server"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/updater"
	"github.com/gorilla/websocket"
)

func TestCoordinatedUpdateInstallsBeforeRestartAndRollsBackFailures(t *testing.T) {
	for _, failure := range []string{"", "prepare", "stop", "commit", "start"} {
		t.Run("failure="+failure, func(t *testing.T) {
			dir := t.TempDir()
			name := "solomon"
			if runtime.GOOS == "windows" {
				name += ".exe"
			}
			target, staged := filepath.Join(dir, name), filepath.Join(dir, "staged")
			if err := os.WriteFile(target, []byte("old runtime"), 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(staged, []byte("new runtime"), 0700); err != nil {
				t.Fatal(err)
			}
			var events []string
			step := func(name string) error {
				events = append(events, name)
				if failure == name {
					return errors.New(name + " failed")
				}
				return nil
			}
			ops := lifecycle.UpdateOpsForTest{
				Prepare: func() (string, string, error) { return staged, target, step("prepare") },
				Stop:    func(string) error { return step("stop") },
				Commit: func(staged, target string) error {
					if err := step("commit"); err != nil {
						return err
					}
					return updater.CommitInstall(staged, target)
				},
				Start: func(target string) error {
					data, err := os.ReadFile(target)
					if err != nil || string(data) != "new runtime" {
						t.Fatalf("restart before install: %s %v", data, err)
					}
					return step("start")
				},
				Quiesce: func() error { return step("quiesce") },
				Restore: func(target string) error {
					data, err := os.ReadFile(target)
					if err != nil || string(data) != "old runtime" {
						t.Fatalf("restore without old binary: %s %v", data, err)
					}
					return step("restore")
				},
			}
			err := lifecycle.ApplyUpdateForTest(context.Background(), "release", ops)
			if (err != nil) != (failure != "") {
				t.Fatalf("update result: %v", err)
			}
			want := map[string][]string{
				"":        {"prepare", "stop", "commit", "start"},
				"prepare": {"prepare"},
				"stop":    {"prepare", "stop", "quiesce", "restore"},
				"commit":  {"prepare", "stop", "commit", "quiesce", "restore"},
				"start":   {"prepare", "stop", "commit", "start", "quiesce", "restore"},
			}[failure]
			if !reflect.DeepEqual(events, want) {
				t.Fatalf("events=%v want=%v", events, want)
			}
			data, _ := os.ReadFile(target)
			if failure == "" && string(data) != "new runtime" {
				t.Fatalf("installed=%s", data)
			}
			if failure != "" && string(data) != "old runtime" {
				t.Fatalf("failed update replaced runtime: %s", data)
			}
		})
	}
}

func TestCoordinatedUpdateRestartsAnIsolatedDaemonAndNotifiesItsTerminal(t *testing.T) {
	for _, mode := range []string{"normal", "dev"} {
		t.Run(mode, func(t *testing.T) { testCoordinatedDaemonUpdate(t, mode) })
	}
}

func testCoordinatedDaemonUpdate(t *testing.T, mode string) {
	if mode == "dev" {
		if _, err := exec.LookPath("node"); err != nil {
			t.Skip("dev frontend fixture requires Node")
		}
	}
	dir := t.TempDir()
	setSolomonHome(t, filepath.Join(dir, "home"))
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	listener.Close()
	t.Setenv("SOLOMON_SERVER_PORT", fmt.Sprint(port))
	const tag = "v2099.1.0"
	name := "solomon"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	target, staged := filepath.Join(dir, name), filepath.Join(dir, "staged")
	build := exec.Command("go", "build", "-buildvcs=false", "-ldflags=-X github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/commands.version="+tag, "-o", target, "./cmd/solomon")
	build.Dir = ".."
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build fixture: %v %s", err, output)
	}
	// Isolate application data after building, preserving Go's module/cache paths.
	t.Setenv("HOME", dir)
	t.Setenv("USERPROFILE", dir)
	// This test exercises daemon updates with an already provisioned desktop.
	// The fictional release must never trigger a public release download.
	desktop, err := updater.DesktopExecutablePath(target)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(desktop), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(desktop, []byte("desktop fixture"), 0700); err != nil {
		t.Fatal(err)
	}
	marker, err := json.Marshal(map[string]string{"tag": tag, "cli": target})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(updater.DesktopMarkerPath(desktop), marker, 0600); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(staged, data, 0700); err != nil {
		t.Fatal(err)
	}
	args := []string{"server", "start"}
	devDir := ""
	if mode == "dev" {
		devDir = filepath.Join(dir, "gui")
		if err := os.MkdirAll(filepath.Join(devDir, "src"), 0700); err != nil {
			t.Fatal(err)
		}
		entry := filepath.Join(devDir, "node_modules", "vite", "bin", "vite.js")
		if err := os.MkdirAll(filepath.Dir(entry), 0700); err != nil {
			t.Fatal(err)
		}
		// An isolated HTTP frontend exercises dev process restart without npm
		// dependencies or access to the user's actual development server.
		fixture := `require('node:http').createServer((req,res) => res.end('dev fixture')).listen(Number(process.argv[process.argv.indexOf('--port')+1]), '127.0.0.1');`
		if err := os.WriteFile(entry, []byte(fixture), 0600); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(devDir, "package.json"), []byte(`{}`), 0600); err != nil {
			t.Fatal(err)
		}
		args = append(args, "dev", devDir)
	}
	command := exec.Command(target, args...)
	command.Dir = dir
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("start fixture: %v %s", err, output)
	}
	state, err := serverruntime.LoadState()
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if state, err := serverruntime.LoadState(); err == nil {
			identity := lifecycle.ProcessIdentityForTest(state.PID)
			request, _ := http.NewRequest(http.MethodPost, state.URL+"/_solomon/stop", nil)
			if response, err := http.DefaultClient.Do(request); err == nil {
				response.Body.Close()
			}
			_ = lifecycle.WaitProcessExitForTest(context.Background(), state.PID, identity)
		}
	}()
	connection, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(state.URL, "http")+"/__solomon/terminal?path="+dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer connection.Close()
	if _, _, err := connection.ReadMessage(); err != nil {
		t.Fatal(err)
	}
	if _, _, err := connection.ReadMessage(); err != nil {
		t.Fatal(err)
	}
	restartNotice := make(chan bool, 1)
	go func() {
		for {
			_, data, err := connection.ReadMessage()
			if err != nil {
				restartNotice <- false
				return
			}
			if strings.Contains(string(data), "solomon-restarting") {
				restartNotice <- true
				return
			}
		}
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := lifecycle.ApplyLocalUpdate(ctx, tag, staged, target); err != nil {
		t.Fatal(err)
	}
	select {
	case got := <-restartNotice:
		if !got {
			t.Fatal("terminal closed without a restart notification")
		}
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	updated, err := serverruntime.LoadState()
	if err != nil {
		t.Fatal(err)
	}
	if updated.PID == state.PID || updated.Version != tag || updated.Mode != mode || updated.DevDir != devDir {
		t.Fatalf("runtime not replaced: %+v", updated)
	}
	if mode == "dev" && (updated.VitePID == 0 || updated.VitePID == state.VitePID) {
		t.Fatalf("dev frontend not restarted: before=%+v after=%+v", state, updated)
	}
	if got := serverruntime.RunningVersion(); got != tag {
		t.Fatalf("daemon version=%q", got)
	}
	version, err := exec.Command(target, "version").CombinedOutput()
	if err != nil || !strings.Contains(string(version), tag) {
		t.Fatalf("CLI not aligned: %s %v", version, err)
	}
}

func TestCoordinatedUpdatePreservesBackupWhenNewRuntimeCannotStop(t *testing.T) {
	directory := t.TempDir()
	target := filepath.Join(directory, "solomon")
	staged := filepath.Join(directory, "staged")
	for path, content := range map[string]string{target: "old", staged: "new"} {
		if err := os.WriteFile(path, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	restored := false
	err := lifecycle.ApplyUpdateForTest(context.Background(), "release", lifecycle.UpdateOpsForTest{
		Prepare: func() (string, string, error) { return staged, target, nil }, Stop: func(string) error { return nil }, Commit: updater.CommitInstall,
		Start: func(string) error { return errors.New("new daemon failed") }, Quiesce: func() error { return errors.New("new process still holds executable") }, Restore: func(string) error { restored = true; return nil },
	})
	if err == nil || restored {
		t.Fatalf("unsafe restore: err=%v restored=%v", err, restored)
	}
	backups, err := filepath.Glob(filepath.Join(directory, ".solomon-rollback-*", "original"))
	if err != nil || len(backups) != 1 {
		t.Fatalf("backup locations=%v, err=%v", backups, err)
	}
	backup, err := os.ReadFile(backups[0])
	if err != nil || string(backup) != "old" {
		t.Fatalf("lost recoverable binary: %s %v", backup, err)
	}
}
