//go:build !windows

package tunnel

import (
	"fmt"
	"os"
	"os/user"
	"path/filepath"
	"strings"
	"syscall"
)

func shim(dir, executable, tool string) (string, string, os.FileMode) {
	content := "#!/bin/sh\nexec " + shellQuote(executable) + " web-ssh " + tool + " \"$@\"\n"
	return filepath.Join(dir, tool), content, 0o755
}

func proxyCommand(executable string) string {
	return "exec " + shellQuote(executable) + " web-connect %h %p"
}

func shellQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", `'\''`) + "'"
}

func executableMode(info os.FileInfo) bool {
	return info.Mode().Perm()&0o111 != 0
}

func fallbackConfig(args []string) string {
	if explicitConfig(args) || trustedSystemConfig() {
		return ""
	}
	account, err := user.Current()
	if err == nil && account.HomeDir != "" {
		config := filepath.Join(account.HomeDir, ".ssh", "config")
		if _, err := os.Stat(config); err == nil {
			return config
		}
	}
	return os.DevNull
}

func trustedSystemConfig() bool {
	info, err := os.Stat("/etc/ssh/ssh_config")
	if err != nil {
		return true
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	return !ok || stat.Uid == 0 || int(stat.Uid) == os.Getuid()
}

func execTool(path string, argv []string) int {
	err := syscall.Exec(path, argv, os.Environ())
	fmt.Fprintln(os.Stderr, err)
	return 126
}

func GitSSHCommand(dir, _ string) string {
	return shellQuote(ShimPath(dir, "ssh"))
}
