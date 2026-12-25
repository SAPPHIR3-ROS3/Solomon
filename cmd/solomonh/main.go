package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"strconv"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/cmd/solomonh/agentpermissions"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/cmd/solomonh/install"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/cmd/solomonh/service"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/vault"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/vault/proxyca"
	"golang.org/x/term"
)

var (
	version  = "dev"
	revision = "1"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 1 && args[0] == "version" {
		fmt.Printf("solomonh %s r%s\n", version, revision)
		return nil
	}
	if !agentpermissions.IsAdministrator() {
		return fmt.Errorf("solomonh requires an elevated administrator session")
	}
	if len(args) == 1 && args[0] == "daemon-exec" {
		return service.ExecDaemon()
	}
	if len(args) == 1 && args[0] == service.RunCommand {
		return service.Run(context.Background())
	}
	if len(args) == 1 && args[0] == service.InstallCommand {
		installed, err := installedCopy()
		if err != nil {
			return err
		}
		return service.Install(installed)
	}
	if len(args) == 1 && args[0] == "uninstall" {
		return service.Uninstall()
	}
	if len(args) == 3 && args[0] == "vault" && args[1] == "authorize" {
		// Elevated by Solomon (UAC, sudo, system dialog): lets the user
		// change its master password for a short time.
		return vault.Default().Authorize(context.Background(), args[2])
	}
	if len(args) == 2 && args[0] == "proxy-ca" && args[1] == "remove" {
		// Removes every user's proxy root from LocalMachine\Root, for
		// uninstall. A daemon asking again installs a new one.
		return proxyca.Store{}.Prune("", nil)
	}
	if len(args) == 2 && args[0] == "services" && args[1] == "restart" {
		installed, err := installedCopy()
		if err != nil {
			return err
		}
		return service.Restart(installed)
	}
	if len(args) < 3 || len(args) > 5 || args[0] != "permission" || (args[1] != "files" && args[1] != "web" && args[1] != "usage" && args[1] != "backend") {
		// Installers look for the install command in the binary. A constant that is
		// only compared may be split into machine instructions; this text is not.
		return errors.New("usage: solomonh permission <files|web|usage|backend> <level> [default|maximum]\n       solomonh " + service.InstallCommand)
	}
	installed, err := installedCopy()
	if err != nil {
		return err
	}
	current, err := agentpermissions.Read()
	if err != nil {
		return err
	}
	changeDefault := false
	if len(args) >= 4 {
		switch args[3] {
		case "default":
			changeDefault = true
		case "maximum":
		default:
			return fmt.Errorf("unknown permission target %q", args[3])
		}
	}
	next, err := current.WithPermission(args[1], args[2], changeDefault)
	if err != nil || next == current {
		return err
	}
	if len(args) == 5 {
		if args[4] != current.Digest() {
			return fmt.Errorf("Agent Permissions changed; review and confirm the new values")
		}
	} else {
		if !term.IsTerminal(int(os.Stdin.Fd())) {
			return fmt.Errorf("an interactive administrator terminal is required")
		}
		fmt.Fprintf(os.Stderr, "%s\nType %s to approve: ", current.ChangeSummary(args[1], next), strconv.Quote("approve"))
		input := bufio.NewScanner(os.Stdin)
		if !input.Scan() || input.Text() != "approve" {
			return fmt.Errorf("permission change cancelled")
		}
	}
	if version != agentpermissions.LocalTestHelperVersion || !agentpermissions.IsLocalTestHelper(installed) {
		if err := install.VerifyRunning(context.Background(), version); err != nil {
			return fmt.Errorf("permission change requires online release verification: %w", err)
		}
	}
	return agentpermissions.CommitPermission(current.Digest(), args[1], args[2], changeDefault)
}

func installedCopy() (string, error) {
	installed, err := agentpermissions.InstalledHelper()
	if err != nil {
		return "", err
	}
	executable, err := os.Executable()
	if err != nil {
		return "", err
	}
	info, err := os.Stat(executable)
	if err != nil {
		return "", err
	}
	trusted, err := os.Stat(installed)
	if err != nil || !os.SameFile(info, trusted) {
		return "", fmt.Errorf("run the installed system copy of solomonh")
	}
	return installed, nil
}
