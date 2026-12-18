//go:build darwin || dragonfly || freebsd || netbsd || openbsd || linux || aix || solaris || zos

package multiline

import (
	"os"

	"golang.org/x/sys/unix"
	"golang.org/x/term"
)

func EnsureCookedTTY() { EnsureCookedFD(int(os.Stdin.Fd())) }

func EnsureCookedFD(fd int) {
	if !term.IsTerminal(fd) {
		return
	}
	t, err := unix.IoctlGetTermios(fd, getTermios)
	if err != nil {
		return
	}
	t.Iflag |= unix.ICRNL | unix.IXON | unix.BRKINT
	t.Oflag |= unix.OPOST | unix.ONLCR
	t.Lflag |= unix.ECHO | unix.ICANON | unix.ISIG | unix.IEXTEN
	t.Cflag |= unix.CS8
	t.Cc[unix.VMIN] = 1
	t.Cc[unix.VTIME] = 0
	_ = unix.IoctlSetTermios(fd, setTermios, t)
}

func EnterRawStdin() (restore func(), err error) {
	return enterMode(int(os.Stdin.Fd()), func(t *unix.Termios) {
		t.Iflag &^= unix.IGNBRK | unix.BRKINT | unix.PARMRK | unix.ISTRIP | unix.INLCR | unix.IGNCR | unix.ICRNL | unix.IXON
		t.Lflag &^= unix.ECHO | unix.ECHONL | unix.ICANON | unix.ISIG | unix.IEXTEN
		t.Cflag &^= unix.CSIZE | unix.PARENB
		t.Cflag |= unix.CS8
	})
}

func EnterCbreakFD(fd int) (restore func(), err error) {
	return enterMode(fd, func(t *unix.Termios) { t.Lflag &^= unix.ECHO | unix.ECHONL | unix.ICANON })
}

func enterMode(fd int, change func(*unix.Termios)) (func(), error) {
	if !term.IsTerminal(fd) {
		return func() {}, nil
	}
	cur, err := unix.IoctlGetTermios(fd, getTermios)
	if err != nil {
		return func() {}, err
	}
	saved, next := *cur, *cur
	change(&next)
	next.Cc[unix.VMIN] = 1
	next.Cc[unix.VTIME] = 0
	if err := unix.IoctlSetTermios(fd, setTermios, &next); err != nil {
		return func() {}, err
	}
	return func() { _ = unix.IoctlSetTermios(fd, setTermios, &saved) }, nil
}

func FlushStdin() {
	fd := int(os.Stdin.Fd())
	if !term.IsTerminal(fd) {
		return
	}
	cur, err := unix.IoctlGetTermios(fd, getTermios)
	if err != nil {
		return
	}
	saved, flush := *cur, *cur
	flush.Lflag &^= unix.ICANON | unix.ISIG
	flush.Cc[unix.VMIN] = 0
	flush.Cc[unix.VTIME] = 0
	if err := unix.IoctlSetTermios(fd, setTermios, &flush); err != nil {
		return
	}
	buf := make([]byte, 256)
	for {
		if n, err := unix.Read(fd, buf); n == 0 || err != nil {
			break
		}
	}
	_ = unix.IoctlSetTermios(fd, setTermios, &saved)
}
