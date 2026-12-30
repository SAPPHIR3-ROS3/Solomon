//go:build darwin || dragonfly || freebsd || netbsd || openbsd

package secureinput

import "golang.org/x/sys/unix"

const (
	getTermios, setTermios, setTermiosFlush = unix.TIOCGETA, unix.TIOCSETA, unix.TIOCSETAF

	disabledKey = 0xff
)
