package service

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/cmd/solomonh/agentpermissions"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/vault"
)

// Without a known service manager solomonh starts its own service: Solomon
// asks an administrator for it, or the system runs vault.StartScript at boot.

const startScript = `#!/bin/sh
# Starts the Solomon secrets vault. Run it as root at boot, after the file
# systems are mounted. A service manager of its own can run this instead, in the
# foreground: "%[1]s" %[2]s
exec "%[1]s" %[3]s
`

const manualLog = "/var/log/solomonh.log"

// stopTimeout bounds the wait for a service that is asked to end.
const stopTimeout = 5 * time.Second

func startManually() error {
	installed, err := agentpermissions.InstalledHelper()
	if err != nil {
		return err
	}
	if err := stopManually(); err != nil {
		return err
	}
	log, err := os.OpenFile(manualLog, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer log.Close()
	command := exec.Command(installed, RunCommand)
	command.Dir = "/"
	command.Env = []string{"PATH=/usr/bin:/bin:/usr/sbin:/sbin"}
	command.Stdout, command.Stderr = log, log
	// Its own session: closing the terminal that started it does not end it.
	command.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := command.Start(); err != nil {
		return err
	}
	return command.Process.Release()
}

// stopManually ends the running service; the daemons of the users stay.
func stopManually() error {
	pids, err := servicePIDs()
	if err != nil {
		return err
	}
	for _, pid := range pids {
		_ = syscall.Kill(pid, syscall.SIGTERM)
	}
	for deadline := time.Now().Add(stopTimeout); len(pids) > 0; time.Sleep(50 * time.Millisecond) {
		if pids, err = servicePIDs(); err != nil {
			return err
		}
		if time.Now().After(deadline) {
			for _, pid := range pids {
				_ = syscall.Kill(pid, syscall.SIGKILL)
			}
			return nil
		}
	}
	return nil
}

// servicePIDs finds the processes that run RunCommand from the installed
// helper, or from a file it has since replaced.
func servicePIDs() ([]int, error) {
	installed, err := agentpermissions.InstalledHelper()
	if err != nil {
		return nil, err
	}
	directories, err := filepath.Glob("/proc/[0-9]*")
	if err != nil {
		return nil, err
	}
	var pids []int
	for _, directory := range directories {
		image, err := os.Readlink(filepath.Join(directory, "exe"))
		if err != nil || strings.TrimSuffix(image, " (deleted)") != installed {
			continue
		}
		data, err := os.ReadFile(filepath.Join(directory, "cmdline"))
		if arguments := bytes.Split(data, []byte{0}); err != nil || len(arguments) < 2 || string(arguments[1]) != RunCommand {
			continue
		}
		pid, err := strconv.Atoi(filepath.Base(directory))
		if err != nil {
			return nil, errors.New("unexpected process list")
		}
		pids = append(pids, pid)
	}
	return pids, nil
}

// explainManual tells once how to start the service without being asked.
func explainManual() {
	fmt.Fprintln(os.Stderr, "Neither systemd nor OpenRC runs here: Solomon starts the vault service itself and asks for the administrator password once after each boot.")
	if info, err := os.Stat("/run/WSL"); err == nil && info.IsDir() {
		fmt.Fprintf(os.Stderr, "To start it without a password (Windows 11), add to the [boot] section of /etc/wsl.conf: command=%s\nOr add systemd=true there, if this distribution has systemd. Then run: wsl --shutdown\n", vault.StartScript)
		return
	}
	fmt.Fprintf(os.Stderr, "To start it without a password, run this as root at boot: %s\n", vault.StartScript)
}
