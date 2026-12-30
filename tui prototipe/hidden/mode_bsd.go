//go:build darwin || dragonfly || freebsd || netbsd || openbsd

package hidden

import "golang.org/x/sys/unix"

const (
	getMode, setModeFlush = unix.TIOCGETA, unix.TIOCSETAF

	disabledKey = 0xff
)
