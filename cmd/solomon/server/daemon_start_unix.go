//go:build linux || darwin

package server

import (
	"errors"
	"syscall"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/processidentity"
)

// umask returns the mode mask of this process, which the daemon keeps.
func umask() int {
	mask := syscall.Umask(0o077)
	syscall.Umask(mask)
	return mask
}

// watchLaunched follows a daemon that is a child of solomonh: only its start
// time tells it from a later process with the same ID.
func watchLaunched(pid int) (startedDaemon, error) {
	identity := processidentity.Read(pid)
	running := func() bool { return identity != "" && processidentity.Read(pid) == identity }
	exited := make(chan error, 1)
	go func() {
		for running() {
			time.Sleep(100 * time.Millisecond)
		}
		exited <- errors.New("the process ended")
	}()
	return startedDaemon{pid: pid, exited: exited, kill: func() {
		if running() {
			_ = syscall.Kill(pid, syscall.SIGKILL)
		}
	}}, nil
}
