package clipboard

import (
	"os/exec"
	"syscall"

	"solomon/internal/childproc"
)

func clipboardPowerShell(script string) *exec.Cmd {
	cmd := childproc.Command("powershell", "-NoProfile", "-NonInteractive", "-STA", "-Command", script)
	// Clipboard probes run on text paste too; never create a console window.
	childproc.SetAttributes(cmd, syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: 0x08000000, // CREATE_NO_WINDOW
	})
	return cmd
}
