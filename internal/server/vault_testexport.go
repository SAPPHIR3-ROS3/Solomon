package server

import (
	"net/http"

	"solomon/internal/config"
	"solomon/internal/daemon"
	cursorint "solomon/internal/integrations/cursor"
	"solomon/internal/mcp"
	"solomon/internal/networkhttp"
	"solomon/internal/vault"
	"solomon/internal/vault/keeper"
)

// VaultHandlerForTest serves the vault routes with client in place of the
// solomonh service.
func VaultHandlerForTest(client *vault.Client) http.Handler {
	secretStore = nil
	vaultClient = func() *vault.Client { return client }
	mux := http.NewServeMux()
	registerVaultAPI(mux)
	return mux
}

// SecretsHandlerForTest serves the vault and secret routes as a daemon whose
// vault is client, and makes this process use it as its secret backend.
func SecretsHandlerForTest(client *vault.Client) http.Handler {
	vaultClient = func() *vault.Client { return client }
	secretStore = vault.NewStore(client)
	config.SetSecretBackend(secretStore)
	mux := http.NewServeMux()
	registerVaultAPI(mux)
	registerVaultSecretsAPI(mux)
	return mux
}

// SetDaemonForTest points the relay client at url ("" forgets it).
func SetDaemonForTest(url string) { daemon.SetForTest(url) }

func StartKeepingForTest(k *keeper.Keeper) http.Handler {
	startKeeping(k)
	mux := http.NewServeMux()
	registerVaultAPI(mux)
	registerVaultSecretsAPI(mux)
	return mux
}

func StopKeepingForTest() {
	if activeKeeper != nil {
		activeKeeper.Wait()
	}
	activeKeeper, secretsBase = nil, daemon.Base
	config.SetSecretBackend(nil)
	config.RecoverVault = nil
	networkhttp.SecretRelay = nil
	mcp.AlignThroughDaemon, mcp.StdioSecrets = nil, nil
	cursorint.EnsureThroughDaemon = nil
}

func KeeperHandlerForTest(client *vault.Client) http.Handler {
	vaultClient = func() *vault.Client { return client }
	return keeperHandler(client)
}
