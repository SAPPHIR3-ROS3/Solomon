package webbridge

import (
	"fmt"
	"os/exec"
	"syscall"
)

func proxyChildCommand(args []string) (*exec.Cmd, error) {
	if len(args) < 2 {
		return nil, fmt.Errorf("missing managed proxy child command line")
	}
	cmd := exec.Command(args[0], args[2:]...)
	cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: args[1], HideWindow: true}
	return cmd, nil
}

func runRelayCommand(cmd *exec.Cmd) error {
	return cmd.Run()
}
