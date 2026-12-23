package service

import (
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"strings"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/vault"
)

const (
	unit        = "solomonh.service"
	serviceName = "solomonh"
	runlevel    = "default"
)

// systemdUnit: KillMode=process leaves the daemons of the users running while
// the service restarts.
const systemdUnit = `[Unit]
Description=Solomon secrets vault

[Service]
ExecStart="%s" %s
Restart=on-failure
RestartSec=1
KillMode=process

[Install]
WantedBy=multi-user.target
`

// openrcScript: rc_cgroup_cleanup, which kills whatever the service started,
// stays off for the same reason.
const openrcScript = `#!/sbin/openrc-run
description="Solomon secrets vault"
supervisor=supervise-daemon
command="%s"
command_args="%s"
respawn_delay=1
respawn_max=0
error_log="/var/log/solomonh.log"
rc_cgroup_cleanup="NO"

depend() {
	need localmount
}
`

func definition(installed string) (string, fs.FileMode) {
	switch vault.RunningServiceManager() {
	case vault.Systemd:
		return fmt.Sprintf(systemdUnit, strings.ReplaceAll(installed, "%", "%%"), RunCommand), 0o644
	case vault.OpenRC:
		return fmt.Sprintf(openrcScript, installed, RunCommand), 0o755
	default:
		return fmt.Sprintf(startScript, installed, RunCommand, InstallCommand), 0o755
	}
}

// register enables and starts the service; first tells that it was not
// installed before.
func register(first bool) error {
	switch vault.RunningServiceManager() {
	case vault.Systemd:
		if err := run("systemctl", "daemon-reload"); err != nil {
			return err
		}
		if err := run("systemctl", "enable", unit); err != nil {
			return err
		}
	case vault.OpenRC:
		if err := run("rc-update", "add", serviceName, runlevel); err != nil {
			return err
		}
	default:
		if first {
			explainManual()
		}
	}
	return restart()
}

func restart() error {
	switch vault.RunningServiceManager() {
	case vault.Systemd:
		return run("systemctl", "restart", unit)
	case vault.OpenRC:
		return run("rc-service", serviceName, "restart")
	default:
		return startManually()
	}
}

func unregister() error {
	switch vault.RunningServiceManager() {
	case vault.Systemd:
		if exec.Command("systemctl", "cat", unit).Run() != nil {
			return nil
		}
		return run("systemctl", "disable", "--now", unit)
	case vault.OpenRC:
		if _, err := os.Lstat(vault.ServiceDefinition()); err != nil {
			return nil
		}
		if err := run("rc-service", "--ifstarted", serviceName, "stop"); err != nil {
			return err
		}
		return run("rc-update", "delete", serviceName, runlevel)
	default:
		return stopManually()
	}
}
