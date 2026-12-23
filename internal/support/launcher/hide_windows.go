//go:build windows

package launcher

import (
	"os/exec"
	"syscall"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/childproc"
)

const createNoWindow = 0x08000000

func hideWindow(command *exec.Cmd) {
	childproc.SetAttributes(command, syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow})
}
