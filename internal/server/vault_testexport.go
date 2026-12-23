package server

import (
	"net/http"
	"strings"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/vault"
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
func SetDaemonForTest(url string) {
	daemonURL.Lock()
	defer daemonURL.Unlock()
	daemonURL.url = strings.TrimRight(url, "/")
	daemonURL.until = time.Now().Add(time.Hour)
	if url == "" {
		daemonURL.until = time.Time{}
	}
}
