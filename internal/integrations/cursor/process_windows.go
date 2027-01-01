//go:build windows

package cursor

import (
	"os/exec"
	"syscall"

	"solomon/internal/childproc"
)

const createNoWindow = 0x08000000

func configureSidecarProcess(cmd *exec.Cmd) {
	if cmd == nil {
		return
	}
	childproc.SetAttributes(cmd, syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: createNoWindow,
	})
}
