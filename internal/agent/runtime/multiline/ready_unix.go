//go:build !windows

package multiline

import (
	"time"

	"golang.org/x/sys/unix"
)

// InputReady reports whether fd has input to read within d.
func InputReady(fd int, d time.Duration) bool {
	if fd < 0 {
		return false
	}
	var fds unix.FdSet
	fds.Bits[fd/64] |= 1 << (uint(fd) % 64)
	tv := unix.NsecToTimeval(d.Nanoseconds())
	n, err := unix.Select(fd+1, &fds, nil, nil, &tv)
	return err == nil && n > 0
}
