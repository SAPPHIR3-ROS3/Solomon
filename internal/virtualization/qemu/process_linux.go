package qemu

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"time"

	"golang.org/x/sys/unix"
)

func Supported() error {
	if runtime.GOARCH != "amd64" {
		return fmt.Errorf("the qemu engine needs an x86-64 host")
	}
	for _, binary := range []string{System, Image} {
		if _, err := exec.LookPath(binary); err != nil {
			return fmt.Errorf("%s is not installed or not in PATH", binary)
		}
	}
	return nil
}

func Accelerated() bool {
	return unix.Access("/dev/kvm", unix.R_OK|unix.W_OK) == nil
}

func watchExit(pid int) (func(context.Context) error, func(), error) {
	fd, err := unix.PidfdOpen(pid, 0)
	if err != nil {
		return nil, nil, os.NewSyscallError("pidfd_open", err)
	}
	wait := func(ctx context.Context) error {
		timeout := -1
		if deadline, ok := ctx.Deadline(); ok {
			timeout = max(0, int(time.Until(deadline).Milliseconds()))
		}
		for {
			ready, err := unix.Poll([]unix.PollFd{{Fd: int32(fd), Events: unix.POLLIN}}, timeout)
			if errors.Is(err, unix.EINTR) {
				continue
			}
			if err == nil && ready == 0 {
				return context.DeadlineExceeded
			}
			return err
		}
	}
	return wait, func() { _ = unix.Close(fd) }, nil
}
