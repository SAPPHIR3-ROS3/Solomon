package processconsole

import (
	"os/exec"
	"syscall"

	"golang.org/x/sys/windows"
)

// ConfigureBackground keeps an existing console or creates a hidden one for
// the command and its subprocesses when launched by a background service.
func ConfigureBackground(cmd *exec.Cmd) {
	if _, err := windows.GetConsoleCP(); err == nil {
		return
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow: true, CreationFlags: windows.CREATE_NEW_CONSOLE,
	}
}
