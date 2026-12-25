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
		detached := descendants(cmd.Process.Pid)
		err := stop()
		kill()
		for _, pid := range detached {
			_ = syscall.Kill(pid, syscall.SIGKILL)
		}
		return err
	}
	return kill, nil
}

func StopTree(*exec.Cmd) (func(), error) { return func() {}, nil }

func descendants(root int) []int {
	children := childProcesses()
	found := children[root]
	for i := 0; i < len(found); i++ {
		found = append(found, children[found[i]]...)
	}
	return found
}
