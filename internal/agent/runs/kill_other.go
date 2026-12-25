//go:build !windows

package runs

import "syscall"

func killTree(pid int) { _ = syscall.Kill(-pid, syscall.SIGKILL) }
