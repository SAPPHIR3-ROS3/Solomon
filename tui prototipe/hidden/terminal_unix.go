//go:build !windows

package hidden

import (
	"fmt"
	"os"

	"golang.org/x/sys/unix"
)

func hide(terminal *os.File) (func(), error) {
	fd := int(terminal.Fd())
	saved, err := unix.IoctlGetTermios(fd, getMode)
	if err != nil {
		return nil, fmt.Errorf("secret input needs a terminal: %w", err)
	}
	mode := *saved
	mode.Iflag |= unix.ICRNL
	mode.Iflag &^= unix.INLCR | unix.IGNCR
	mode.Lflag |= unix.ICANON
	mode.Lflag &^= unix.ECHO | unix.ECHONL | unix.ISIG
	mode.Cc[unix.VEOF] = disabledKey
	mode.Cc[unix.VEOL] = interruptKey
	if err := unix.IoctlSetTermios(fd, setModeFlush, &mode); err != nil {
		return nil, fmt.Errorf("hide terminal input: %w", err)
	}
	return func() { _ = unix.IoctlSetTermios(fd, setModeFlush, saved) }, nil
}
