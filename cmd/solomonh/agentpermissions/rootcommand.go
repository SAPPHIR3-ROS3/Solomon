package agentpermissions

import (
	"errors"
	"os"
)

// rootTools run a command as root after asking in the terminal. They are
// looked up where only root writes, never on PATH.
var rootTools = []string{
	"/usr/bin/sudo", "/run/wrappers/bin/sudo", "/usr/local/bin/sudo",
	"/usr/bin/doas", "/run/wrappers/bin/doas", "/usr/local/bin/doas",
}

// ErrNoRootTool means that this system has neither sudo nor doas.
var ErrNoRootTool = errors.New("neither sudo nor doas is installed: run the command again as root")

// RootCommand returns the program and arguments that run command as root.
func RootCommand(command ...string) ([]string, error) {
	if os.Geteuid() == 0 {
		return command, nil
	}
	for _, tool := range rootTools {
		if info, err := os.Stat(tool); err == nil && info.Mode().IsRegular() {
			return append([]string{tool}, command...), nil
		}
	}
	return nil, ErrNoRootTool
}
