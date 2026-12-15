package server

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"strconv"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/sourcebuild"
)

const rebuildUsage = "usage: solomon server rebuild [directory] [--now] [--follow] | rebuild status | rebuild logs [interactive] | rebuild history [count]"

// rebuild compiles and installs Solomon from a source checkout, then restarts
// the daemon and clients. It is safe to run from a Solomon terminal: the
// daemon starts a detached coordinator that survives the restart.
func rebuild(args []string) error {
	if len(args) > 0 {
		switch args[0] {
		case "status":
			if len(args) != 1 {
				return errors.New(rebuildUsage)
			}
			status, err := sourcebuild.LoadStatus()
			if err != nil {
				return err
			}
			sourcebuild.WriteStatus(os.Stdout, status)
			return nil
		case "logs":
			interactive := len(args) == 2 && args[1] == "interactive"
			if len(args) > 2 || (len(args) == 2 && !interactive) {
				return errors.New(rebuildUsage)
			}
			if !interactive {
				status, err := sourcebuild.LoadStatus()
				if err != nil {
					return err
				}
				if status.Log == "" {
					return errors.New("no source rebuild recorded yet")
				}
				return printTail(status.Log)
			}
			return followRebuild()
		case "history":
			count := 20
			if len(args) == 2 {
				parsed, err := strconv.Atoi(args[1])
				if err != nil || parsed <= 0 {
					return errors.New(rebuildUsage)
				}
				count = parsed
			} else if len(args) > 2 {
				return errors.New(rebuildUsage)
			}
			entries, err := sourcebuild.LoadHistory(count)
			if err != nil {
				return err
			}
			sourcebuild.WriteHistory(os.Stdout, entries)
			return nil
		}
	}
	options, follow := sourcebuild.Options{WaitIdle: true, Trigger: "cli"}, false
	for _, arg := range args {
		switch arg {
		case "--now":
			options.WaitIdle = false
		case "--follow", "-f":
			follow = true
		default:
			if (len(arg) > 0 && arg[0] == '-') || options.Root != "" {
				return errors.New(rebuildUsage)
			}
			options.Root = arg
		}
	}
	if options.Root == "" {
		if working, err := os.Getwd(); err == nil {
			if root, err := sourcebuild.FindRoot(working); err == nil {
				options.Root = root
			}
		}
	}
	status, err := sourcebuild.Start(context.Background(), options)
	if errors.Is(err, sourcebuild.ErrRunning) {
		fmt.Println("A source rebuild is already running.")
		sourcebuild.WriteStatus(os.Stdout, status)
		return nil
	}
	if err != nil {
		return err
	}
	fmt.Printf("Rebuild %s started from %s\n", status.ID, status.Root)
	if options.WaitIdle {
		fmt.Println("The restart waits for running chats to finish (use --now to skip).")
	}
	fmt.Printf("log: %s\n", status.Log)
	if !follow {
		fmt.Println("Follow with: solomon server rebuild logs interactive")
		return nil
	}
	if os.Getenv("SOLOMON_TERMINAL_ID") != "" {
		fmt.Println("This Solomon terminal closes when Solomon restarts; the rebuild continues.")
	}
	return followRebuild()
}

func followRebuild() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	status, err := sourcebuild.Follow(ctx, os.Stdout, 0)
	if err != nil {
		return err
	}
	if status.Active() {
		return nil
	}
	fmt.Println()
	sourcebuild.WriteStatus(os.Stdout, status)
	if status.Phase == sourcebuild.PhaseFailed {
		return errors.New("source rebuild failed")
	}
	return nil
}
