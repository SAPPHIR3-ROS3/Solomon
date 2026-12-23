package windows_test

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/cmd/solomonh/vaultsvc"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/vault"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/test/wfptest"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"
)

const hardenedServiceArg = "hardened-service"

type hardenedRequest struct {
	PID uint32
	Env []string
	Dir string
}

// TestHardenedDaemonFromService repeats the hardened tests with the real raised
// integrity level: a temporary LocalSystem service starts the daemon and an
// ordinary process of the user probes it.
func TestHardenedDaemonFromService(t *testing.T) {
	if !wfptest.Available() {
		t.Skip("requires an elevated administrator session for a LocalSystem service")
	}
	if linked, err := windows.GetCurrentProcessToken().GetLinkedToken(); err != nil {
		t.Skipf("this account has no ordinary token: %v", err)
	} else {
		linked.Close()
	}
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	startFilterService(t) // the sandbox tests in the daemon use it
	data, err := json.Marshal(hardenedRequest{PID: uint32(os.Getpid()), Env: os.Environ(), Dir: dir})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "request.json"), data, 0o600); err != nil {
		t.Fatal(err)
	}
	manager, err := mgr.Connect()
	if err != nil {
		t.Fatal(err)
	}
	defer manager.Disconnect()
	service, err := manager.CreateService("SolomonHardenedTest-"+rand.Text(), executable, mgr.Config{StartType: mgr.StartManual}, hardenedServiceArg, root)
	if err != nil {
		t.Fatal(err)
	}
	defer service.Close()
	defer func() {
		_, _ = service.Control(svc.Stop)
		if err := service.Delete(); err != nil {
			t.Error(err)
		}
	}()
	if err := service.Start(); err != nil {
		t.Fatal(err)
	}
	for deadline := time.Now().Add(3 * time.Minute); ; time.Sleep(100 * time.Millisecond) {
		result, err := os.ReadFile(filepath.Join(root, "result"))
		if err == nil {
			if string(result) != "ok" {
				t.Fatalf("%s", result)
			}
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("the service did not finish")
		}
	}
}

type hardenedService struct{ root string }

func runHardenedService(root string) int {
	if err := svc.Run("", hardenedService{root}); err != nil {
		return 1
	}
	return 0
}

func (s hardenedService) Execute(_ []string, requests <-chan svc.ChangeRequest, status chan<- svc.Status) (bool, uint32) {
	status <- svc.Status{State: svc.Running, Accepts: svc.AcceptStop}
	done := make(chan struct{})
	go func() {
		defer close(done)
		result := "ok"
		if err := s.run(); err != nil {
			result = err.Error()
		}
		path := filepath.Join(s.root, "result")
		if os.WriteFile(path+".tmp", []byte(result), 0o600) == nil {
			_ = os.Rename(path+".tmp", path)
		}
	}()
	for {
		select {
		case <-done:
			return false, 0
		case request := <-requests:
			status <- request.CurrentStatus
			if request.Cmd == svc.Stop {
				return false, 0
			}
		}
	}
}

func (s hardenedService) run() error {
	data, err := os.ReadFile(filepath.Join(s.root, "request.json"))
	if err != nil {
		return err
	}
	var request hardenedRequest
	if err := json.Unmarshal(data, &request); err != nil {
		return err
	}
	user, err := ordinaryToken(request.PID)
	if err != nil {
		return fmt.Errorf("read the token of the user: %w", err)
	}
	defer user.Close()
	executable, err := os.Executable()
	if err != nil {
		return err
	}
	start := func(name, tests string, unsigned bool, env ...string) (windows.Handle, uint32, error) {
		process, pid, err := vaultsvc.StartForTest(executable, &vault.Launch{
			Executable: executable, Args: []string{"-test.v", "-test.timeout=90s", "-test.run=" + tests},
			Env: append(request.Env, env...), Dir: request.Dir, Log: filepath.Join(s.root, name+".log"),
		}, user, unsigned)
		if err != nil {
			err = fmt.Errorf("%s: %w", name, err)
		}
		return process, pid, err
	}
	finish := func(name string, process windows.Handle) error {
		defer windows.CloseHandle(process)
		defer windows.TerminateProcess(process, 1)
		event, err := windows.WaitForSingleObject(process, 100_000)
		log, _ := os.ReadFile(filepath.Join(s.root, name+".log"))
		var code uint32
		if err == nil && event == windows.WAIT_OBJECT_0 {
			err = windows.GetExitCodeProcess(process, &code)
		}
		if err != nil || event != windows.WAIT_OBJECT_0 || code != 0 || !strings.Contains(string(log), "\n--- PASS: ") || strings.Contains(string(log), "\n--- SKIP: ") {
			return fmt.Errorf("%s: event %d, exit code %#x, %v\n%s", name, event, code, err, log)
		}
		return nil
	}
	report := "SOLOMON_TEST_HARDENED_REPORT=" + filepath.Join(s.root, "report")
	daemon, pid, err := start("report", "^TestHardenedDaemonChild$", false, hardenedRoleEnv+"=daemon", report)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(daemon)
	defer windows.TerminateProcess(daemon, 1)
	probe, _, probeErr := start("probe", "^TestHardenedDaemonIsClosed$", true, fmt.Sprintf("%s=%d", hardenedPIDEnv, pid), report)
	if probeErr == nil {
		probeErr = finish("probe", probe)
	}
	sandbox, _, sandboxErr := start("sandbox", sandboxTests, false, hardenedFilterEnv+"=1")
	if sandboxErr == nil {
		sandboxErr = finish("sandbox", sandbox)
	}
	return errors.Join(probeErr, sandboxErr)
}

// ordinaryToken returns the token the elevated process pid would have without
// elevation.
func ordinaryToken(pid uint32) (windows.Token, error) {
	process, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return 0, err
	}
	defer windows.CloseHandle(process)
	var token windows.Token
	if err := windows.OpenProcessToken(process, windows.TOKEN_QUERY, &token); err != nil {
		return 0, err
	}
	defer token.Close()
	return token.GetLinkedToken()
}
