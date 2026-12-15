package test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/lifecycle"
	serverruntime "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/server"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/sourcebuild"
)

func writeSourceCheckout(t *testing.T, module string) string {
	t.Helper()
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "scripts", "hot_install"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "internal", "server"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module "+module+"\n\ngo 1.27.3\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "Makefile"), []byte("hot-install:\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

func TestSourceRebuildFindsCheckoutFromNestedDirectory(t *testing.T) {
	root := writeSourceCheckout(t, sourcebuild.ModulePath)
	found, err := sourcebuild.FindRoot(filepath.Join(root, "internal", "server"))
	if err != nil {
		t.Fatal(err)
	}
	if found != root {
		t.Fatalf("FindRoot = %q, want %q", found, root)
	}
	other := writeSourceCheckout(t, "example.com/not/solomon")
	if _, err := sourcebuild.FindRoot(other); err == nil {
		t.Fatal("a checkout of another module was accepted")
	}
}

func TestSourceRebuildEnvironmentDropsPreviousBuildStamp(t *testing.T) {
	inherited := []string{
		"PATH=/usr/bin", "HOME=/home/user", "MAKEFLAGS=-j8", "MAKELEVEL=1", "VERSION=v2026.1001.0-dev",
		"SOLOMON_BUILD_VERSION_RESOLVED=1", "SOLOMON_BINARY=/old/solomon", "SOLOMON_TERMINAL_ID=7", "SOLOMON_TEST_UNSIGNED_HELPER=1", sourcebuild.WaitIdleEnv + "=1h",
	}
	got := sourcebuild.BuildEnvironmentForTest(inherited, true)
	want := []string{"PATH=/usr/bin", "HOME=/home/user", sourcebuild.StatusEnv + "=1", sourcebuild.WaitIdleEnv + "=" + sourcebuild.DefaultWaitIdle.String()}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("environment = %q, want %q", got, want)
	}
	if slices.Contains(sourcebuild.BuildEnvironmentForTest(inherited, false), sourcebuild.WaitIdleEnv+"="+sourcebuild.DefaultWaitIdle.String()) {
		t.Fatal("--now still waits for running chats")
	}
}

func TestSourceRebuildStatusFailsWhenCoordinatorVanished(t *testing.T) {
	t.Setenv("SOLOMON_HOME", t.TempDir())
	name, args := "true", []string{}
	if runtime.GOOS == "windows" {
		name, args = "cmd", []string{"/c", "exit", "0"}
	}
	command := exec.Command(name, args...)
	if err := command.Run(); err != nil {
		t.Fatal(err)
	}
	if err := sourcebuild.SaveStatusForTest(sourcebuild.Status{ID: "20261215-001552", Phase: sourcebuild.PhaseBuilding, PID: command.ProcessState.Pid(), Identity: "gone"}); err != nil {
		t.Fatal(err)
	}
	status, err := sourcebuild.LoadStatus()
	if err != nil {
		t.Fatal(err)
	}
	if status.Phase != sourcebuild.PhaseFailed || status.Error == "" || status.FinishedAt.IsZero() {
		t.Fatalf("vanished coordinator status = %+v", status)
	}
	history, err := sourcebuild.LoadHistory(10)
	if err != nil {
		t.Fatal(err)
	}
	if len(history) != 1 || history[0].ID != status.ID || history[0].Phase != sourcebuild.PhaseFailed {
		t.Fatalf("history = %+v", history)
	}
}

func TestSourceRebuildHistoryRecordsEachRebuildOnce(t *testing.T) {
	t.Setenv("SOLOMON_HOME", t.TempDir())
	started := time.Date(2026, 12, 15, 9, 0, 0, 0, time.UTC)
	record := func(status sourcebuild.Status) {
		t.Helper()
		if err := sourcebuild.AppendHistoryForTest(status); err != nil {
			t.Fatal(err)
		}
	}
	first := sourcebuild.Status{ID: "20261215-090000", Phase: sourcebuild.PhaseFailed, Error: "coordinator vanished", StartedAt: started, FinishedAt: started.Add(time.Second)}
	record(first)
	// The coordinator outlived a launcher that exited early: its real outcome
	// replaces the provisional failure instead of being dropped.
	first.Phase, first.Error, first.FinishedAt = sourcebuild.PhaseSucceeded, "", started.Add(95*time.Second)
	first.Commit, first.Branch, first.Changes, first.FromVersion, first.Version, first.Trigger = strings.Repeat("a", 40), "main", 3, "v2026.1214.0-dev", "v2026.1215.0-dev", "make"
	record(first)
	second := sourcebuild.Status{ID: "20261215-100000", Phase: sourcebuild.PhaseFailed, Error: "make hot-install exited with status 2", Trigger: "settings", StartedAt: started.Add(time.Hour), FinishedAt: started.Add(time.Hour + 10*time.Second)}
	record(second)
	record(sourcebuild.Status{ID: "running", Phase: sourcebuild.PhaseBuilding})

	history, err := sourcebuild.LoadHistory(10)
	if err != nil {
		t.Fatal(err)
	}
	if len(history) != 2 || history[0].ID != second.ID || history[1].ID != first.ID || history[1].Phase != sourcebuild.PhaseSucceeded {
		t.Fatalf("history = %+v", history)
	}
	if got := history[1].Revision(); got != "aaaaaaaa main +3 uncommitted" {
		t.Fatalf("revision = %q", got)
	}
	var table strings.Builder
	sourcebuild.WriteHistory(&table, history)
	for _, want := range []string{"1m35s", "v2026.1214.0-dev → v2026.1215.0-dev", "settings", "20261215-100000 failed: make hot-install exited with status 2"} {
		if !strings.Contains(table.String(), want) {
			t.Fatalf("history table lacks %q:\n%s", want, table.String())
		}
	}
	if limited, _ := sourcebuild.LoadHistory(1); len(limited) != 1 || limited[0].ID != second.ID {
		t.Fatalf("limited history = %+v", limited)
	}
}

func TestSourceRebuildPhaseReportsOnlyInsideCoordinator(t *testing.T) {
	t.Setenv("SOLOMON_HOME", t.TempDir())
	running := sourcebuild.Status{Phase: sourcebuild.PhaseBuilding, PID: os.Getpid()}
	if err := sourcebuild.SaveStatusForTest(running); err != nil {
		t.Fatal(err)
	}
	t.Setenv(sourcebuild.StatusEnv, "")
	sourcebuild.ReportPhase(sourcebuild.PhaseInstalling, "ignored")
	if status, _ := sourcebuild.LoadStatus(); status.Phase != sourcebuild.PhaseBuilding {
		t.Fatalf("a plain make hot-install changed the rebuild status: %+v", status)
	}
	t.Setenv(sourcebuild.StatusEnv, "1")
	sourcebuild.ReportPhase(sourcebuild.PhaseWaiting, "Waiting for 1 running chat(s) to finish")
	if status, _ := sourcebuild.LoadStatus(); status.Phase != sourcebuild.PhaseWaiting || status.Detail == "" {
		t.Fatalf("coordinator phase not recorded: %+v", status)
	}
}

func TestSourceRebuildWaitsForRunningChats(t *testing.T) {
	counts := []int{2, 2, 1, 0}
	var reported []int
	err := lifecycle.WaitForIdleForTest(context.Background(), time.Minute, time.Millisecond, func(context.Context) (int, error) {
		count := counts[0]
		counts = counts[1:]
		return count, nil
	}, func(active int) { reported = append(reported, active) })
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(reported, []int{2, 1}) {
		t.Fatalf("reported = %v", reported)
	}
	err = lifecycle.WaitForIdleForTest(context.Background(), 5*time.Millisecond, time.Millisecond, func(context.Context) (int, error) { return 1, nil }, nil)
	if err == nil || !strings.Contains(err.Error(), "running service preserved") {
		t.Fatalf("busy daemon wait error = %v", err)
	}
}

func rebuildAPIRequest(t *testing.T, method, body string) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequest(method, "/__solomon/rebuild", strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	serverruntime.HandleSourceRebuildForTest(recorder, request)
	return recorder
}

func TestSourceRebuildAPILaunchesCoordinatorForCheckout(t *testing.T) {
	t.Setenv("SOLOMON_HOME", t.TempDir())
	root := writeSourceCheckout(t, sourcebuild.ModulePath)
	type launch = sourcebuild.Options
	var launches []launch
	restore := serverruntime.SetSourceRebuildLauncherForTest(func(options sourcebuild.Options) (sourcebuild.Status, error) {
		launches = append(launches, options)
		status := sourcebuild.Status{Phase: sourcebuild.PhaseBuilding, Root: options.Root, WaitIdle: options.WaitIdle, PID: os.Getpid()}
		return status, sourcebuild.SaveStatusForTest(status)
	})
	defer restore()

	if response := rebuildAPIRequest(t, http.MethodPost, `{}`); response.Code != http.StatusBadRequest {
		t.Fatalf("rebuild without a known checkout: %d %s", response.Code, response.Body)
	}
	if response := rebuildAPIRequest(t, http.MethodPost, `{"directory":`+jsonString(t.TempDir())+`}`); response.Code != http.StatusBadRequest {
		t.Fatalf("rebuild of a non-Solomon folder: %d %s", response.Code, response.Body)
	}
	response := rebuildAPIRequest(t, http.MethodPost, `{"directory":`+jsonString(filepath.Join(root, "internal"))+`,"trigger":"settings"}`)
	if response.Code != http.StatusAccepted {
		t.Fatalf("rebuild: %d %s", response.Code, response.Body)
	}
	if want := []launch{{Root: root, WaitIdle: true, Trigger: "settings"}}; !reflect.DeepEqual(launches, want) {
		t.Fatalf("launches = %+v, want %+v", launches, want)
	}

	// The last checkout is reused, and --now skips waiting for chats.
	if err := sourcebuild.SaveStatusForTest(sourcebuild.Status{Phase: sourcebuild.PhaseSucceeded, Root: root}); err != nil {
		t.Fatal(err)
	}
	if response := rebuildAPIRequest(t, http.MethodPost, `{"wait_idle":false}`); response.Code != http.StatusAccepted {
		t.Fatalf("rebuild of last checkout: %d %s", response.Code, response.Body)
	}
	if got := launches[len(launches)-1]; got != (launch{Root: root, WaitIdle: false}) {
		t.Fatalf("last launch = %+v", got)
	}

	restoreBusy := serverruntime.SetSourceRebuildLauncherForTest(func(sourcebuild.Options) (sourcebuild.Status, error) {
		return sourcebuild.Status{Phase: sourcebuild.PhaseBuilding, Root: root}, sourcebuild.ErrRunning
	})
	defer restoreBusy()
	if response := rebuildAPIRequest(t, http.MethodPost, `{}`); response.Code != http.StatusConflict {
		t.Fatalf("concurrent rebuild: %d %s", response.Code, response.Body)
	}

	request := httptest.NewRequest(http.MethodPost, "/__solomon/rebuild", strings.NewReader(`{}`))
	request.Header.Set("Origin", "https://attacker.example")
	recorder := httptest.NewRecorder()
	serverruntime.HandleSourceRebuildForTest(recorder, request)
	if recorder.Code != http.StatusForbidden {
		t.Fatalf("cross-origin rebuild: %d", recorder.Code)
	}
}

func TestSourceRebuildAPIReportsLogTail(t *testing.T) {
	home := t.TempDir()
	t.Setenv("SOLOMON_HOME", home)
	logDir, err := sourcebuild.LogDir()
	if err != nil {
		t.Fatal(err)
	}
	logPath := filepath.Join(logDir, "20261215-001552.log")
	if err := os.MkdirAll(filepath.Dir(logPath), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(logPath, []byte("\x1b[1m── 3/9 Build ──\x1b[0m\nprogress 10%\rprogress 100%\nmake: *** [hot-install] Error 1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := sourcebuild.SaveStatusForTest(sourcebuild.Status{Phase: sourcebuild.PhaseFailed, Error: "make hot-install exited with status 2", Log: logPath}); err != nil {
		t.Fatal(err)
	}
	response := rebuildAPIRequest(t, http.MethodGet, "")
	if response.Code != http.StatusOK {
		t.Fatalf("status: %d %s", response.Code, response.Body)
	}
	var status sourcebuild.Status
	if err := json.Unmarshal(response.Body.Bytes(), &status); err != nil {
		t.Fatal(err)
	}
	want := []string{"── 3/9 Build ──", "progress 100%", "make: *** [hot-install] Error 1"}
	if status.Phase != sourcebuild.PhaseFailed || status.Error == "" || !reflect.DeepEqual(status.LogTail, want) || status.History != nil {
		t.Fatalf("status = %+v", status)
	}
}

func jsonString(value string) string {
	data, _ := json.Marshal(value)
	return string(data)
}
