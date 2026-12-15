package commands

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/sourcebuild"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/updater"
)

const rebuildUsage = "usage: /rebuild [directory] [--now] | /rebuild status | /rebuild history"

// rebuildVisible offers /rebuild to development builds and to anyone who
// already rebuilt from source; release users never need it.
func rebuildVisible(*config.Root) bool {
	if updater.IsDevelopmentVersion(version) {
		return true
	}
	status, err := sourcebuild.LoadStatus()
	return err == nil && status.Root != ""
}

// Rebuild asks the daemon to compile and install Solomon from a source
// checkout and restart it. The current workspace is used when it is a
// Solomon checkout; otherwise the last rebuilt checkout.
func Rebuild(d Deps, parts []string) error {
	ctx := d.Ctx
	if ctx == nil {
		ctx = context.Background()
	}
	args := parts[1:]
	if len(args) == 1 && strings.EqualFold(args[0], "history") {
		entries, err := sourcebuild.LoadHistory(10)
		if err != nil {
			return err
		}
		var table strings.Builder
		sourcebuild.WriteHistory(&table, entries)
		for _, line := range strings.Split(strings.TrimRight(table.String(), "\n"), "\n") {
			PrintSystem(d.Out, line)
		}
		return nil
	}
	if len(args) == 1 && strings.EqualFold(args[0], "status") {
		requestCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		status, err := sourcebuild.RequestStatus(requestCtx)
		if errors.Is(err, sourcebuild.ErrDaemonUnavailable) {
			status, err = sourcebuild.LoadStatus()
		}
		if err != nil {
			return err
		}
		printRebuildStatus(d, status)
		return nil
	}
	directory, waitIdle := "", true
	for _, arg := range args {
		switch {
		case arg == "--now":
			waitIdle = false
		case strings.HasPrefix(arg, "-") || directory != "":
			return errors.New(rebuildUsage)
		default:
			directory = arg
		}
	}
	if directory == "" && d.ProjRoot != "" {
		if root, err := sourcebuild.FindRoot(d.ProjRoot); err == nil {
			directory = root
		}
	}
	requestCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	status, err := sourcebuild.Request(requestCtx, sourcebuild.Options{Root: directory, WaitIdle: waitIdle, Trigger: "slash"})
	if errors.Is(err, sourcebuild.ErrRunning) {
		PrintSystem(d.Out, "A source rebuild is already running.")
		printRebuildStatus(d, status)
		return nil
	}
	if err != nil {
		return err
	}
	PrintSystemf(d.Out, "Rebuild %s: compiling Solomon from %s (make hot-install).", status.ID, status.Root)
	if waitIdle {
		PrintSystem(d.Out, "Solomon restarts after the build, once running chats finish. Use /rebuild --now to skip waiting.")
	} else {
		PrintSystem(d.Out, "Solomon restarts as soon as the build succeeds; running chats are interrupted.")
	}
	PrintSystemf(d.Out, "A failed build leaves this Solomon running. Log: %s · progress: /rebuild status · past rebuilds: /rebuild history", status.Log)
	return nil
}

func printRebuildStatus(d Deps, status sourcebuild.Status) {
	line := fmt.Sprintf("rebuild: %s", status.Phase)
	if status.ID != "" {
		line = fmt.Sprintf("rebuild %s: %s", status.ID, status.Phase)
	}
	if status.Root != "" {
		line += " · " + status.Root
	}
	if revision := status.Revision(); revision != "" {
		line += " · " + revision
	}
	if status.Version != "" && !status.Active() {
		line += " · " + status.Version
	}
	if status.Detail != "" && status.Active() {
		line += " · " + status.Detail
	}
	if !status.FinishedAt.IsZero() && !status.Active() {
		line += " · finished " + status.FinishedAt.Local().Format("2006-01-02 15:04")
	}
	PrintSystem(d.Out, line)
	if status.Error != "" {
		PrintSystemf(d.Out, "error: %s", status.Error)
	}
	if status.Log != "" {
		PrintSystemf(d.Out, "log: %s", status.Log)
	}
}
