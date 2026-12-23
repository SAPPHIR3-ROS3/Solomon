package processconsole

import (
	"os/exec"
	"syscall"

	"golang.org/x/sys/windows"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/childproc"
)

// ConfigureBackground keeps an existing console or creates a hidden one for
// the command and its subprocesses when launched by a background service.
func ConfigureBackground(cmd *exec.Cmd) {
	if _, err := windows.GetConsoleCP(); err == nil {
		return
	}
	childproc.SetAttributes(cmd, syscall.SysProcAttr{
		HideWindow: true, CreationFlags: windows.CREATE_NEW_CONSOLE,
	})
}
