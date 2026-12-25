//go:build !windows

package isolation

import (
	"os/exec"
	"syscall"
)

func OwnTree(cmd *exec.Cmd) (func(), error) {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.Setpgid = true
	kill := func() {
		if cmd.Process != nil {
			_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		}
	}
	stop := cmd.Cancel
	cmd.Cancel = func() error {
		err := stop()
		kill()
		return err
	}
	return kill, nil
}
