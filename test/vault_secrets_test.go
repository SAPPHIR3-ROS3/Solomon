package test

import (
	"context"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/vault"
)

type memorySecrets struct {
	mu          sync.Mutex
	entries     map[string]string
	fail        error
	placeholder bool
	applied     []map[string]string
}

func (m *memorySecrets) Entries(context.Context) (map[string]string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.fail != nil {
		return nil, m.fail
	}
	out := maps.Clone(m.entries)
	if m.placeholder {
		for key, value := range out {
			if _, ok := config.SecretOfAddress(key); ok {
				continue
			}
			out[key] = vault.Placeholder(key, vault.Hint(value))
		}
	}
	return out, nil
}

func (m *memorySecrets) Apply(_ context.Context, changes map[string]string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.fail != nil {
		return m.fail
	}
	m.applied = append(m.applied, maps.Clone(changes))
	for key, value := range changes {
		if value == "" {
			delete(m.entries, key)
		} else {
			m.entries[key] = value
		}
	}
	return nil
}

// secrets returns the stored values without the addresses kept beside them.
func (m *memorySecrets) secrets() map[string]string {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := maps.Clone(m.entries)
	maps.DeleteFunc(out, func(key, _ string) bool {
		_, ok := config.SecretOfAddress(key)
		return ok
	})
	return out
}

func useSecrets(t *testing.T, backend config.SecretBackend) {
	t.Helper()
	config.SetSecretBackend(backend)
	t.Cleanup(func() { config.SetSecretBackend(nil) })
}

func writeConfig(t *testing.T, text string) string {
	t.Helper()
	setSolomonHome(t, t.TempDir())
	path := filepath.Join(os.Getenv("SOLOMON_HOME"), "config.toml")
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

const secretsConfig = `web_search_api_key = "ws-plain"

[providers.openai]
base_url = "https://api.openai.com/v1"
api_key = "sk-plain"

[providers."Cursor API"]
base_url = "http://127.0.0.1:9/v1"
api_key = "crsr_plain"
auth_kind = "cursor_api"
`

func TestSecretPlaceholders(t *testing.T) {
	key := config.ProviderSecretKey("Cursor API", config.SecretAPIKey)
	if strings.ContainsAny(key, " ") || !strings.HasPrefix(key, "provider.Cursor_API-") {
		t.Fatalf("key = %q", key)
	}
	if config.ProviderSecretKey("Cursor.API", "api_key") == config.ProviderSecretKey("Cursor API", "api_key") {
		t.Fatal("two provider names share a vault key")
	}
	placeholder := vault.Placeholder(key, vault.Hint("crsr_abc"))
	if !strings.HasPrefix(placeholder, "crsr_") || !vault.IsPlaceholder(placeholder) {
		t.Fatalf("placeholder %q lost its public prefix", placeholder)
	}
	text := "Bearer " + placeholder + "&k=" + vault.Placeholder("web_search.api_key", "")
	keys := vault.PlaceholderKeys(text)
	if len(keys) != 2 || keys[0] != key || keys[1] != "web_search.api_key" {
		t.Fatalf("keys = %v", keys)
	}
	replaced, ok := vault.ReplacePlaceholders(text, map[string]string{key: "crsr_real", "web_search.api_key": "w"})
	if !ok || replaced != "Bearer crsr_real&k=w" {
		t.Fatalf("replaced = %q %v", replaced, ok)
	}
	if _, ok := vault.ReplacePlaceholders(text, map[string]string{key: "x"}); ok {
		t.Fatal("a missing value must be reported")
	}
}

func TestSecretsMoveFromConfigToVault(t *testing.T) {
	path := writeConfig(t, secretsConfig)
	backup := filepath.Join(os.Getenv("SOLOMON_HOME"), "backup")
	if err := os.MkdirAll(backup, 0o700); err != nil {
		t.Fatal(err)
	}
	old := filepath.Join(backup, "config.toml.2026-01-01.bak")
	if err := os.WriteFile(old, []byte(secretsConfig), 0o600); err != nil {
		t.Fatal(err)
	}
	openaiKey := config.ProviderSecretKey("openai", config.SecretAPIKey)
	// The vault is authoritative: its value wins over config.toml.
	backend := &memorySecrets{entries: map[string]string{openaiKey: "sk-vault"}}
	useSecrets(t, backend)

	root, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if got := config.ProviderByName(root, "openai").APIKey; got != "sk-vault" {
		t.Fatalf("openai key = %q, want the vault value", got)
	}
	if got := config.ProviderByName(root, "Cursor API").APIKey; got != "crsr_plain" {
		t.Fatalf("cursor key = %q", got)
	}
	if backend.entries[config.ProviderSecretKey("Cursor API", config.SecretAPIKey)] != "crsr_plain" || backend.entries[config.WebSearchSecretKey] != "ws-plain" {
		t.Fatalf("not migrated: %v", backend.entries)
	}
	if backend.entries[openaiKey] != "sk-vault" {
		t.Fatal("config.toml overwrote the vault")
	}
	for _, file := range []string{path, old} {
		data, _ := os.ReadFile(file)
		for _, secret := range []string{"sk-plain", "crsr_plain", "ws-plain"} {
			if strings.Contains(string(data), secret) {
				t.Fatalf("%s still holds %s:\n%s", filepath.Base(file), secret, data)
			}
		}
	}

	// Saving: a changed key goes to the vault, a removed provider's keys go away.
	config.ProviderByName(root, "openai").APIKey = "sk-new"
	delete(root.Providers, "Cursor API")
	if err := config.Save(root); err != nil {
		t.Fatal(err)
	}
	if backend.entries[openaiKey] != "sk-new" {
		t.Fatalf("new key not stored: %v", backend.entries)
	}
	if _, ok := backend.entries[config.ProviderSecretKey("Cursor API", config.SecretAPIKey)]; ok {
		t.Fatal("removed provider's key kept")
	}
	data, _ := os.ReadFile(path)
	if strings.Contains(string(data), "sk-new") {
		t.Fatal("saved key written to config.toml")
	}
	reloaded, err := config.Load()
	if err != nil || config.ProviderByName(reloaded, "openai").APIKey != "sk-new" {
		t.Fatalf("reload: %v", err)
	}
}

func TestSecretsStayInConfigWhenVaultFails(t *testing.T) {
	path := writeConfig(t, secretsConfig)
	backend := &memorySecrets{entries: map[string]string{}, fail: errors.New("vault locked")}
	useSecrets(t, backend)
	root, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if config.ProviderByName(root, "openai").APIKey != "sk-plain" {
		t.Fatal("config.toml value must be used while the vault is unavailable")
	}
	if err := config.Save(root); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(path)
	if !strings.Contains(string(data), "sk-plain") {
		t.Fatal("secret lost while the vault was unavailable")
	}
	// The vault comes back after a load without it: the stale root must not
	// overwrite newer vault values.
	backend.fail = nil
	backend.entries[config.ProviderSecretKey("openai", config.SecretAPIKey)] = "sk-newer"
	if err := config.Save(root); err != nil {
		t.Fatal(err)
	}
	if got := backend.entries[config.ProviderSecretKey("openai", config.SecretAPIKey)]; got != "sk-newer" {
		t.Fatalf("stale root overwrote the vault with %q", got)
	}
	if data, _ := os.ReadFile(path); strings.Contains(string(data), "sk-plain") {
		t.Fatal("config.toml keeps secrets although the vault is back")
	}
}

func TestPlaceholdersAreNeverWritten(t *testing.T) {
	path := writeConfig(t, "[providers.openai]\nbase_url = \"https://api.openai.com/v1\"\napi_key = \"\"\nauth_kind = \"oauth_chatgpt\"\n")
	key := config.ProviderSecretKey("openai", config.SecretOAuthAccess)
	backend := &memorySecrets{entries: map[string]string{key: "token", config.ProviderSecretKey("openai", config.SecretOAuthRefresh): "refresh"}, placeholder: true}
	useSecrets(t, backend)
	root, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	p := config.ProviderByName(root, "openai")
	if !vault.IsPlaceholder(p.OAuthAccessToken) {
		t.Fatalf("access token = %q, want a placeholder", p.OAuthAccessToken)
	}
	// Without vault access the bearer is a placeholder the daemon resolves;
	// this process must not try to refresh with a placeholder.
	bearer, err := config.ResolveProviderBearer(context.Background(), root, p)
	if err != nil || vault.PlaceholderKeys(bearer)[0] != key {
		t.Fatalf("bearer = %q, %v", bearer, err)
	}
	backend.fail = errors.New("daemon gone")
	if err := config.Save(root); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(path)
	if strings.Contains(string(data), vault.PlaceholderMarker) {
		t.Fatalf("placeholder written to config.toml:\n%s", data)
	}
}
