package server

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"path/filepath"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/mcp"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/vault"
)

// MCP credentials live in the vault; the MCP configuration files hold references.
// Requests to HTTP servers go through the relay like provider requests. A
// stdio server is a child of the process that uses it and must get its
// environment for real, so that process receives those values, and only those.

// alignMCPSecrets aligns the vault with the MCP configuration files the daemon
// knows and the one at path, if any.
func alignMCPSecrets(ctx context.Context, path string) error {
	if secretStore == nil {
		return nil
	}
	return mcp.AlignVault(ctx, secretStore, path)
}

// mcpSecretInUse refuses to delete a key a configuration file still uses.
func mcpSecretInUse(ctx context.Context, key string) error {
	if secretStore == nil || !config.IsMCPKey(key) {
		return nil
	}
	entries, err := secretStore.Entries(ctx)
	if err != nil {
		return err
	}
	if path := mcp.SecretUser(entries, key); path != "" {
		return &vault.Error{Code: vault.CodeInvalid, Message: fmt.Sprintf("%s uses %q; remove it there and the vault follows", path, key)}
	}
	return nil
}

// MCPAlignRequest names a configuration file by absolute path.
type MCPAlignRequest struct {
	Path string `json:"path"`
}

func handleMCPAlign(w http.ResponseWriter, r *http.Request) {
	if !secretRouteAllowed(w, r) {
		return
	}
	var body MCPAlignRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&body); err != nil || !filepath.IsAbs(body.Path) {
		writeAPIError(w, http.StatusBadRequest, fmt.Errorf("an absolute path is required"))
		return
	}
	if err := alignMCPSecrets(r.Context(), body.Path); err != nil {
		writeAPIError(w, http.StatusBadGateway, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// AlignMCPThroughDaemon is mcp.AlignThroughDaemon outside the daemon.
func AlignMCPThroughDaemon(ctx context.Context, path string) error {
	if backend, ok := config.CurrentSecretBackend().(*RelayBackend); ok {
		defer backend.forget()
	}
	return daemonJSON(ctx, http.MethodPost, "/__solomon/vault/mcp-align", MCPAlignRequest{Path: path}, nil)
}

// MCPStdioRequest names a stdio server of a configuration file.
type MCPStdioRequest struct {
	Path   string `json:"path"`
	Server string `json:"server"`
}

// MCPStdioSecrets holds the values that server uses, by vault key.
type MCPStdioSecrets struct {
	Values map[string]string `json:"values"`
}

func handleMCPStdioSecrets(w http.ResponseWriter, r *http.Request) {
	if !secretRouteAllowed(w, r) {
		return
	}
	var body MCPStdioRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&body); err != nil {
		writeAPIError(w, http.StatusBadRequest, err)
		return
	}
	// The daemon reads the file itself: the caller cannot choose the keys.
	entries, err := secretStore.Entries(r.Context())
	if err != nil {
		writeAPIError(w, http.StatusBadGateway, err)
		return
	}
	keys, err := mcp.StdioSecretKeys(entries, body.Path, body.Server)
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, err)
		return
	}
	result := MCPStdioSecrets{Values: map[string]string{}}
	for _, key := range keys {
		if value, ok := entries[key]; ok {
			result.Values[key] = value
		}
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, result)
}

// MCPStdioSecretsThroughDaemon is mcp.StdioSecrets outside the daemon.
func MCPStdioSecretsThroughDaemon(ctx context.Context, path, server string) (map[string]string, error) {
	var result MCPStdioSecrets
	err := daemonJSON(ctx, http.MethodPost, "/__solomon/vault/mcp-stdio", MCPStdioRequest{Path: path, Server: server}, &result)
	return result.Values, err
}

// relayMCPSecret returns an MCP secret and the only server it may go to: the one
// it was saved for.
func relayMCPSecret(ctx context.Context, key string) (string, func(string) bool, error) {
	addressKey := config.SecretAddressKey(key)
	entries, err := secretStore.Entries(ctx)
	if err == nil && entries[key] != "" && entries[addressKey] == "" {
		// Stored before addresses were recorded.
		if err = alignMCPSecrets(ctx, ""); err == nil {
			entries, err = secretStore.Entries(ctx)
		}
	}
	if err != nil {
		return "", nil, err
	}
	address := entries[addressKey]
	if address == "" || address == config.AddressLocal {
		return "", nil, fmt.Errorf("no MCP server over HTTP uses %q", key)
	}
	return entries[key], func(host string) bool { return host == address }, nil
}
