//go:build windows

package cursor

import (
	"os/exec"
	"syscall"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/childproc"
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
