//go:build windows

package cloak

import (
	"os/exec"
	"syscall"

	"solomon/internal/childproc"
)

const createNoWindow = 0x08000000

func configureCloakProcess(cmd *exec.Cmd) {
	if cmd == nil {
		return
	}
	childproc.SetAttributes(cmd, syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: createNoWindow,
	})
}
