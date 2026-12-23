package webbridge

import (
	"fmt"
	"os/exec"
	"syscall"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/childproc"
)

func proxyChildCommand(args []string) (*exec.Cmd, error) {
	if len(args) < 2 {
		return nil, fmt.Errorf("missing managed proxy child command line")
	}
	cmd := childproc.Command(args[0], args[2:]...)
	childproc.SetAttributes(cmd, syscall.SysProcAttr{CmdLine: args[1], HideWindow: true})
	return cmd, nil
}

func runRelayCommand(cmd *exec.Cmd) error {
	return cmd.Run()
}
