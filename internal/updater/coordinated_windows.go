package updater

import (
	"errors"
	"os/exec"
	"syscall"

	"golang.org/x/sys/windows"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/childproc"
)

func configureCoordinator(command *exec.Cmd) {
	childproc.SetAttributes(command, syscall.SysProcAttr{CreationFlags: windows.CREATE_NEW_PROCESS_GROUP | windows.DETACHED_PROCESS | windows.CREATE_BREAKAWAY_FROM_JOB})
}

// retryWithoutBreakaway handles callers inside a job object that forbids
// breakaway (IDE terminals, agent harnesses, CI runners): CreateProcess then
// fails with ERROR_ACCESS_DENIED. The coordinator still runs, only inside
// the caller's job.
func retryWithoutBreakaway(command *exec.Cmd, err error) bool {
	if !errors.Is(err, windows.ERROR_ACCESS_DENIED) || command.SysProcAttr == nil ||
		command.SysProcAttr.CreationFlags&windows.CREATE_BREAKAWAY_FROM_JOB == 0 {
		return false
	}
	command.SysProcAttr.CreationFlags &^= windows.CREATE_BREAKAWAY_FROM_JOB
	return true
}
