//go:build windows || linux || darwin

package server

import (
	"context"
	"fmt"
	"os"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/commands"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/paths"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/vault"
)

// startDaemon asks solomonh to start the daemon from a verified, protected
// copy, the only kind of daemon the vault serves. When solomonh refuses or is
// unavailable (development builds, helper not installed), the daemon starts
// directly, without vault access; the reason goes to the daemon log.
func startDaemon(executable string, args []string, logFile *os.File, logPath string) (startedDaemon, error) {
	if !vault.Installed() {
		return startDirect(executable, args, logFile)
	}
	startVaultService(context.Background())
	dir, _ := os.Getwd()
	daemon, err := launchThroughHelper(executable, args, dir, logPath)
	if err == nil {
		return daemon, nil
	}
	fmt.Fprintf(logFile, "solomonh did not start the daemon (%v); starting it directly without vault access\n", err)
	return startDirect(executable, args, logFile)
}

func launchThroughHelper(executable string, args []string, dir, logPath string) (startedDaemon, error) {
	pid, err := vault.Launcher().Launch(context.Background(), vault.Launch{
		Executable: executable, Version: commands.LocalVersionString(),
		Args: args, Env: os.Environ(), Dir: dir, Log: logPath, Umask: umask(),
	})
	if err != nil {
		return startedDaemon{}, err
	}
	return watchLaunched(pid)
}

// startVaultDaemon starts the daemon only through solomonh: a daemon without
// vault access is of no use to who asks for one. It runs in the Solomon home,
// so it does not keep the caller's directory in use.
func startVaultDaemon(executable string, args []string, _ *os.File, logPath string) (startedDaemon, error) {
	home, err := paths.SolomonHome()
	if err != nil {
		return startedDaemon{}, err
	}
	return launchThroughHelper(executable, args, home, logPath)
}

// EnsureVaultDaemon starts the daemon when it is off and solomonh is installed.
// Commands that run on their own (exec, acp) call it, because only the daemon
// reads the vault. It prints nothing: their output is read by programs.
func EnsureVaultDaemon(ctx context.Context) error {
	if !paths.IsDefaultHome() {
		return nil // Such a home does not use the vault.
	}
	return ensureDaemon(ctx, vaultServed, startVaultDaemon)
}

func vaultServed(ctx context.Context) bool {
	conn, err := vault.Default().Dial(ctx)
	if err != nil {
		return false
	}
	_ = conn.Close()
	return true
}
