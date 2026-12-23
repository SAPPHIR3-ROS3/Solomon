package windows_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
	"unsafe"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/cmd/solomonh/vaultsvc"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/childproc"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/server/terminal"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/vault"
	"golang.org/x/sys/windows"
)

const (
	hardenedRoleEnv = "SOLOMON_TEST_HARDENED_ROLE"
	// hardenedPIDEnv names a daemon that TestHardenedDaemonFromService started.
	hardenedPIDEnv = "SOLOMON_TEST_HARDENED_PID"
	// hardenedFilterEnv says that test runs the filter service for the daemon.
	hardenedFilterEnv = "SOLOMON_TEST_HARDENED_FILTER"
	sandboxTests      = "^(TestWindowsNetworkAndProcessTree|TestWindowsFullAccessWithManagedWebExcludesHostPipes|TestWindowsShellPermissionMatrix|TestWindowsWebGateway|TestWindowsSandboxHTTPSProxy|TestWindowsSandboxGitOnPath|TestWindowsWorkspaceLeavesUnrelatedPrivateACLUnchanged)$"
)

type hardenedReport struct {
	Child, Terminal int
	Environment     string
}

// startHardened runs tests of this binary in a process started the way solomonh
// starts the daemon.
func startHardened(t *testing.T, tests string, env ...string) (windows.Handle, uint32, string) {
	t.Helper()
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	output := filepath.Join(t.TempDir(), "output.log")
	process, pid, err := vaultsvc.StartForTest(executable, &vault.Launch{
		Executable: executable, Args: []string{"-test.v", "-test.timeout=90s", "-test.run=" + tests},
		Env: append(os.Environ(), env...), Dir: dir, Log: output,
	}, 0, false)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = windows.TerminateProcess(process, 1)
		_, _ = windows.WaitForSingleObject(process, 10_000)
		_ = windows.CloseHandle(process)
	})
	return process, pid, output
}

func TestHardenedDaemonChild(t *testing.T) {
	switch os.Getenv(hardenedRoleEnv) {
	case "":
		t.Skip("runs inside TestHardenedDaemonIsClosed")
	case "terminal":
		if err := os.WriteFile(os.Getenv("SOLOMON_TEST_HARDENED_REPORT")+".terminal", []byte(strconv.Itoa(os.Getpid())), 0o600); err != nil {
			t.Fatal(err)
		}
		time.Sleep(time.Minute)
		return
	case "sleep":
		time.Sleep(time.Minute)
		return
	}
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	report := hardenedReport{Environment: strings.Join(os.Environ(), "\n")}
	// Every sleeping goroutine holds a thread of its own.
	for range 12 {
		go windows.SleepEx(60_000, false)
	}
	_ = os.Setenv(hardenedRoleEnv, "sleep")
	child := childproc.Command(executable, "-test.run=^TestHardenedDaemonChild$")
	if err := child.Start(); err != nil {
		t.Fatal(err)
	}
	report.Child = child.Process.Pid
	_ = os.Setenv(hardenedRoleEnv, "terminal")
	path := os.Getenv("SOLOMON_TEST_HARDENED_REPORT")
	shell, err := terminal.StartTerminalProcessForTest(executable, []string{"-test.run=^TestHardenedDaemonChild$"}, filepath.Dir(executable))
	if err != nil {
		t.Fatal(err)
	}
	defer shell.Close()
	for deadline := time.Now().Add(20 * time.Second); report.Terminal == 0; time.Sleep(20 * time.Millisecond) {
		data, _ := os.ReadFile(path + ".terminal")
		report.Terminal, _ = strconv.Atoi(string(data))
		if time.Now().After(deadline) {
			t.Fatal("the terminal did not start")
		}
	}
	token, err := childproc.OpenToken(windows.TOKEN_DUPLICATE | windows.TOKEN_QUERY)
	if err != nil {
		t.Fatal(err)
	}
	token.Close()
	time.Sleep(200 * time.Millisecond)
	data, _ := json.Marshal(report)
	if err := os.WriteFile(path+".tmp", data, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(path+".tmp", path); err != nil {
		t.Fatal(err)
	}
	time.Sleep(time.Minute)
}

// asLowerProcess runs probe with the access of a process of the same user one
// integrity level below. Only solomonh may raise a daemon above this process.
func asLowerProcess(t *testing.T, probe func()) {
	t.Helper()
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	var own, lower windows.Token
	if err := windows.OpenProcessToken(windows.CurrentProcess(), windows.TOKEN_DUPLICATE|windows.TOKEN_QUERY, &own); err != nil {
		t.Fatal(err)
	}
	defer own.Close()
	if err := windows.DuplicateTokenEx(own, windows.MAXIMUM_ALLOWED, nil, windows.SecurityImpersonation, windows.TokenImpersonation, &lower); err != nil {
		t.Fatal(err)
	}
	defer lower.Close()
	sid, err := windows.StringToSid("S-1-16-4096")
	if err != nil {
		t.Fatal(err)
	}
	label := windows.Tokenmandatorylabel{Label: windows.SIDAndAttributes{Sid: sid, Attributes: windows.SE_GROUP_INTEGRITY}}
	if err := windows.SetTokenInformation(lower, windows.TokenIntegrityLevel, (*byte)(unsafe.Pointer(&label)), label.Size()); err != nil {
		t.Fatal(err)
	}
	if err := windows.SetThreadToken(nil, lower); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := windows.RevertToSelf(); err != nil {
			panic(err)
		}
	}()
	probe()
}

func threadsOf(t *testing.T, pid uint32) []uint32 {
	t.Helper()
	snapshot, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPTHREAD, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer windows.CloseHandle(snapshot)
	entry := windows.ThreadEntry32{Size: uint32(unsafe.Sizeof(windows.ThreadEntry32{}))}
	var threads []uint32
	for err = windows.Thread32First(snapshot, &entry); err == nil; err = windows.Thread32Next(snapshot, &entry) {
		if entry.OwnerProcessID == pid {
			threads = append(threads, entry.ThreadID)
		}
	}
	return threads
}

func canOpenProcess(pid uint32, access uint32) bool {
	process, err := windows.OpenProcess(access, false, pid)
	if err == nil {
		_ = windows.CloseHandle(process)
	}
	return err == nil
}

func canOpenThread(id uint32, access uint32) bool {
	thread, err := windows.OpenThread(access, false, id)
	if err == nil {
		_ = windows.CloseHandle(thread)
	}
	return err == nil
}

func probeDaemon(t *testing.T, pid uint32, threads []uint32) {
	t.Helper()
	for name, access := range map[string]uint32{"write memory": windows.PROCESS_VM_WRITE, "read memory": windows.PROCESS_VM_READ, "create threads": windows.PROCESS_CREATE_THREAD, "copy handles": windows.PROCESS_DUP_HANDLE, "change access": windows.WRITE_DAC} {
		if canOpenProcess(pid, access) {
			t.Errorf("another process may %s of the daemon", name)
		}
	}
	if !canOpenProcess(pid, windows.SYNCHRONIZE|windows.PROCESS_TERMINATE|windows.PROCESS_QUERY_LIMITED_INFORMATION) {
		t.Error("the user cannot wait for or stop the daemon")
	}
	for _, thread := range threads {
		for name, access := range map[string]uint32{"redirect": windows.THREAD_SET_CONTEXT, "read registers of": windows.THREAD_GET_CONTEXT, "suspend": windows.THREAD_SUSPEND_RESUME, "impersonate": windows.THREAD_IMPERSONATE, "change access to": windows.WRITE_DAC} {
			if canOpenThread(thread, access) {
				t.Errorf("another process may %s thread %d", name, thread)
			}
		}
	}
	process, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		t.Error(err)
		return
	}
	defer windows.CloseHandle(process)
	for _, access := range []uint32{windows.TOKEN_ADJUST_DEFAULT, windows.TOKEN_DUPLICATE, windows.WRITE_DAC} {
		var token windows.Token
		if windows.OpenProcessToken(process, access, &token) == nil {
			token.Close()
			t.Errorf("another process may open the daemon token with access %#x", access)
		}
	}
}

// Another process of the user cannot reach into the daemon, through any of its
// threads either, while the processes the daemon starts stay ordinary.
func TestHardenedDaemonIsClosed(t *testing.T) {
	path := os.Getenv("SOLOMON_TEST_HARDENED_REPORT")
	output := path + ".log"
	launched, _ := strconv.ParseUint(os.Getenv(hardenedPIDEnv), 10, 32)
	pid := uint32(launched)
	if pid == 0 {
		path = filepath.Join(t.TempDir(), "report.json")
		_, pid, output = startHardened(t, "^TestHardenedDaemonChild$", hardenedRoleEnv+"=daemon", "SOLOMON_TEST_HARDENED_REPORT="+path, childproc.TokenEnv+"=4")
	}
	var report hardenedReport
	deadline := time.Now().Add(30 * time.Second)
	for {
		if data, err := os.ReadFile(path); err == nil {
			if err := json.Unmarshal(data, &report); err != nil {
				t.Fatal(err)
			}
			break
		}
		if time.Now().After(deadline) {
			log, _ := os.ReadFile(output)
			t.Fatalf("no report: %s", log)
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Cleanup(func() {
		for _, child := range []int{report.Child, report.Terminal} {
			if process, err := os.FindProcess(child); err == nil {
				_ = process.Kill()
			}
		}
	})

	threads := threadsOf(t, pid)
	if len(threads) < 12 {
		t.Fatalf("daemon threads = %d", len(threads))
	}
	if launched != 0 {
		probeDaemon(t, pid, threads)
	} else {
		asLowerProcess(t, func() { probeDaemon(t, pid, threads) })
	}
	if strings.Contains(report.Environment, childproc.TokenEnv) || !strings.Contains(report.Environment, "SOLOMON_BINARY=") {
		t.Errorf("daemon environment:\n%s", report.Environment)
	}

	for name, child := range map[string]int{"child": report.Child, "terminal": report.Terminal} {
		if !canOpenProcess(uint32(child), windows.PROCESS_VM_READ|windows.PROCESS_VM_WRITE|windows.PROCESS_CREATE_THREAD) {
			t.Errorf("the %s process is closed to the user", name)
		}
		for _, thread := range threadsOf(t, uint32(child)) {
			if !canOpenThread(thread, windows.THREAD_SET_CONTEXT) {
				t.Errorf("a thread of the %s process is closed to the user", name)
			}
		}
	}
}

// The sandbox and the managed shell derive their tokens from the daemon's; they
// must work the same when the daemon is closed.
func TestSandboxWorksInHardenedDaemon(t *testing.T) {
	process, _, output := startHardened(t, sandboxTests)
	event, err := windows.WaitForSingleObject(process, 100_000)
	log, _ := os.ReadFile(output)
	if err != nil || event != windows.WAIT_OBJECT_0 {
		t.Fatalf("still running: %v\n%s", err, log)
	}
	var code uint32
	if err := windows.GetExitCodeProcess(process, &code); err != nil || code != 0 {
		t.Fatalf("exit code %d, %v\n%s", code, err, log)
	}
	if passed := strings.Count(string(log), "\n--- PASS: "); passed < 4 {
		t.Fatalf("only %d tests ran:\n%s", passed, log)
	}
}
