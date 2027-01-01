//go:build windows

package launcher

import (
	"os/exec"
	"syscall"

	"solomon/internal/childproc"
)

const createNoWindow = 0x08000000

func hideWindow(command *exec.Cmd) {
	childproc.SetAttributes(command, syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow})
}
