package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"regexp"
	"slices"
	"strings"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/vault"
)

// mcp.json names a secret with ${vault:mcp.<server>.<name>}. The value lives in
// the vault and is put in only when a server is connected. Only MCP keys may be
// named: mcp.json must not become a way to read the other secrets.

var vaultReference = regexp.MustCompile(`\$\{vault:([^{}]*)\}`)

// StdioSecrets, when set, asks the daemon for the values the stdio server of
// that name in the file at path needs in its environment. Processes that only
// see placeholders set it; an HTTP server needs no value there, its requests go
// through the relay.
var StdioSecrets func(ctx context.Context, path, server string) (map[string]string, error)

// SecretReference is how mcp.json names key.
func SecretReference(key string) string { return "${vault:" + key + "}" }

func referencedKeys(text string) []string {
	var keys []string
	for _, match := range vaultReference.FindAllStringSubmatch(text, -1) {
		keys = append(keys, match[1])
	}
	return keys
}

// replaceText returns a copy of sc with replace applied to every field that may
// name a secret. sc shares its maps with other sessions, so it is not touched.
func (sc ServerConfig) replaceText(replace func(string) string) ServerConfig {
	sc.Command, sc.CWD, sc.URL = replace(sc.Command), replace(sc.CWD), replace(sc.URL)
	sc.Args, sc.Env, sc.Headers = slices.Clone(sc.Args), maps.Clone(sc.Env), maps.Clone(sc.Headers)
	for i := range sc.Args {
		sc.Args[i] = replace(sc.Args[i])
	}
	for _, values := range []map[string]string{sc.Env, sc.Headers} {
		for name, value := range values {
			values[name] = replace(value)
		}
	}
	if sc.OAuth != nil {
		oauth := *sc.OAuth
		oauth.ClientID, oauth.ClientSecret = replace(oauth.ClientID), replace(oauth.ClientSecret)
		sc.OAuth = &oauth
	}
	return sc
}

func (sc ServerConfig) secretKeys() []string {
	var keys []string
	sc.replaceText(func(text string) string {
		keys = append(keys, referencedKeys(text)...)
		return text
	})
	slices.Sort(keys)
	return slices.Compact(keys)
}

// withSecrets returns a copy of sc with the values in place of the references:
// real ones in the daemon, placeholders elsewhere unless the server is a child
// process, which needs them for real.
func (sc ServerConfig) withSecrets(ctx context.Context) (ServerConfig, error) {
	keys := sc.secretKeys()
	if len(keys) == 0 {
		return sc, nil
	}
	entries, err := config.SecretEntries(ctx)
	if err != nil {
		return sc, fmt.Errorf("read the secrets of MCP server %q: %w", sc.Name, err)
	}
	masked, address := false, serverAddress(sc.Type, sc.URL)
	for _, key := range keys {
		if !config.IsMCPKey(key) {
			return sc, fmt.Errorf("MCP server %q: %q is not an MCP secret", sc.Name, key)
		}
		value, ok := entries[key]
		if !ok {
			return sc, fmt.Errorf("MCP server %q: the vault has no %q; write the value in mcp.json again", sc.Name, key)
		}
		if problem := config.AddressProblem(entries[config.SecretAddressKey(key)], address); problem != "" {
			return sc, fmt.Errorf("MCP server %q: %s in mcp.json", sc.Name, problem)
		}
		masked = masked || vault.IsPlaceholder(value)
	}
	if masked && sc.Type == TransportStdio {
		if StdioSecrets == nil || sc.configPath == "" {
			return sc, fmt.Errorf("MCP server %q: its secrets are only available through the daemon", sc.Name)
		}
		if entries, err = StdioSecrets(ctx, sc.configPath, sc.Name); err != nil {
			return sc, fmt.Errorf("secrets of MCP server %q: %w", sc.Name, err)
		}
	}
	// The cooldown history belongs to the configured server, not to the form
	// its secrets take in this process.
	sc.rateKey = internalRateLimitKey(sc)
	missing := ""
	sc = sc.replaceText(func(text string) string {
		return vaultReference.ReplaceAllStringFunc(text, func(match string) string {
			key := vaultReference.FindStringSubmatch(match)[1]
			value, ok := entries[key]
			if !ok {
				missing = key
			}
			return value
		})
	})
	if missing != "" {
		return sc, fmt.Errorf("MCP server %q: no value for %q", sc.Name, missing)
	}
	return sc, nil
}

// StdioSecretKeys lists the vault keys the stdio server of that name uses in
// the configuration file at path. entries are the stored secrets: one saved for
// an HTTP server is not handed to a program.
func StdioSecretKeys(entries map[string]string, path, server string) ([]string, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var document struct {
		Servers map[string]json.RawMessage `json:"mcpServers"`
	}
	if err := json.Unmarshal(raw, &document); err != nil {
		return nil, err
	}
	for i, name := range slices.Sorted(maps.Keys(document.Servers)) {
		var fields struct {
			Disabled bool `json:"disabled"`
		}
		if serverName(name, i+1) != server || json.Unmarshal(document.Servers[name], &fields) != nil || fields.Disabled || rawServerAddress(document.Servers[name]) != config.AddressLocal {
			continue
		}
		var content any
		_ = json.Unmarshal(document.Servers[name], &content)
		used := map[string]bool{}
		collectReferences(content, used)
		keys := slices.DeleteFunc(slices.Sorted(maps.Keys(used)), func(key string) bool { return !config.IsMCPKey(key) })
		for _, key := range keys {
			if problem := config.AddressProblem(entries[config.SecretAddressKey(key)], config.AddressLocal); problem != "" {
				return nil, fmt.Errorf("%q: %s", key, problem)
			}
		}
		return keys, nil
	}
	return nil, fmt.Errorf("%s has no stdio server %q", path, server)
}

// serverAddress is the address the secrets of a server are saved for.
func serverAddress(transport, url string) string {
	if strings.TrimSpace(transport) == TransportStdio || strings.TrimSpace(url) == "" {
		return config.AddressLocal
	}
	return config.SecretAddress(url)
}

// rawServerAddress is serverAddress for a server as written in the file. It is
// read for other processes too, whose environment this one does not share: a
// $NAME it cannot expand is left as written.
func rawServerAddress(raw json.RawMessage) string {
	var server struct {
		Type string `json:"type"`
		URL  string `json:"url"`
	}
	_ = json.Unmarshal(raw, &server)
	return serverAddress(server.Type, envToken.ReplaceAllStringFunc(server.URL, func(token string) string {
		if value, ok := os.LookupEnv(token[1:]); ok {
			return value
		}
		return token
	}))
}

func collectReferences(value any, used map[string]bool) {
	switch value := value.(type) {
	case string:
		for _, key := range referencedKeys(value) {
			used[key] = true
		}
	case []any:
		for _, item := range value {
			collectReferences(item, used)
		}
	case map[string]any:
		for _, item := range value {
			collectReferences(item, used)
		}
	}
}
