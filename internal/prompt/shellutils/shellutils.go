package shellutils

import (
	"os"
	"os/exec"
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
	if v := strings.TrimSpace(os.Getenv("SHELL")); v != "" {
		return v
	}
	if runtime.GOOS == "windows" {
		return windowsEffective()
	}
	if v := strings.TrimSpace(os.Getenv("COMSPEC")); v != "" {
		return v
	}
	return "unknown"
}
