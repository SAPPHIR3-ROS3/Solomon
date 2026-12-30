//go:build !windows

package secureinput

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"

	"golang.org/x/sys/unix"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/runtime/multiline"
)

func openTerminal() (*os.File, error) {
	fd, err := unix.Open("/dev/tty", unix.O_RDWR|unix.O_NOCTTY|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, ErrNoTerminal
	}
	return os.NewFile(uintptr(fd), "/dev/tty"), nil
}

func IsHidden(fd int) bool {
	mode, err := unix.IoctlGetTermios(fd, getTermios)
	return err == nil && mode.Lflag&unix.ICANON != 0 && mode.Lflag&unix.ECHO == 0
}

func Hide(fd int) (restore func(), err error) { return hide(fd, setTermios) }

func hide(fd int, set uint) (restore func(), err error) {
	saved, err := unix.IoctlGetTermios(fd, getTermios)
	if err != nil {
		return nil, ErrNoTerminal
	}
	hidden := *saved
	hidden.Iflag |= unix.ICRNL
	hidden.Iflag &^= unix.INLCR | unix.IGNCR
	hidden.Lflag |= unix.ICANON | unix.IEXTEN
	hidden.Lflag &^= unix.ECHO | unix.ECHONL | unix.ISIG
	hidden.Cc[unix.VEOF] = disabledKey
	hidden.Cc[unix.VEOL] = interruptKey
	hidden.Cc[unix.VEOL2] = endOfInputKey
	if err := unix.IoctlSetTermios(fd, set, &hidden); err != nil {
		return nil, fmt.Errorf("hide terminal input: %w", err)
	}
	return func() { _ = unix.IoctlSetTermios(fd, setTermiosFlush, saved) }, nil
}

func readHidden(ctx context.Context, terminal *os.File, prompt string, buffer []byte) (int, error) {
	fd := int(terminal.Fd())
	restore, err := hide(fd, setTermiosFlush)
	if err != nil {
		return 0, err
	}
	defer func() {
		restore()
		_, _ = io.WriteString(terminal, "\r\n")
	}()
	if _, err := io.WriteString(terminal, prompt); err != nil {
		return 0, err
	}
	length := 0
	for {
		if ctx.Err() != nil {
			return 0, context.Cause(ctx)
		}
		if !multiline.InputReady(fd, pollInterval) {
			continue
		}
		n, err := unix.Read(fd, buffer[length:])
		if errors.Is(err, unix.EINTR) || errors.Is(err, unix.EAGAIN) {
			continue
		}
		if err != nil {
			return 0, fmt.Errorf("read secret: %w", err)
		}
		if n == 0 {
			return 0, ErrCancelled
		}
		length += n
		last := buffer[length-1]
		switch {
		case last == interruptKey || last == endOfInputKey:
			return 0, ErrCancelled
		case length == len(buffer):
			return 0, ErrTooLong
		case last == '\n':
			return length - 1, nil
		}
	}
}
