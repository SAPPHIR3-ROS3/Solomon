//go:build linux || darwin

// Package service runs solomonh as a system service and installs it: the
// Windows service of the network filter, a systemd unit or OpenRC script, a
// process started on request, a launchd daemon.
package service

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/cmd/solomonh/agentpermissions"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/cmd/solomonh/vaultsvc"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/vault"
)

// Commands of solomonh that run and install the service.
const (
	RunCommand     = "vault-service"
	InstallCommand = vault.InstallCommand
)

const readyTimeout = 30 * time.Second

// ExecDaemon turns this process into a daemon; see vaultsvc.
func ExecDaemon() error { return vaultsvc.ExecDaemon() }

// Run serves the vault until the service manager stops it.
func Run(ctx context.Context) error {
	ctx, stop := signal.NotifyContext(ctx, syscall.SIGTERM, os.Interrupt)
	defer stop()
	executable, err := os.Executable()
	if err != nil {
		return err
	}
	// Service managers set no HOME, and a download reads the network choices of
	// the Solomon home. The service has its own, which only root can write;
	// daemons get the environment of their user.
	if err := os.Setenv("SOLOMON_HOME", filepath.Dir(executable)); err != nil {
		return err
	}
	launcher, err := vaultsvc.NewLauncher(agentpermissions.IsLocalTestHelper(executable))
	if err != nil {
		return err
	}
	if err := vaultsvc.Serve(ctx, vaultsvc.NewService(), launcher); !errors.Is(err, context.Canceled) {
		return err
	}
	return nil
}

// Install registers and starts the service of the installed helper.
func Install(installed string) error {
	_, statErr := os.Lstat(vault.ServiceDefinition())
	content, mode := definition(installed)
	if err := writeDefinition(vault.ServiceDefinition(), content, mode); err != nil {
		return err
	}
	if err := register(errors.Is(statErr, fs.ErrNotExist)); err != nil {
		return err
	}
	return waitReady(installed)
}

// Restart restarts the service, if installed.
func Restart(installed string) error {
	if _, err := os.Lstat(vault.ServiceDefinition()); errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err := restart(); err != nil {
		return err
	}
	return waitReady(installed)
}

// Uninstall stops the service and removes solomonh, its daemon copies and the
// Agent Permissions. The vaults stay in the Solomon homes.
func Uninstall() error {
	err := unregister()
	installed, pathErr := agentpermissions.InstalledHelper()
	if pathErr != nil {
		return errors.Join(err, pathErr)
	}
	paths := []string{
		filepath.Dir(vault.SocketPath), agentpermissions.StoreDirectory(),
		filepath.Join(filepath.Dir(installed), vaultsvc.DaemonDirectory), installed + ".test-sha256", installed,
	}
	for _, path := range append(paths, vault.ServiceDefinitions()...) {
		err = errors.Join(err, os.RemoveAll(path))
	}
	return err
}

// Ready reports whether the service answers.
func Ready(string) error {
	return vault.ServiceReady(context.Background())
}

func waitReady(installed string) error {
	deadline := time.Now().Add(readyTimeout)
	for {
		err := Ready(installed)
		if err == nil {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("the solomonh service is not ready: %w", err)
		}
		time.Sleep(200 * time.Millisecond)
	}
}

func writeDefinition(path, content string, mode fs.FileMode) error {
	stage, err := os.CreateTemp(filepath.Dir(path), ".solomonh-*")
	if err != nil {
		return err
	}
	defer os.Remove(stage.Name())
	_, err = stage.WriteString(content)
	if err := errors.Join(err, stage.Chmod(mode), stage.Close()); err != nil {
		return err
	}
	return os.Rename(stage.Name(), path)
}

func run(name string, args ...string) error {
	output, err := exec.Command(name, args...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("%s %s: %w: %s", name, strings.Join(args, " "), err, strings.TrimSpace(string(output)))
	}
	return nil
}
