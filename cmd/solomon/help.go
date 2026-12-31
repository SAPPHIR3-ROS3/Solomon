package main

import (
	"fmt"
	"io"
)

func cliHelpRequested(args []string) bool {
	if len(args) < 2 {
		return false
	}
	switch args[1] {
	case "help", "-h", "--help":
		return true
	default:
		return false
	}
}

func writeCLIHelp(w io.Writer) {
	fmt.Fprintln(w, `Solomon — AI coding assistant

Usage:
  solomon [directory]
  solomon tui [directory]
  solomon attach [directory]
  solomon desktop
  solomon acp
  solomon exec [options] <prompt>
  solomon temp exec [options] <prompt>
  solomon access [<interface> <ipv4> <on|off>]
  solomon server <command>
  solomon vault <command>
  solomon memory [<command>]
  solomon support [--note <text>] [--print]
  solomon debug profile [options]
  solomon image [options] <file>
  solomon instructions restore-global
  solomon storage verify-legacy-projects|verify-legacy-chats
  solomon interface [<n> <on|off>]

Commands:
  acp                             Serve Agent Client Protocol over stdio
  desktop                         Open the desktop application
  desktop install [release-tag]   Reinstall the desktop application
  interface [<n> <on|off>]         List or configure network interfaces
  image                           Preview a local image in the terminal
  version                         Print the installed version
  upgrade                         Install the latest release of the update channel
  nightly [on|off]                Show or switch the nightly update channel
  init                            Create the default configuration
  add                             Install a skill
  remove skill <name>             Remove a skill
  server start|status|stop|...    Manage the local server
  vault status|lock|unlock|...    Manage the stored secrets and the master password
  memory [help]                   Browse and manage the memories from earlier chats
  support                         Send an anonymous diagnostic report (--print shows it only)
  debug profile                   Capture CPU, memory and lock profiles of the daemon

Options:
  -h, --help                      Show this help

Inside the REPL, use /help for the complete slash-command list.`)
}
