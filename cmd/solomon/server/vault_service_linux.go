package server

import (
	"context"
	"fmt"
	"os"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/cmd/solomonh/agentpermissions"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/childproc"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/paths"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/vault"
	"golang.org/x/term"
)

// startVaultService starts the installed vault service on systems where no
// service manager does it at boot. An administrator authorizes it in the
// terminal, once per boot; without a terminal the user reads what to run.
func startVaultService(ctx context.Context) {
	if vault.RunningServiceManager() != vault.Manual || !paths.IsDefaultHome() || vault.ServiceReady(ctx) == nil {
		return
	}
	helper, err := agentpermissions.InstalledHelper()
	if err != nil {
		return
	}
	line, err := agentpermissions.RootCommand(helper, vault.InstallCommand)
	if err != nil || (os.Geteuid() != 0 && !term.IsTerminal(int(os.Stdin.Fd()))) {
		fmt.Fprintf(os.Stderr, "The vault service is not running, so stored keys are unavailable. Run as root: %s\nThen: solomon server restart\n", vault.StartScript)
		return
	}
	fmt.Fprintln(os.Stderr, "Starting the vault service requires administrator authorization, once after each boot.")
	command := childproc.CommandContext(ctx, line[0], line[1:]...)
	command.Stdin, command.Stdout, command.Stderr = os.Stdin, os.Stderr, os.Stderr
	if err := command.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "The vault service did not start (%v): stored keys are unavailable. To try again: solomon server restart\n", err)
	}
}
