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

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/childproc"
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
	pathCapabilities, err := grantWindowsPaths(ctx, roots, windowsWorkspaceRoot(policy), commandSID, &changed)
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
	source, err := childproc.OpenToken(windows.TOKEN_DUPLICATE | windows.TOKEN_QUERY | windows.TOKEN_ASSIGN_PRIMARY)
	if err != nil {
		return fail(err)
	}
	defer source.Close()
	capabilities := securityCapabilities{SID: profile.sid}
	var tokenCapabilities []windows.SIDAndAttributes
	if commandSID != profile.sid {
		tokenCapabilities = append(tokenCapabilities, windows.SIDAndAttributes{Sid: commandSID, Attributes: windows.SE_GROUP_ENABLED})
	}
	traverse, err := traverseCapabilitySID()
	if err != nil {
		return fail(err)
	}
	tools, err := toolsCapabilitySID()
	if err != nil {
		return fail(err)
	}
	tokenCapabilities = append(tokenCapabilities, windows.SIDAndAttributes{Sid: traverse, Attributes: windows.SE_GROUP_ENABLED}, windows.SIDAndAttributes{Sid: tools, Attributes: windows.SE_GROUP_ENABLED})
	for _, capability := range append(profile.capabilities, pathCapabilities...) {
		duplicate := false
		for _, existing := range tokenCapabilities {
			duplicate = duplicate || windows.EqualSid(existing.Sid, capability)
		}
		if !duplicate {
			tokenCapabilities = append(tokenCapabilities, windows.SIDAndAttributes{Sid: capability, Attributes: windows.SE_GROUP_ENABLED})
		}
	}
	if webbridge.DirectApproved(ctx) {
		for _, value := range []string{"S-1-15-3-1", "S-1-15-3-2", "S-1-15-3-3"} {
			sid, err := windows.StringToSid(value)
			if err != nil {
				return fail(err)
			}
			tokenCapabilities = append(tokenCapabilities, windows.SIDAndAttributes{Sid: sid, Attributes: windows.SE_GROUP_ENABLED})
		}
	}
	if len(tokenCapabilities) != 0 {
		capabilities.Capabilities = &tokenCapabilities[0]
		capabilities.Count = uint32(len(tokenCapabilities))
	}
	ok, _, tokenErr := containerToken.Call(uintptr(source), uintptr(unsafe.Pointer(&capabilities)), uintptr(unsafe.Pointer(&token)))
	if ok == 0 {
		return fail(fmt.Errorf("create AppContainer token: %w", tokenErr))
	}
	if err := ownNewFiles(token); err != nil {
		return fail(fmt.Errorf("set the owner of new sandbox files: %w", err))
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
	if home := sandboxHome(policy); home != "" {
		cmd.Env = append(cmd.Env[:len(cmd.Env)-1], "USERPROFILE="+home)
		for _, key := range []string{"APPDATA", "LOCALAPPDATA", "HOMEDRIVE", "HOMEPATH"} {
			if value := os.Getenv(key); value != "" {
				cmd.Env = append(cmd.Env, key+"="+value)
			}
		}
	}
	if socket != "" {
		cmd.Env = append(cmd.Env, "SOLOMON_WEB_SOCKET="+socket)
	}
	pythonPath, err := windowsPythonShim(scratch)
	if err != nil {
		return fail(err)
	}
	if extra := policy.Environment["PYTHONPATH"]; extra != "" {
		pythonPath += string(filepath.ListSeparator) + extra
	}
	cmd.Env = append(cmd.Env, "PYTHONPATH="+pythonPath)
	for key, value := range policy.Environment {
		if strings.EqualFold(key, "PYTHONPATH") {
			continue
		}
		cmd.Env = append(cmd.Env, key+"="+value)
	}
	if socket != "" {
		executable, err := os.Executable()
		if err != nil {
			return fail(err)
		}
		if !scoped && !windowsSharedExecutable(executable) {
			if err := grant(executable, windows.GRANT_ACCESS, windows.FILE_GENERIC_READ|windows.FILE_GENERIC_EXECUTE); err != nil {
				return fail(err)
			}
		}
		childArgs := []string{executable, "web-proxy-child", cmd.Path, cmd.SysProcAttr.CmdLine}
		cmd.Path, cmd.Args = executable, append(childArgs, cmd.Args[1:]...)
		cmd.SysProcAttr.CmdLine = ""
		closeProxy, err = webbridge.ConfigureSandboxProxy(ctx, cmd, socket)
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
		return fmt.Errorf("before ACL change for %q after %d completed changes: %w", path, len(*grants), err)
	}
	start := time.Now()
	if err := containerACL(path, sid, mode, access, true); err != nil {
		return fmt.Errorf("ACL change for %q after %s: %w", path, time.Since(start).Round(time.Millisecond), err)
	}
	*grants = append(*grants, aclGrant{path: path, inherit: true})
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("after ACL change for %q took %s (%d completed changes): %w", path, time.Since(start).Round(time.Millisecond), len(*grants), err)
	}
	return nil
}

func revokeWindowsGrants(sid *windows.SID, grants []aclGrant) {
	for i := len(grants) - 1; i >= 0; i-- {
		_ = containerACL(grants[i].path, sid, windows.REVOKE_ACCESS, 0, grants[i].inherit)
	}
}

// grantWindowsPaths authorizes the sandbox paths and returns the capabilities
// the token needs. The workspace root is authorized once and permanently for
// a capability derived from its path, so later commands in the same workspace
// need no ACL change: a temporary grant would rewrite the ACL of every file in
// the tree twice per command, which takes minutes for a large workspace such
// as a user profile. Other paths (attachments, scratch, sockets) are granted
// to sid and recorded in grants for revocation.
func grantWindowsPaths(ctx context.Context, roots []string, workspace string, sid *windows.SID, grants *[]aclGrant) ([]*windows.SID, error) {
	privateHome, err := paths.SolomonHome()
	if err != nil {
		return nil, err
	}
	privateHome, err = filepath.EvalSymlinks(privateHome)
	if err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	homeExists := err == nil
	privateSID, err := windows.StringToSid(windowsPrivateCapability)
	if err != nil {
		return nil, err
	}
	capabilities := []*windows.SID{privateSID}
	protectedHome := false
	if homeExists && windowsGrantsOverlap(privateHome, roots) {
		if _, err := protectWindowsSolomonHome(ctx, privateHome); err != nil {
			return nil, fmt.Errorf("protect private Solomon state: %w", err)
		}
		protectedHome = true
	}
	const access = windows.FILE_GENERIC_READ | windows.FILE_GENERIC_WRITE | windows.FILE_GENERIC_EXECUTE | windows.DELETE
	if sid != nil {
		_ = addWindowsGrant(ctx, sid, grants, `\\.\NUL`, windows.GRANT_ACCESS, windows.FILE_GENERIC_READ|windows.FILE_GENERIC_WRITE)
	}
	git := ""
	if workspace != "" {
		git = LinkedGitDirectory(workspace)
	}
	for _, root := range roots {
		if workspace != "" && (strings.EqualFold(root, workspace) || root == git) {
			capability, err := grantWindowsWorkspace(root, access)
			if err != nil {
				return nil, fmt.Errorf("authorize AppContainer workspace: %w", err)
			}
			capabilities = append(capabilities, capability)
			continue
		}
		if err := addWindowsGrant(ctx, sid, grants, root, windows.GRANT_ACCESS, access); err != nil {
			return nil, fmt.Errorf("authorize AppContainer filesystem: %w", err)
		}
	}
	grantWindowsAncestors(roots, privateHome)
	grantWindowsToolDirs(filepath.SplitList(windowsSandboxPath()))
	for _, path := range hiddenRoots() {
		real, err := filepath.EvalSymlinks(path)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("resolve private AppContainer path: %w", err)
		}
		if protectedHome && strings.EqualFold(real, privateHome) {
			continue
		}
		if windowsGrantsOverlap(real, roots) {
			if err := denyWindowsPrivate(real, privateSID); err != nil {
				return nil, fmt.Errorf("protect private AppContainer path: %w", err)
			}
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return capabilities, nil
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
