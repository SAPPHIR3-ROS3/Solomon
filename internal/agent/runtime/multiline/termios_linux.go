//go:build linux || aix || solaris || zos

package multiline

import "golang.org/x/sys/unix"

const getTermios, setTermios = unix.TCGETS, unix.TCSETS
