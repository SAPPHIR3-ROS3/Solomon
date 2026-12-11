package main

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"strconv"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agentpermissions"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/updater"
	"golang.org/x/term"
)

var version = "dev"

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if !agentpermissions.IsAdministrator() {
		return fmt.Errorf("solomonh requires an elevated administrator session")
	}
	if len(args) < 3 || len(args) > 5 || args[0] != "permission" || (args[1] != "files" && args[1] != "web" && args[1] != "usage" && args[1] != "backend") {
		return fmt.Errorf("usage: solomonh permission <files|web|usage|backend> <level> [default|maximum]")
	}
	installed, err := agentpermissions.InstalledHelper()
	if err != nil {
		return err
	}
	executable, err := os.Executable()
	if err != nil {
		return err
	}
	info, err := os.Stat(executable)
	if err != nil {
		return err
	}
	trusted, err := os.Stat(installed)
	if err != nil || !os.SameFile(info, trusted) {
		return fmt.Errorf("run the installed system copy of solomonh")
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
		if err := updater.VerifyCurrentSignedHelper(context.Background(), version); err != nil {
			return fmt.Errorf("permission change requires online release verification: %w", err)
		}
	}
	return agentpermissions.CommitPermission(current.Digest(), args[1], args[2], changeDefault)
}
