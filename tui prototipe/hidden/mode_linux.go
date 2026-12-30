package hidden

import "golang.org/x/sys/unix"

const (
	getMode, setModeFlush = unix.TCGETS, unix.TCSETSF

	disabledKey = 0
)
