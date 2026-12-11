package isolation

import (
	"context"
	"crypto/rand"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/usage"
	"golang.org/x/sys/windows"
)

var userenv = windows.NewLazySystemDLL("userenv.dll")
var createProfile = userenv.NewProc("CreateAppContainerProfile")
var deleteProfile = userenv.NewProc("DeleteAppContainerProfile")
var containerToken = windows.NewLazySystemDLL("kernelbase.dll").NewProc("CreateAppContainerToken")

type securityCapabilities struct {
	SID          *windows.SID
	Capabilities *windows.SIDAndAttributes
	Count        uint32
	Reserved     uint32
}

func windowsAvailable() bool { return createProfile.Find() == nil && containerToken.Find() == nil }

func internal(_ context.Context, cmd *exec.Cmd, policy usage.Policy, socket string) (func(), error) {
	if !windowsAvailable() {
		return nil, fmt.Errorf("Windows AppContainer APIs are unavailable")
	}
	roots, err := allowedRoots(policy)
	if err != nil {
		return nil, err
	}
	name, err := windows.UTF16PtrFromString("Solomon.Sandbox." + rand.Text())
	if err != nil {
		return nil, err
	}
	var sid *windows.SID
	result, _, _ := createProfile.Call(uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(name)), 0, 0, uintptr(unsafe.Pointer(&sid)))
	if int32(result) < 0 {
		return nil, fmt.Errorf("create AppContainer profile: HRESULT 0x%x", result)
	}
	var token windows.Token
	var job windows.Handle
	var changed []aclGrant
	var closeDesktop func()
	var junction string
	scratch, err := os.MkdirTemp("", "solomon-sandbox-*")
	cleanup := func() {
		activations.Delete(cmd)
		if closeDesktop != nil {
			closeDesktop()
		}
		if job != 0 {
			_ = windows.CloseHandle(job)
		}
		if token != 0 {
			_ = token.Close()
		}
		for i := len(changed) - 1; i >= 0; i-- {
			_ = containerACL(changed[i].path, sid, windows.REVOKE_ACCESS, 0, changed[i].inherit)
		}
		if junction != "" {
			_ = os.Remove(junction)
		}
		if scratch != "" {
			_ = os.RemoveAll(scratch)
		}
		_, _, _ = deleteProfile.Call(uintptr(unsafe.Pointer(name)))
		_ = windows.FreeSid(sid)
	}
	fail := func(err error) (func(), error) { cleanup(); return nil, err }
	if err != nil {
		return fail(err)
	}
	if policy.Files == "none" {
		cmd.Dir = scratch
	}
	grant := func(path string, mode windows.ACCESS_MODE, access windows.ACCESS_MASK) error {
		if err := containerACL(path, sid, mode, access, true); err != nil {
			return err
		}
		changed = append(changed, aclGrant{path: path, inherit: true})
		return nil
	}
	attachments, err := attachmentPaths(policy.Allowed)
	if err != nil {
		return fail(err)
	}
	roots = append(roots, attachments...)
	roots = append(roots, scratch)
	if socket != "" {
		roots = append(roots, filepath.Dir(socket))
	}
	for _, root := range roots {
		if err := grant(root, windows.GRANT_ACCESS, windows.FILE_GENERIC_READ|windows.FILE_GENERIC_WRITE|windows.FILE_GENERIC_EXECUTE|windows.DELETE); err != nil {
			return fail(fmt.Errorf("authorize AppContainer filesystem: %w", err))
		}
	}
	shared := false
	for _, key := range []string{"SystemRoot", "ProgramFiles", "ProgramFiles(x86)", "ProgramW6432"} {
		base := os.Getenv(key)
		if base != "" && strings.HasPrefix(strings.ToLower(filepath.Clean(cmd.Path)), strings.ToLower(filepath.Clean(base))+string(filepath.Separator)) {
			shared = true
		}
	}
	if !shared {
		if err := grant(cmd.Path, windows.GRANT_ACCESS, windows.FILE_GENERIC_READ|windows.FILE_GENERIC_EXECUTE); err != nil {
			return fail(err)
		}
	}
	for _, root := range hiddenRoots() {
		if _, err := os.Stat(root); err == nil {
			if err := grant(root, windows.DENY_ACCESS, 0x1f01ff&^windows.FILE_TRAVERSE); err != nil {
				return fail(err)
			}
		}
	}
	closeDesktop, err = allowServiceDesktop(sid)
	if err != nil {
		return fail(err)
	}
	var source windows.Token
	if err := windows.OpenProcessToken(windows.CurrentProcess(), windows.TOKEN_DUPLICATE|windows.TOKEN_QUERY|windows.TOKEN_ASSIGN_PRIMARY, &source); err != nil {
		return fail(err)
	}
	defer source.Close()
	capabilities := securityCapabilities{SID: sid}
	ok, _, tokenErr := containerToken.Call(uintptr(source), uintptr(unsafe.Pointer(&capabilities)), uintptr(unsafe.Pointer(&token)))
	if ok == 0 {
		return fail(fmt.Errorf("create AppContainer token: %w", tokenErr))
	}
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.Token = syscall.Token(token)
	cmd.SysProcAttr.HideWindow = true
	cmd.SysProcAttr.CreationFlags |= windows.CREATE_SUSPENDED | windows.CREATE_NO_WINDOW
	job, err = windows.CreateJobObject(nil, nil)
	if err != nil {
		return fail(err)
	}
	limits := windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{}
	limits.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE | windows.JOB_OBJECT_LIMIT_ACTIVE_PROCESS
	limits.BasicLimitInformation.ActiveProcessLimit = 256
	if _, err := windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation, uintptr(unsafe.Pointer(&limits)), uint32(unsafe.Sizeof(limits))); err != nil {
		return fail(err)
	}
	cmd.Cancel = func() error { return windows.TerminateJobObject(job, 1) }
	cmd.WaitDelay = 3 * time.Second
	activations.Store(cmd, func() error {
		process, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE|windows.PROCESS_SUSPEND_RESUME, false, uint32(cmd.Process.Pid))
		if err != nil {
			return err
		}
		defer windows.CloseHandle(process)
		if err := windows.AssignProcessToJobObject(job, process); err != nil {
			return err
		}
		status, _, _ := windows.NewLazySystemDLL("ntdll.dll").NewProc("NtResumeProcess").Call(uintptr(process))
		if int32(status) < 0 {
			return windows.NTStatus(status)
		}
		return nil
	})
	if cmd.Dir != "" {
		cmd.Dir, err = longWindowsPath(cmd.Dir)
		if err != nil {
			return fail(err)
		}
	}
	powershellRoot := ""
	if windowsPowerShell(cmd.Path) && cmd.Dir != "" && highIntegrity() {
		junction, err = mountWorkspace(cmd.Dir)
		if err != nil {
			return fail(err)
		}
		if err = grant(junction, windows.GRANT_ACCESS, windows.FILE_GENERIC_READ|windows.FILE_GENERIC_WRITE|windows.FILE_GENERIC_EXECUTE|windows.DELETE); err != nil {
			return fail(err)
		}
		powershellRoot = junction
	}
	if !windowsPowerShell(cmd.Path) {
		scratch, err = longWindowsPath(scratch)
		if err != nil {
			return fail(err)
		}
	}
	setCommandLine(cmd)
	setPowerShellDirectory(cmd, powershellRoot)
	cmd.Env = []string{"SystemRoot=" + os.Getenv("SystemRoot"), "PATH=" + os.Getenv("SystemRoot") + `\System32`, "TEMP=" + scratch, "TMP=" + scratch, "USERPROFILE=" + scratch}
	if socket != "" {
		cmd.Env = append(cmd.Env, "SOLOMON_WEB_SOCKET="+socket)
	}
	for key, value := range policy.Environment {
		cmd.Env = append(cmd.Env, key+"="+value)
	}
	return cleanup, nil
}

func setPowerShellDirectory(cmd *exec.Cmd, powershellRoot string) {
	name := strings.ToLower(filepath.Base(cmd.Path))
	if name != "powershell.exe" && name != "pwsh.exe" {
		return
	}
	commandAt := -1
	hasInputFormat := false
	for i := 1; i < len(cmd.Args); i++ {
		switch strings.ToLower(cmd.Args[i]) {
		case "-inputformat":
			hasInputFormat = true
		case "-command":
			if i+1 < len(cmd.Args) {
				commandAt = i
			}
		}
	}
	var prefix []string
	if commandAt >= 0 && !hasInputFormat {
		prefix = append(prefix, "-InputFormat", "None")
	}
	if commandAt >= 0 && len(prefix) > 0 {
		cmd.Args = append(cmd.Args[:commandAt], append(prefix, cmd.Args[commandAt:]...)...)
		commandAt += len(prefix)
	}
	if cmd.Dir == "" || commandAt < 0 {
		return
	}
	directory := cmd.Dir
	if powershellRoot != "" {
		directory = powershellRoot
	}
	directory = strings.ReplaceAll(directory, "'", "''")
	cmd.Args[commandAt+1] = "[Console]::Out.WriteLine('ps-start'); [Console]::Out.Flush(); try { New-PSDrive -Name Solomon -PSProvider FileSystem -Root '" + directory + "' -Scope Global -ErrorAction Stop | Out-Null; [Console]::Out.WriteLine('ps-drive'); [Console]::Out.Flush(); Set-Location -LiteralPath 'Solomon:\\' -ErrorAction Stop; [Console]::Out.WriteLine('ps-location ' + (Get-Location).Path); [Console]::Out.Flush() } catch { [Console]::Out.WriteLine('ps-error ' + $_); [Console]::Out.Flush(); exit 1 }; " + cmd.Args[commandAt+1]
}

func setCommandLine(cmd *exec.Cmd) {
	if !strings.EqualFold(filepath.Base(cmd.Path), "cmd.exe") || cmd.SysProcAttr.CmdLine != "" {
		return
	}
	for i := 1; i < len(cmd.Args)-1; i++ {
		if strings.EqualFold(cmd.Args[i], "/c") && i+2 == len(cmd.Args) {
			parts := []string{syscall.EscapeArg(cmd.Path)}
			for _, arg := range cmd.Args[1:i] {
				parts = append(parts, syscall.EscapeArg(arg))
			}
			cmd.SysProcAttr.CmdLine = strings.Join(parts, " ") + ` /s /c "` + cmd.Args[i+1] + `"`
			return
		}
	}
}

func longWindowsPath(path string) (string, error) {
	value, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return "", err
	}
	buffer := make([]uint16, 32768)
	size, err := windows.GetLongPathName(value, &buffer[0], uint32(len(buffer)))
	if err != nil {
		return "", fmt.Errorf("resolve sandbox path: %w", err)
	}
	if size >= uint32(len(buffer)) {
		return "", fmt.Errorf("sandbox path exceeds Windows path limit")
	}
	return windows.UTF16ToString(buffer[:size]), nil
}

type aclGrant struct {
	path    string
	inherit bool
}

func windowsPowerShell(path string) bool {
	return strings.EqualFold(filepath.Base(path), "powershell.exe")
}

func highIntegrity() bool {
	token := windows.GetCurrentProcessToken()
	var needed uint32
	_ = windows.GetTokenInformation(token, windows.TokenIntegrityLevel, nil, 0, &needed)
	if needed == 0 {
		return false
	}
	buffer := make([]byte, needed)
	if err := windows.GetTokenInformation(token, windows.TokenIntegrityLevel, &buffer[0], needed, &needed); err != nil {
		return false
	}
	sid := (*windows.Tokenmandatorylabel)(unsafe.Pointer(&buffer[0])).Label.Sid.String()
	return sid == "S-1-16-12288" || sid == "S-1-16-16384"
}

func mountWorkspace(target string) (string, error) {
	bases := []string{os.TempDir()}
	if volume := filepath.VolumeName(target); volume != "" {
		public := filepath.Join(volume+`\`, "Users", "Public", "SolomonMounts")
		if err := os.MkdirAll(public, 0700); err == nil {
			command := exec.Command(filepath.Join(os.Getenv("SystemRoot"), "System32", "icacls.exe"), public, "/grant", "*S-1-5-32-545:(OI)(CI)M", "/Q")
			_ = command.Run()
			bases = append([]string{public}, bases...)
		}
	}
	var last error
	for _, base := range bases {
		link := filepath.Join(base, "solomon-"+rand.Text())
		command := exec.Command(filepath.Join(os.Getenv("SystemRoot"), "System32", "cmd.exe"))
		command.SysProcAttr = &syscall.SysProcAttr{CmdLine: `cmd /d /c mklink /J "` + link + `" "` + target + `"`}
		out, err := command.CombinedOutput()
		if err == nil {
			return link, nil
		}
		last = fmt.Errorf("mount workspace: %v %s", err, out)
	}
	return "", last
}
