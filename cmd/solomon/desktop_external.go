//go:build !desktop

package main

import (
	"context"
	"fmt"
	"os"

	"solomon/internal/agent/commands"
	"solomon/internal/childproc"
	"solomon/internal/logging"
	"solomon/internal/updater"
)

func prepareDesktop() (string, error) {
	logging.LogInit(logging.INFO_LOG_LEVEL)
	cli, err := os.Executable()
	if err != nil {
		return "", err
	}
	return updater.EnsureDesktop(context.Background(), commands.LocalVersionString(), cli, os.Stdout)
}

func launchDesktopWindow() error {
	path, err := prepareDesktop()
	if err != nil {
		return err
	}
	cmd := childproc.Command(path)
	configureDesktopProcess(cmd)
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start Solomon Desktop: %w", err)
	}
	return cmd.Process.Release()
}
