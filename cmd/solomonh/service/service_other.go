//go:build !windows && !linux && !darwin

package service

import (
	"context"
	"errors"
)

const (
	RunCommand     = "service"
	InstallCommand = "service-install"
)

var errPlatform = errors.New("solomonh has no service on this system")

func Run(context.Context) error { return errPlatform }
func Install(string) error      { return errPlatform }
func Restart(string) error      { return nil }
func Ready(string) error        { return nil }
func Uninstall() error          { return errPlatform }
func ExecDaemon() error         { return errPlatform }
