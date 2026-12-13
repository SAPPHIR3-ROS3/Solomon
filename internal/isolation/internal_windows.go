package isolation

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/paths"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/usage"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/webbridge"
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

func internal(ctx context.Context, cmd *exec.Cmd, policy usage.Policy, socket string) (func(), error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if !windowsAvailable() {
		return nil, fmt.Errorf("Windows AppContainer APIs are unavailable")
	}
	preferSandboxPowerShell(cmd)
	var roots []string
	var err error
	if requested, scoped := ctx.Value(shellPathsKey{}).([]string); scoped {
		roots, err = windowsShellRoots(policy, requested)
	} else {
		roots, err = allowedRoots(policy)
	}
	if err != nil {
		return nil, err
	}
	var profile *windowsSandboxProfile
	var commandSID *windows.SID
	var release func()
	batch, _ := ctx.Value(windowsBatchKey{}).(*windowsShellBatch)
	_, scoped := ctx.Value(shellPathsKey{}).([]string)
	if batch != nil && scoped {
		var workspace []string
		profile, workspace, err = batch.acquire(ctx, policy)
		if err != nil {
			return nil, err
		}
		release = batch.mu.Unlock
		if len(roots) < len(workspace) || !slices.Equal(roots[:len(workspace)], workspace) {
			release()
			return nil, fmt.Errorf("shell batch workspace changed during preparation")
		}
		roots = roots[len(workspace):]
		commandSID, err = newWindowsCommandCapability()
		if err != nil {
			release()
			return nil, err
		}
	} else {
		profile, err = newWindowsSandboxProfile()
		if err != nil {
			return nil, err
		}
		commandSID = profile.sid
		release = profile.close
	}
	var token windows.Token
	var job windows.Handle
	var changed []aclGrant
	var closeProxy func()
	scratch, err := os.MkdirTemp("", "solomon-sandbox-*")
	cleanup := func() {
		activations.Delete(cmd)
		if job != 0 {
			_ = windows.CloseHandle(job)
		}
		if token != 0 {
			_ = token.Close()
		}
		revokeWindowsGrants(commandSID, changed)
		if closeProxy != nil {
			closeProxy()
		}
		if scratch != "" {
			_ = os.RemoveAll(scratch)
		}
		release()
	}
	fail := func(err error) (func(), error) { cleanup(); return nil, err }
	if err != nil {
		return fail(err)
	}
	if policy.Files == "none" {
		cmd.Dir = scratch
	}
	grant := func(path string, mode windows.ACCESS_MODE, access windows.ACCESS_MASK) error {
		return addWindowsGrant(ctx, commandSID, &changed, path, mode, access)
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
	privateSID, err := grantWindowsPaths(ctx, roots, commandSID, &changed)
	if err != nil {
		return fail(err)
	}
	if !windowsSharedExecutable(cmd.Path) {
		if err := grant(cmd.Path, windows.GRANT_ACCESS, windows.FILE_GENERIC_READ|windows.FILE_GENERIC_EXECUTE); err != nil {
			return fail(err)
		}
	}
	if err := ctx.Err(); err != nil {
		return fail(err)
	}
	var source windows.Token
	if err := windows.OpenProcessToken(windows.CurrentProcess(), windows.TOKEN_DUPLICATE|windows.TOKEN_QUERY|windows.TOKEN_ASSIGN_PRIMARY, &source); err != nil {
		return fail(err)
	}
	defer source.Close()
	capabilities := securityCapabilities{SID: profile.sid}
	var tokenCapabilities []windows.SIDAndAttributes
	if commandSID != profile.sid {
		tokenCapabilities = append(tokenCapabilities, windows.SIDAndAttributes{Sid: commandSID, Attributes: windows.SE_GROUP_ENABLED})
	}
	if privateSID == nil {
		privateSID = profile.privateSID
	}
	if privateSID != nil {
		tokenCapabilities = append(tokenCapabilities, windows.SIDAndAttributes{Sid: privateSID, Attributes: windows.SE_GROUP_ENABLED})
	}
	if len(tokenCapabilities) != 0 {
		capabilities.Capabilities = &tokenCapabilities[0]
		capabilities.Count = uint32(len(tokenCapabilities))
	}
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
	directory := cmd.Dir
	if directory != "" {
		directory, err = longWindowsPath(directory)
		if err != nil {
			return fail(err)
		}
		if !windowsPowerShell(cmd.Path) {
			cmd.Dir = directory
		}
	}
	if !windowsPowerShell(cmd.Path) {
		scratch, err = longWindowsPath(scratch)
		if err != nil {
			return fail(err)
		}
	}
	setCommandLine(cmd)
	setPowerShellDirectory(cmd, directory)
	commandPath := windowsSandboxPath()
	if socket != "" && scoped {
		bin, err := windowsWebRequestShim(scratch, grant)
		if err != nil {
			return fail(fmt.Errorf("prepare Windows web-request command: %w", err))
		}
		commandPath = bin + string(filepath.ListSeparator) + commandPath
	}
	cmd.Env = []string{"SystemRoot=" + os.Getenv("SystemRoot"), "PATH=" + commandPath, "PATHEXT=.COM;.EXE;.BAT;.CMD", "TEMP=" + scratch, "TMP=" + scratch, "USERPROFILE=" + scratch}
	if socket != "" {
		cmd.Env = append(cmd.Env, "SOLOMON_WEB_SOCKET="+socket)
	}
	for key, value := range policy.Environment {
		cmd.Env = append(cmd.Env, key+"="+value)
	}
	if socket != "" {
		closeProxy, err = webbridge.ConfigureSandboxProxy(ctx, cmd, socket, func(path string) error {
			return grant(path, windows.GRANT_ACCESS, windows.FILE_GENERIC_READ|windows.FILE_GENERIC_WRITE|windows.FILE_GENERIC_EXECUTE)
		})
		if err != nil {
			return fail(err)
		}
	}
	if err := ctx.Err(); err != nil {
		return fail(err)
	}
	return cleanup, nil
}

func windowsSharedExecutable(path string) bool {
	for _, key := range []string{"SystemRoot", "ProgramFiles", "ProgramFiles(x86)", "ProgramW6432"} {
		if base := os.Getenv(key); base != "" && windowsPathWithin(base, path) {
			return true
		}
	}
	return false
}

func windowsWebRequestShim(scratch string, grant func(string, windows.ACCESS_MODE, windows.ACCESS_MASK) error) (string, error) {
	executable, err := os.Executable()
	if err != nil {
		return "", err
	}
	if !windowsSharedExecutable(executable) {
		if err := grant(executable, windows.GRANT_ACCESS, windows.FILE_GENERIC_READ|windows.FILE_GENERIC_EXECUTE); err != nil {
			return "", err
		}
	}
	bin := filepath.Join(scratch, "solomon-web")
	if err := os.Mkdir(bin, 0700); err != nil {
		return "", err
	}
	script := "@echo off\r\n" +
		"if /I not \"%~1\"==\"web-request\" exit /b 64\r\n" +
		"\"" + strings.ReplaceAll(executable, "%", "%%") + "\" %*\r\n"
	if err := os.WriteFile(filepath.Join(bin, "solomon.cmd"), []byte(script), 0600); err != nil {
		return "", err
	}
	return bin, nil
}

func addWindowsGrant(ctx context.Context, sid *windows.SID, grants *[]aclGrant, path string, mode windows.ACCESS_MODE, access windows.ACCESS_MASK) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := containerACL(path, sid, mode, access, true); err != nil {
		return err
	}
	*grants = append(*grants, aclGrant{path: path, inherit: true})
	return nil
}

func revokeWindowsGrants(sid *windows.SID, grants []aclGrant) {
	for i := len(grants) - 1; i >= 0; i-- {
		_ = containerACL(grants[i].path, sid, windows.REVOKE_ACCESS, 0, grants[i].inherit)
	}
}

func grantWindowsPaths(ctx context.Context, roots []string, sid *windows.SID, grants *[]aclGrant) (*windows.SID, error) {
	privateHome, err := paths.SolomonHome()
	if err != nil {
		return nil, err
	}
	privateHome, err = filepath.EvalSymlinks(privateHome)
	if err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	var privateSID *windows.SID
	if err == nil && windowsGrantsOverlap(privateHome, roots) {
		privateSID, err = protectWindowsSolomonHome(ctx, privateHome)
		if err != nil {
			return nil, fmt.Errorf("protect private Solomon state: %w", err)
		}
	}
	const access = windows.FILE_GENERIC_READ | windows.FILE_GENERIC_WRITE | windows.FILE_GENERIC_EXECUTE | windows.DELETE
	_ = addWindowsGrant(ctx, sid, grants, `\\.\NUL`, windows.GRANT_ACCESS, windows.FILE_GENERIC_READ|windows.FILE_GENERIC_WRITE)
	for _, root := range roots {
		if err := addWindowsGrant(ctx, sid, grants, root, windows.GRANT_ACCESS, access); err != nil {
			return nil, fmt.Errorf("authorize AppContainer filesystem: %w", err)
		}
	}
	for _, path := range hiddenRoots() {
		real, err := filepath.EvalSymlinks(path)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("resolve private AppContainer path: %w", err)
		}
		if privateSID != nil && strings.EqualFold(real, privateHome) {
			continue
		}
		if windowsGrantsOverlap(real, roots) {
			if err := addWindowsGrant(ctx, sid, grants, real, windows.DENY_ACCESS, privateFilesDeny); err != nil {
				return nil, fmt.Errorf("protect private AppContainer path: %w", err)
			}
		}
	}
	return privateSID, nil
}

func windowsGrantsOverlap(private string, roots []string) bool {
	for _, root := range roots {
		if windowsPathWithin(root, private) {
			return true
		}
		// Exact file attachments are individually authorized and do not
		// expose any neighboring entries in a private directory.
		if windowsPathWithin(private, root) {
			info, err := os.Stat(root)
			if err != nil || info.IsDir() {
				return true
			}
		}
	}
	return false
}

func windowsPathWithin(root, path string) bool {
	rel, err := filepath.Rel(root, path)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return false
	}
	ancestor := path
	if rel != "." {
		for range strings.Split(rel, string(filepath.Separator)) {
			ancestor = filepath.Dir(ancestor)
		}
	}
	if root == ancestor {
		return true
	}
	// Windows paths can include case-sensitive directories. A case-insensitive
	// lexical match alone cannot establish that the roots are the same object.
	rootInfo, rootErr := os.Stat(root)
	ancestorInfo, ancestorErr := os.Stat(ancestor)
	return rootErr == nil && ancestorErr == nil && os.SameFile(rootInfo, ancestorInfo)
}

func windowsShellRoots(policy usage.Policy, requested []string) ([]string, error) {
	switch policy.Files {
	case "", "none", "workspace", "user", "system":
	default:
		return nil, fmt.Errorf("invalid Files policy %q", policy.Files)
	}
	workspacePolicy := policy
	if policy.Files != "none" {
		workspacePolicy.Files = "workspace"
	}
	roots, err := allowedRoots(workspacePolicy)
	if err != nil || len(requested) == 0 {
		return roots, err
	}
	boundaries := append([]string(nil), roots...)
	if policy.Files == "user" {
		boundaries, err = allowedRoots(policy)
		if err != nil {
			return nil, err
		}
	}
	attachments, err := attachmentPaths(policy.Allowed)
	if err != nil {
		return nil, err
	}
	for _, path := range requested {
		if !filepath.IsAbs(path) {
			if filepath.VolumeName(path) != "" || strings.HasPrefix(path, `\`) || strings.HasPrefix(path, "/") {
				return nil, fmt.Errorf("invalid shell path %q", path)
			}
			path = filepath.Join(policy.Root, path)
		}
		if strings.Contains(path[len(filepath.VolumeName(path)):], ":") {
			return nil, fmt.Errorf("invalid shell path %q", path)
		}
		real, err := filepath.EvalSymlinks(path)
		if err != nil {
			return nil, fmt.Errorf("resolve shell path %q: %w", path, err)
		}
		matches := false
		for _, attached := range attachments {
			if strings.EqualFold(real, attached) {
				matches = true
				break
			}
		}
		if matches {
			continue
		}
		allowed := policy.Files == "system"
		for _, boundary := range boundaries {
			allowed = allowed || windowsPathWithin(boundary, real)
		}
		if !allowed {
			return nil, fmt.Errorf("shell path %q is outside the Files policy", path)
		}
		for _, hidden := range hiddenRoots() {
			protected, err := filepath.EvalSymlinks(hidden)
			if err != nil && !os.IsNotExist(err) {
				return nil, err
			}
			if err == nil && windowsPathWithin(protected, real) {
				return nil, fmt.Errorf("shell path %q is in a protected directory", path)
			}
		}
		info, err := os.Stat(real)
		if err != nil {
			return nil, err
		}
		if !info.IsDir() && !info.Mode().IsRegular() {
			return nil, fmt.Errorf("shell path %q must be a regular file or directory", path)
		}
		duplicate := false
		for _, root := range roots {
			if windowsPathWithin(root, real) && windowsPathWithin(real, root) {
				duplicate = true
				break
			}
		}
		// NTFS inheritance can be disabled on an existing child. An explicit
		// request must get an explicit grant even when it is in the workspace.
		if !duplicate {
			roots = append(roots, real)
		}
	}
	return roots, nil
}

func windowsSandboxPath() string {
	system := filepath.Join(os.Getenv("SystemRoot"), "System32")
	// Keep the host PATH out of the sandbox. Git for Windows exposes its CLI in cmd.
	for _, key := range []string{"ProgramW6432", "ProgramFiles", "ProgramFiles(x86)"} {
		root := os.Getenv(key)
		if !filepath.IsAbs(root) || strings.ContainsRune(root, filepath.ListSeparator) {
			continue
		}
		bin := filepath.Join(root, "Git", "cmd")
		if info, err := os.Stat(filepath.Join(bin, "git.exe")); err == nil && info.Mode().IsRegular() {
			return system + string(filepath.ListSeparator) + bin
		}
	}
	return system
}

func setPowerShellDirectory(cmd *exec.Cmd, directory string) {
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
	if directory == "" || commandAt < 0 {
		return
	}
	directory = strings.ReplaceAll(directory, "'", "''")
	mount := "New-PSDrive -Name Solomon -PSProvider FileSystem -Root '" + directory + "' -Scope Global -ErrorAction Stop | Out-Null"
	if name == "powershell.exe" {
		trace := func(stage string) string {
			if os.Getenv("SOLOMON_WINDOWS_SHELL_TRACE") != "1" {
				return ""
			}
			return "[Console]::Error.WriteLine('sandbox PowerShell: " + stage + "'); [Console]::Error.Flush(); "
		}
		mount = trace("checking location") + "if ($PWD.ProviderPath -ine '" + directory + "') { " +
			trace("getting filesystem provider") + "$solomonProvider = $ExecutionContext.SessionState.Provider.GetOne('FileSystem'); " +
			trace("constructing drive") + "$solomonDrive = [System.Management.Automation.PSDriveInfo]::new('Solomon', $solomonProvider, '" +
			directory + "', '', $null); " + trace("mounting drive") + "$null = $ExecutionContext.SessionState.Drive.New($solomonDrive, 'global'); " +
			trace("setting location") + "$null = $ExecutionContext.SessionState.Path.SetLocation('Solomon:\\') }; " + trace("running command")
	} else {
		mount += "; Set-Location -LiteralPath 'Solomon:\\' -ErrorAction Stop"
	}
	cmd.Args[commandAt+1] = "try { " + mount +
		" } catch { [Console]::Error.WriteLine('sandbox working directory: ' + $_.Exception.ToString()); exit 1 }; " +
		cmd.Args[commandAt+1]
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

func preferSandboxPowerShell(cmd *exec.Cmd) {
	if !windowsPowerShell(cmd.Path) || len(cmd.Args) != 5 ||
		!strings.EqualFold(cmd.Args[1], "-NoProfile") ||
		!strings.EqualFold(cmd.Args[2], "-NonInteractive") ||
		!strings.EqualFold(cmd.Args[3], "-Command") ||
		(cmd.SysProcAttr != nil && cmd.SysProcAttr.CmdLine != "") {
		return
	}
	system := os.Getenv("SystemRoot")
	if system == "" || !strings.EqualFold(filepath.Clean(cmd.Path), filepath.Join(system, "System32", "WindowsPowerShell", "v1.0", "powershell.exe")) {
		return
	}
	for _, key := range []string{"ProgramW6432", "ProgramFiles"} {
		root := os.Getenv(key)
		if !filepath.IsAbs(root) {
			continue
		}
		candidate := filepath.Join(root, "PowerShell", "7", "pwsh.exe")
		if info, err := os.Stat(candidate); err == nil && info.Mode().IsRegular() {
			cmd.Path = candidate
			cmd.Args[0] = candidate
			return
		}
	}
}
