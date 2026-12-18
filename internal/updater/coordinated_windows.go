package updater

import (
	"os/exec"
	"syscall"

	"golang.org/x/sys/windows"
)

func configureCoordinator(command *exec.Cmd) {
	command.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NEW_PROCESS_GROUP | windows.DETACHED_PROCESS | windows.CREATE_BREAKAWAY_FROM_JOB}
}
