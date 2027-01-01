package main

import (
	"slices"

	"solomon/internal/paths"
	serverruntime "solomon/internal/server"
	"solomon/internal/vault/keeper"
)

// useDaemonSecrets lets every Solomon process but the daemon and the vault
// keeper work with secrets that live in the vault: it sees placeholders and
// sends requests that need a secret through the daemon. A custom SOLOMON_HOME
// has no vault: this process reads its secrets from the configuration files.
func useDaemonSecrets(args []string) {
	if !paths.IsDefaultHome() || (len(args) >= 3 && args[1] == "server" && slices.Contains([]string{"run", keeper.Command}, args[2])) {
		return
	}
	serverruntime.UseRemoteSecrets()
}
