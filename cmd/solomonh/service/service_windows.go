package service

import (
	"context"
	"errors"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/cmd/solomonh/wfp"
)

// Commands of solomonh that run and install the service. The vault shares the
// service of the network filter.
const (
	RunCommand     = "wfp-service"
	InstallCommand = "wfp-install"
)

// Run serves until the service manager stops it.
func Run(ctx context.Context) error { return wfp.RunService(ctx) }

// Install registers and starts the service of the installed helper.
func Install(installed string) error { return wfp.Install(installed) }

// Restart restarts the service.
func Restart(installed string) error { return wfp.Restart(installed) }

// Ready reports whether the service of the installed helper answers.
func Ready(installed string) error { return wfp.Ready(installed) }

// Uninstall is not offered on Windows.
func Uninstall() error { return errors.New("uninstall is not available on Windows") }

// ExecDaemon belongs to the other systems.
func ExecDaemon() error { return errors.New("daemon-exec is not used on Windows") }
