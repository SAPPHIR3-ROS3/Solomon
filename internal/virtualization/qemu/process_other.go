//go:build !linux

package qemu

import (
	"context"
	"errors"
	"net"
)

var errUnsupported = errors.New("the qemu engine is available only on Linux")

func Supported() error { return errUnsupported }

func Accelerated() bool { return false }

func running() ([]Process, error) { return nil, nil }

func (p Process) alive() bool { return false }

func (p Process) Serial() string { return "" }

func (p Process) socketPaths() []string { return nil }

func peerPID(net.Conn) (int, error) { return 0, errUnsupported }

type processHandle struct{}

func openProcess(int) (processHandle, error) { return processHandle{}, errUnsupported }

func (processHandle) close() {}

func (processHandle) terminate() error { return errUnsupported }

func (processHandle) wait(context.Context) error { return errUnsupported }
