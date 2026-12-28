package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/vault"
)

// Vault management for the CLI and GUI. Values never leave through these
// routes: they report status and key names, lock and unlock, delete keys,
// change the master password (after an administrator's consent) and move encrypted backups.
// Export and import need the master password, enforced by solomonh.

func registerVaultAPI(mux *http.ServeMux) {
	mux.HandleFunc("GET /__solomon/vault", throughKeeper(vaultRequestAllowed, handleVaultStatus))
	mux.HandleFunc("POST /__solomon/vault/repair", handleVaultRepair)
	mux.HandleFunc("POST /__solomon/vault/unlock", throughKeeper(vaultRequestAllowed, handleVaultUnlock))
	mux.HandleFunc("POST /__solomon/vault/lock", throughKeeper(vaultRequestAllowed, handleVaultLock))
	mux.HandleFunc("DELETE /__solomon/vault/keys", throughKeeper(vaultRequestAllowed, handleVaultDelete))
	mux.HandleFunc("POST /__solomon/vault/password", throughKeeper(vaultRequestAllowed, handleVaultPassword))
	mux.HandleFunc("POST /__solomon/vault/export", throughKeeper(vaultRequestAllowed, handleVaultExport))
	mux.HandleFunc("POST /__solomon/vault/import", throughKeeper(vaultRequestAllowed, handleVaultImport))
}

// VaultStatus is the GET /__solomon/vault response.
type VaultStatus struct {
	Available bool     `json:"available"`
	Error     string   `json:"error,omitempty"`
	Locked    bool     `json:"locked"`
	Password  bool     `json:"password"`
	Keys      []string `json:"keys"`
	// Addresses holds, by key, the only address its value is sent to.
	Addresses map[string]string `json:"addresses,omitempty"`
	// Problems names what is not working because its address changed.
	Problems map[string]string `json:"problems,omitempty"`
}

type vaultBody struct {
	Password string `json:"password,omitempty"`
	Current  string `json:"current,omitempty"`
	Next     string `json:"next,omitempty"`
	Master   string `json:"master,omitempty"`
	Backup   string `json:"backup,omitempty"`
	Data     []byte `json:"data,omitempty"`
	// Authorized says solomonh already has the administrator's consent; it
	// checks that itself.
	Authorized bool `json:"authorized,omitempty"`
}

var vaultClient = vault.Default

// vaultRequestAllowed admits only local requests from a process of the user
// running the daemon: other OS users and remote devices can reach the daemon
// port, and any program can forge an Origin header.
func vaultRequestAllowed(w http.ResponseWriter, r *http.Request) bool {
	w.Header().Set("Cache-Control", "no-store")
	remote, _, _ := net.SplitHostPort(r.RemoteAddr)
	origin := strings.TrimSpace(r.Header.Get("Origin"))
	sameOrigin := false
	if parsed, err := url.Parse(origin); err == nil {
		sameOrigin = strings.EqualFold(parsed.Host, r.Host)
	}
	if !isLoopbackHost(remote) || !isLoopbackHost(requestHostname(r.Host)) || !terminalOriginAllowed(r) ||
		(origin != "" && !sameOrigin && !isDesktopOrigin(origin)) {
		writeAPIError(w, http.StatusForbidden, fmt.Errorf("vault management is only available to local Solomon clients"))
		return false
	}
	if err := vaultPeerIsCurrentUser(r); err != nil {
		writeAPIError(w, http.StatusForbidden, fmt.Errorf("vault management refused: %w", err))
		return false
	}
	return true
}

func handleVaultStatus(w http.ResponseWriter, r *http.Request) {
	if !vaultRequestAllowed(w, r) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	// The MCP configuration may have changed since a session last read it.
	_ = alignMCPSecrets(r.Context(), "")
	client := vaultClient()
	status, err := client.Status(ctx)
	if err != nil {
		writeJSON(w, http.StatusOK, VaultStatus{Error: err.Error(), Keys: []string{}})
		return
	}
	result := VaultStatus{Available: true, Locked: status.Locked, Password: status.Password, Keys: []string{}}
	if !status.Locked {
		if secretStore != nil {
			// Loading also moves secrets just written in config.toml.
			if root, err := config.Load(); err == nil {
				result.Problems = config.SecretProblems(root)
			}
		}
		keys, err := client.List(ctx)
		if err != nil {
			result.Error = err.Error()
		}
		var entries map[string]string
		if secretStore != nil {
			entries, _ = secretStore.Entries(ctx)
		}
		result.Addresses = map[string]string{}
		for _, key := range keys {
			if secret, ok := config.SecretOfAddress(key); ok {
				result.Addresses[secret] = entries[key]
			} else {
				result.Keys = append(result.Keys, key)
			}
		}
	}
	writeJSON(w, http.StatusOK, result)
}

func handleVaultUnlock(w http.ResponseWriter, r *http.Request) {
	vaultAction(w, r, func(ctx context.Context, body vaultBody) (any, error) {
		defer invalidateSecrets()
		return nil, vaultClient().Unlock(ctx, body.Password)
	})
}

func handleVaultLock(w http.ResponseWriter, r *http.Request) {
	vaultAction(w, r, func(ctx context.Context, _ vaultBody) (any, error) {
		defer invalidateSecrets()
		return nil, vaultClient().Lock(ctx)
	})
}

func handleVaultDelete(w http.ResponseWriter, r *http.Request) {
	vaultAction(w, r, func(ctx context.Context, _ vaultBody) (any, error) {
		key := r.URL.Query().Get("key")
		if secret, ok := config.SecretOfAddress(key); ok {
			return nil, &vault.Error{Code: vault.CodeInvalid, Message: fmt.Sprintf("the address goes together with its secret; delete %q", secret)}
		}
		if err := mcpSecretInUse(ctx, key); err != nil {
			return nil, err
		}
		defer invalidateSecrets()
		if err := vaultClient().Delete(ctx, key); err != nil {
			return nil, err
		}
		if err := vaultClient().Delete(ctx, config.SecretAddressKey(key)); err != nil && !errors.Is(err, vault.ErrNotFound) {
			return nil, err
		}
		return nil, nil
	})
}

// handleVaultPassword first asks the system for administrator consent through
// solomonh, unless the terminal already did, then changes the password; the consent is the proof that the
// user, not another process, requested the change.
func handleVaultPassword(w http.ResponseWriter, r *http.Request) {
	vaultAction(w, r, func(ctx context.Context, body vaultBody) (any, error) {
		if !body.Authorized {
			if err := authorizeVaultPasswordChange(ctx); err != nil {
				return nil, err
			}
		}
		return nil, vaultClient().SetPassword(ctx, body.Current, body.Next)
	})
}

func handleVaultExport(w http.ResponseWriter, r *http.Request) {
	vaultAction(w, r, func(ctx context.Context, body vaultBody) (any, error) {
		data, err := vaultClient().Export(ctx, body.Master, body.Backup)
		return map[string][]byte{"data": data}, err
	})
}

func handleVaultImport(w http.ResponseWriter, r *http.Request) {
	vaultAction(w, r, func(ctx context.Context, body vaultBody) (any, error) {
		defer invalidateSecrets()
		return nil, vaultClient().Import(ctx, body.Data, body.Master, body.Backup)
	})
}

func vaultAction(w http.ResponseWriter, r *http.Request, action func(context.Context, vaultBody) (any, error)) {
	if !vaultRequestAllowed(w, r) {
		return
	}
	var body vaultBody
	if r.Body != nil {
		data, err := io.ReadAll(io.LimitReader(r.Body, 8<<20))
		if err != nil {
			writeAPIError(w, http.StatusBadRequest, err)
			return
		}
		if len(data) > 0 {
			if err := json.Unmarshal(data, &body); err != nil {
				writeAPIError(w, http.StatusBadRequest, err)
				return
			}
		}
	}
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Minute)
	defer cancel()
	result, err := action(ctx, body)
	if err != nil {
		status := http.StatusBadGateway
		var coded *vault.Error
		if errors.As(err, &coded) {
			status = http.StatusBadRequest
			if coded.Code == vault.CodeDenied || coded.Code == vault.CodeUnauthorized {
				status = http.StatusForbidden
			}
		}
		writeAPIError(w, status, err)
		return
	}
	if result == nil {
		result = map[string]bool{"ok": true}
	}
	writeJSON(w, http.StatusOK, result)
}
