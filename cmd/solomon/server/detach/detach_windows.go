//go:build windows

package detach

import (
	"os/exec"
	"syscall"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/childproc"
)

const createNoWindow = 0x08000000

func Configure(cmd *exec.Cmd) {
	childproc.SetAttributes(cmd, syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: syscall.CREATE_NEW_PROCESS_GROUP | createNoWindow,
	})
}
