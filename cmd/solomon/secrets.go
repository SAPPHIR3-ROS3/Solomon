package main

import (
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	cursorint "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/integrations/cursor"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/mcp"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/networkhttp"
	serverruntime "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/server"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/vault"
)

// useDaemonSecrets lets every Solomon process but the daemon work with secrets
// that live in the vault: it sees placeholders and sends requests that need a
// secret through the daemon. The daemon enables the vault itself
// (serverruntime.EnableVaultSecrets). Without the vault service this process
// reads its secrets from the configuration files.
func useDaemonSecrets(args []string) {
	if !vault.Installed() || (len(args) >= 3 && args[1] == "server" && args[2] == "run") {
		return
	}
	config.SetSecretBackend(&serverruntime.RelayBackend{})
	networkhttp.SecretRelay = serverruntime.RelaySecretRequest
	mcp.AlignThroughDaemon = serverruntime.AlignMCPThroughDaemon
	mcp.StdioSecrets = serverruntime.MCPStdioSecretsThroughDaemon
	cursorint.EnsureThroughDaemon = serverruntime.EnsureCursorSidecarThroughDaemon
}
