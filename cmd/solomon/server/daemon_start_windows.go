package server

import (
	"fmt"

	"golang.org/x/sys/windows"
)

func umask() int { return 0 }

func watchLaunched(pid int) (startedDaemon, error) {
	process, err := windows.OpenProcess(windows.SYNCHRONIZE|windows.PROCESS_TERMINATE, false, uint32(pid))
	if err != nil {
		return startedDaemon{}, err
	}
	exited := make(chan error, 1)
	go func() {
		defer windows.CloseHandle(process)
		_, _ = windows.WaitForSingleObject(process, windows.INFINITE)
		var code uint32
		_ = windows.GetExitCodeProcess(process, &code)
		exited <- fmt.Errorf("exit status %d", code)
	}()
	return startedDaemon{pid: pid, exited: exited, kill: func() { _ = windows.TerminateProcess(process, 1) }}, nil
}
