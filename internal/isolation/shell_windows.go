package isolation

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/usage"
)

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
		worktree := solomonWorktree(policy.Root)
		for _, hidden := range hiddenRoots() {
			if worktree != "" && windowsPathWithin(worktree, real) {
				break
			}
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

// windowsSandboxPath keeps user-writable host PATH entries out of the
// sandbox. It exposes System32, Git for Windows and every host PATH directory
// inside the administrator-protected system locations (Program Files and the
// Windows directory), which AppContainers can already read and execute, so
// tools such as node, npm and python installed for all users keep working.
// windowsSandboxPath keeps the host PATH order for every directory the sandbox
// can use: system-wide installations and per-user tool directories (WinGet,
// npm, Go, Cargo, ...). It leaves out entries that would expose more than
// tools: drive roots, the profile itself or its ancestors, private state
// hidden from the sandbox, and MSYS directories, whose binaries cannot start
// in an AppContainer and would shadow the Windows commands.
func windowsSandboxPath() string {
	entries := []string{filepath.Join(os.Getenv("SystemRoot"), "System32")}
	for _, key := range []string{"ProgramW6432", "ProgramFiles", "ProgramFiles(x86)"} {
		root := os.Getenv(key)
		if !filepath.IsAbs(root) || strings.ContainsRune(root, filepath.ListSeparator) {
			continue
		}
		bin := filepath.Join(root, "Git", "cmd")
		if info, err := os.Stat(filepath.Join(bin, "git.exe")); err == nil && info.Mode().IsRegular() {
			entries = append(entries, bin)
		}
	}
	allowed := windowsToolDirFilter()
	for _, entry := range filepath.SplitList(os.Getenv("PATH")) {
		entry = strings.Trim(strings.TrimSpace(entry), `"`)
		if !filepath.IsAbs(entry) || strings.Contains(entry, "%") {
			continue
		}
		entry = filepath.Clean(entry)
		if !allowed(entry) {
			continue
		}
		if _, err := os.Stat(filepath.Join(entry, "msys-2.0.dll")); err == nil {
			continue
		}
		duplicate := false
		for _, existing := range entries {
			if strings.EqualFold(existing, entry) {
				duplicate = true
				break
			}
		}
		if !duplicate {
			entries = append(entries, entry)
		}
	}
	return strings.Join(entries, string(filepath.ListSeparator))
}

// windowsToolDirFilter reports whether a directory may be exposed to the
// sandbox read-only as a tool directory.
func windowsToolDirFilter() func(string) bool {
	home, _ := os.UserHomeDir()
	hidden := hiddenRoots()
	return func(dir string) bool {
		if filepath.Dir(dir) == dir || home != "" && windowsPathWithin(dir, home) {
			return false
		}
		for _, root := range hidden {
			if windowsPathWithin(root, dir) || windowsPathWithin(dir, root) {
				return false
			}
		}
		info, err := os.Stat(dir)
		return err == nil && info.IsDir()
	}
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
		// Use the real directory when the sandbox can resolve it: a location on
		// the Solomon: drive is not inherited by Start-Job or runspaces. The
		// drive remains the fallback for directories whose ancestors it cannot
		// read.
		mount = "if ($PWD.ProviderPath -ine '" + directory + "') { try { Set-Location -LiteralPath '" + directory +
			"' -ErrorAction Stop } catch { " + mount + "; Set-Location -LiteralPath 'Solomon:\\' -ErrorAction Stop } }"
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
