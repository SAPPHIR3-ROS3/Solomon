package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"runtime"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/daemon/release"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/updater"
)

func runUpgradeCLI() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	// Explicit upgrades install published binaries even when a development
	// build has the same or newer sources.
	status, err := release.Check(ctx, true)
	if err != nil {
		return err
	}
	if !status.Offered() {
		fmt.Fprintf(os.Stdout, "Solomon is up to date (%s)\n", status.Current)
		helper, err := release.CheckHelper(ctx)
		if err != nil || !helper.Offered() {
			return err
		}
		fmt.Fprintf(os.Stdout, "Installing solomonh helper %s...\n", helper.Label)
		return release.UpgradeHelper(ctx, os.Stdout)
	}
	return installRelease(ctx, status.Latest)
}

func installRelease(ctx context.Context, tag string) error {
	fmt.Fprintf(os.Stdout, "Installing %s...\n", tag)
	err := release.Upgrade(ctx, os.Stdout)
	if errors.Is(err, updater.ErrRestartScheduled) {
		if runtime.GOOS == "windows" {
			fmt.Fprintln(os.Stdout, "The Solomon daemon is restarting into the new version.")
			return nil
		}
		if err = release.WaitRestart(ctx, tag); err == nil {
			fmt.Fprintf(os.Stdout, "Solomon %s is running.\n", tag)
			return nil
		}
	}
	return fmt.Errorf("%w\n%s", err, updater.InstallFallbackMessage(tag))
}
