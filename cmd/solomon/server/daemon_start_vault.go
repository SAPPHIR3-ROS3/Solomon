//go:build windows || linux || darwin

package server

import (
	"context"
	"fmt"
	"os"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/commands"
	serverruntime "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/server"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/vault"
)

// startDaemon asks solomonh to start the daemon from a verified, protected
// copy, the only kind of daemon the vault serves. When solomonh refuses or is
// unavailable (development builds, helper not installed), the daemon starts
// directly and reaches the vault through a keeper (internal/vault/keeper); the
// reason goes to the daemon and its log.
func startDaemon(executable string, args []string, directory string, logFile *os.File, logPath string) (startedDaemon, error) {
	if !vault.Installed() {
		return startDirect(executable, args, directory, logFile)
	}
	startVaultService(context.Background())
	daemon, err := launchThroughHelper(executable, args, directory, logPath)
	if err == nil {
		return daemon, nil
	}
	fmt.Fprintf(logFile, "solomonh did not start the daemon (%v); starting it directly; a signed release opens the vault for it\n", err)
	_ = os.Setenv(serverruntime.VaultProblemEnv, err.Error())
	return startDirect(executable, args, directory, logFile)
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
