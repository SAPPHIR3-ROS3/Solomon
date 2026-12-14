package webbridge

import (
	"os/exec"
	"runtime"
	"syscall"
)

func proxyChildCommand(args []string) (*exec.Cmd, error) {
	return exec.Command(args[0], args[1:]...), nil
}

func runRelayCommand(cmd *exec.Cmd) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	cmd.SysProcAttr = &syscall.SysProcAttr{Pdeathsig: syscall.SIGKILL}
	return cmd.Run()
}
