package main

import (
	"context"
	"fmt"
	"os"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/cmd/solomon/debug"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/memory/console"
	"golang.org/x/term"
)

func runStandaloneCommand(args []string) bool {
	if len(args) < 2 {
		return false
	}
	var err error
	switch args[1] {
	case "support":
		err = runSupport(args[2:], os.Stdin, os.Stdout)
	case "vault":
		err = runVault(args[2:], os.Stdout)
	case "debug":
		err = debug.Run(context.Background(), args[2:], os.Stdout)
	case "memory":
		err = console.Run(context.Background(), args[2:], os.Stdout, term.IsTerminal(int(os.Stdin.Fd())))
	case "storage":
		err = runStorage(args[2:])
	default:
		return false
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	return true
}

func runStorage(args []string) error {
	if len(args) == 1 {
		switch args[0] {
		case "verify-legacy-projects":
			return verifyLegacyRegistry(context.Background(), os.Stdout)
		case "verify-legacy-chats":
			return verifyLegacyChats(context.Background(), os.Stdout)
		}
	}
	return fmt.Errorf("usage: solomon storage verify-legacy-projects|verify-legacy-chats")
}
