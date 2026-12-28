package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	cursorint "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/integrations/cursor"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/logging"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/paths"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/vault"
)

// Secrets for Solomon processes other than the daemon (terminal REPL, the
// GUI terminal, one-shot commands). They receive no value, except those an MCP
// server they start needs in its environment (vault_mcp.go): they get
// placeholders, store new secrets through the daemon, and send requests that
// carry a placeholder through /__solomon/vault/relay, where the daemon puts
// the value in for the hosts that secret is meant for.

// secretStore is the daemon's vault cache; nil when the daemon has no vault
// access (not launched by solomonh, other platforms).
var secretStore *vault.Store

// VaultProblemEnv tells a daemon started without solomonh why solomonh refused it.
const VaultProblemEnv = "SOLOMON_VAULT_PROBLEM"

// EnableVaultSecrets makes the daemon keep secrets in the vault when solomonh
// serves it. Call once at daemon start. The vault is one per user: a daemon
// with another SOLOMON_HOME would mix its providers and MCP servers with those
// of the standard home, so it keeps its secrets in its own files.
func EnableVaultSecrets(ctx context.Context) {
	refused := os.Getenv(VaultProblemEnv)
	_ = os.Unsetenv(VaultProblemEnv)
	if !paths.IsDefaultHome() {
		logging.Diagnostic("vault not used", map[string]any{"reason": "SOLOMON_HOME is not the standard folder"})
		return
	}
	client := vaultClient()
	if _, err := client.Status(ctx); err != nil {
		if refused != "" {
			err = errors.New(refused)
		}
		logging.Diagnostic("vault closed to this daemon; using a signed release as keeper", map[string]any{"reason": err.Error(), "parent_pid": os.Getppid()})
		useVaultKeeper(ctx)
		return
	}
	secretStore = vault.NewStore(client)
	config.SetSecretBackend(secretStore)
	config.RecoverVault = recoverVault
	logging.Diagnostic("vault connected", nil)
	go alignMCPSecrets(context.WithoutCancel(ctx), "")
}

func invalidateSecrets() {
	if secretStore != nil {
		secretStore.Invalidate()
	}
}

func registerVaultSecretsAPI(mux *http.ServeMux) {
	mux.HandleFunc("GET /__solomon/vault/secrets", throughKeeper(secretRequestAllowed, handleSecretList))
	mux.HandleFunc("POST /__solomon/vault/secrets", throughKeeper(secretRequestAllowed, handleSecretApply))
	mux.HandleFunc("POST /__solomon/vault/relay", throughKeeper(secretRequestAllowed, handleSecretRelay))
	mux.HandleFunc("POST /__solomon/vault/cursor-sidecar", throughKeeper(secretRequestAllowed, handleCursorSidecar))
	mux.HandleFunc("POST /__solomon/vault/mcp-stdio", throughKeeper(secretRequestAllowed, handleMCPStdioSecrets))
	mux.HandleFunc("POST /__solomon/vault/mcp-align", throughKeeper(secretRequestAllowed, handleMCPAlign))
}

// secretRequestAllowed is vaultRequestAllowed for Solomon processes only:
// browsers always send Origin on these requests, Solomon never does.
func secretRequestAllowed(w http.ResponseWriter, r *http.Request) bool {
	if r.Header.Get("Origin") != "" {
		w.Header().Set("Cache-Control", "no-store")
		writeAPIError(w, http.StatusForbidden, fmt.Errorf("secrets are only available to Solomon processes"))
		return false
	}
	return vaultRequestAllowed(w, r)
}

func secretRouteAllowed(w http.ResponseWriter, r *http.Request) bool {
	if !secretRequestAllowed(w, r) {
		return false
	}
	if secretStore == nil {
		writeAPIError(w, http.StatusServiceUnavailable, fmt.Errorf("the daemon has no vault access"))
		return false
	}
	return true
}

// secretNamespace lists the vault keys other processes may set or see.
func secretNamespace(key string) bool {
	if secret, ok := config.SecretOfAddress(key); ok {
		key = secret
	}
	return strings.HasPrefix(key, "provider.") || key == config.WebSearchSecretKey || config.IsMCPKey(key)
}

// SecretList is the GET /__solomon/vault/secrets response: each key with the
// public prefix its placeholder keeps (vault.Hint) and the address its value
// may be sent to.
type SecretList struct {
	Keys      map[string]string `json:"keys"`
	Addresses map[string]string `json:"addresses"`
}

func handleSecretList(w http.ResponseWriter, r *http.Request) {
	if !secretRouteAllowed(w, r) {
		return
	}
	entries, err := secretStore.Entries(r.Context())
	if err != nil {
		writeAPIError(w, http.StatusBadGateway, err)
		return
	}
	list := SecretList{Keys: map[string]string{}, Addresses: map[string]string{}}
	for key, value := range entries {
		if secret, ok := config.SecretOfAddress(key); ok {
			list.Addresses[secret] = value
		} else if secretNamespace(key) {
			list.Keys[key] = vault.Hint(value)
		}
	}
	writeJSON(w, http.StatusOK, list)
}

// SecretChanges is the POST /__solomon/vault/secrets body; an empty value
// deletes the key.
type SecretChanges struct {
	Changes map[string]string `json:"changes"`
}

func handleSecretApply(w http.ResponseWriter, r *http.Request) {
	if !secretRouteAllowed(w, r) {
		return
	}
	var body SecretChanges
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&body); err != nil {
		writeAPIError(w, http.StatusBadRequest, err)
		return
	}
	for key, value := range body.Changes {
		if !secretNamespace(key) || vault.IsPlaceholder(value) {
			writeAPIError(w, http.StatusBadRequest, fmt.Errorf("refused secret %q", key))
			return
		}
	}
	if err := config.CheckSecretChanges(body.Changes); err != nil {
		writeAPIError(w, http.StatusBadRequest, err)
		return
	}
	if err := secretStore.Apply(r.Context(), body.Changes); err != nil {
		writeAPIError(w, http.StatusBadGateway, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// CursorSidecarRequest asks the daemon to run the Cursor API sidecar, which
// needs the real key in its environment.
type CursorSidecarRequest struct {
	CWD           string `json:"cwd"`
	InternalTools bool   `json:"internalTools"`
}

func handleCursorSidecar(w http.ResponseWriter, r *http.Request) {
	if !secretRouteAllowed(w, r) {
		return
	}
	var body CursorSidecarRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&body); err != nil {
		writeAPIError(w, http.StatusBadRequest, err)
		return
	}
	root, err := config.Load()
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, err)
		return
	}
	key := ""
	if p := config.ProviderByName(root, root.Current.Provider); p != nil && p.IsCursorAPI() {
		key = p.APIKey
	}
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Minute)
	defer cancel()
	base, err := cursorint.DefaultManager().Ensure(ctx, key, body.CWD, body.InternalTools, cursorint.DiscardBootstrap{})
	if err != nil {
		writeAPIError(w, http.StatusBadGateway, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"baseURL": base})
}

// relaySecretValues resolves the placeholders of one relayed request. OAuth
// access tokens are resolved (and refreshed) as the daemon itself would;
// refresh tokens are never sent anywhere through the relay.
func relaySecretValues(ctx context.Context, keys []string, host string) (map[string]string, error) {
	root, err := config.Load()
	if err != nil {
		return nil, err
	}
	values := map[string]string{}
	for _, key := range keys {
		if _, done := values[key]; done {
			continue
		}
		value, allowed, err := relaySecret(ctx, root, key)
		if err != nil {
			return nil, err
		}
		if value == "" {
			return nil, fmt.Errorf("secret %q is not set", key)
		}
		if !allowed(host) {
			return nil, fmt.Errorf("secret %q may not be sent to %s", key, host)
		}
		values[key] = value
	}
	return values, nil
}

func relaySecret(ctx context.Context, root *config.Root, key string) (string, func(string) bool, error) {
	if key == config.WebSearchSecretKey {
		if problem := config.SecretProblems(root)[config.WebSearchProblemName]; problem != "" {
			return "", nil, fmt.Errorf("web search: %s", problem)
		}
		return root.WebSearchAPIKey, webSearchHosts(root), nil
	}
	if config.IsMCPKey(key) {
		return relayMCPSecret(ctx, key)
	}
	for name, p := range maps.All(root.Providers) {
		if p.SecretProblem != "" && strings.HasPrefix(key, config.ProviderSecretKey(name, "")) {
			return "", nil, fmt.Errorf("%s: %s", name, p.SecretProblem)
		}
		switch key {
		case config.ProviderSecretKey(name, config.SecretAPIKey):
			return p.APIKey, providerHosts(p), nil
		case config.ProviderSecretKey(name, config.SecretOAuthAccess):
			var bearer string
			var err error
			if p.EffectiveAuthKind() == config.AuthKindOAuthCursor {
				bearer, err = config.ResolveCursorSessionBearer(ctx, root, p)
			} else if p.IsOAuthProvider() {
				bearer, err = config.ResolveProviderBearer(ctx, root, p)
			} else {
				bearer = p.OAuthAccessToken
			}
			return bearer, providerHosts(p), err
		case config.ProviderSecretKey(name, config.SecretOAuthRefresh):
			return "", nil, fmt.Errorf("refresh tokens are not relayed")
		case config.ProviderSecretKey(name, config.SecretOAuthAccount):
			return p.OAuthAccountID, providerHosts(p), nil
		}
	}
	return "", nil, fmt.Errorf("no secret %q", key)
}
