package main

import (
	"context"
	"fmt"
	"os"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/commands"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/daemon/release"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/updater"
)

func runNightlyCLI(args []string) error {
	ctx := context.Background()
	if len(args) == 0 {
		channel, err := release.Channel(ctx)
		if err != nil {
			return err
		}
		fmt.Fprintf(os.Stdout, "Update channel: %s\n", channel)
		return nil
	}
	enabled, ok := commands.ParseSwitch(args[0])
	if !ok || len(args) > 1 {
		return fmt.Errorf("usage: solomon nightly [on|off]")
	}
	channel := commands.NightlyChannel(enabled)
	if err := release.SetChannel(ctx, channel); err != nil {
		return err
	}
	fmt.Fprintf(os.Stdout, "Update channel: %s\n", channel)
	if !enabled {
		fmt.Fprintln(os.Stdout, commands.NightlyOffMessage)
		return nil
	}
	status, err := release.Check(ctx, true)
	if err != nil {
		return err
	}
	if !status.Offered() || !updater.IsNightlyTag(status.Latest) {
		fmt.Fprintln(os.Stdout, commands.NightlyNoneMessage)
		return nil
	}
	return installRelease(ctx, status.Latest)
}
