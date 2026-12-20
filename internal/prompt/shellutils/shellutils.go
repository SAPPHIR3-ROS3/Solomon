package shellutils

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

func ModelShell() string {
	if runtime.GOOS == "windows" {
		return Effective()
	}
	for _, path := range []string{"/bin/bash", "/usr/bin/bash"} {
		if _, err := exec.LookPath(path); err == nil {
			return path
		}
	}
	return "/bin/sh"
}

func Effective() string {
	if runtime.GOOS == "windows" {
		// SHELL is a Unix convention; on Windows it is usually exported by Git
		// Bash/MSYS, which may be missing and cannot start inside the
		// AppContainer sandbox. Only native Windows shells are honored.
		if v := strings.TrimSpace(os.Getenv("SHELL")); nativeWindowsShell(v) {
			return v
		}
		return windowsEffective()
	}
	if v := strings.TrimSpace(os.Getenv("SHELL")); v != "" {
		return v
	}
	if v := strings.TrimSpace(os.Getenv("COMSPEC")); v != "" {
		return v
	}
	return "unknown"
}

func nativeWindowsShell(path string) bool {
	if path == "" {
		return false
	}
	switch strings.ToLower(filepath.Base(path)) {
	case "cmd.exe", "powershell.exe", "pwsh.exe":
	default:
		return false
	}
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}
