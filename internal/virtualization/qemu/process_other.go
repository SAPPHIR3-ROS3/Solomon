//go:build !linux

package qemu

import (
	"context"
	"errors"
)

var errUnsupported = errors.New("the qemu engine is available only on Linux")

func Supported() error { return errUnsupported }

func Accelerated() bool { return false }

func watchExit(int) (func(context.Context) error, func(), error) {
	return nil, nil, errUnsupported
}
