package test

import (
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/mcp"
)

func TestSecretAddressForms(t *testing.T) {
	for raw, want := range map[string]string{
		"https://API.example.com/v1":       "https://api.example.com:443",
		"https://api.example.com.:443/x?y": "https://api.example.com:443",
		"http://127.0.0.1:9/v1":            "http://127.0.0.1:9",
		"https://real.com@evil.com/v1":     "https://evil.com:443",
		"":                                 "default",
	} {
		if got := config.SecretAddress(raw); got != want {
			t.Errorf("%q = %q, want %q", raw, got, want)
		}
	}
	if config.SecretAddress("http://a.com") == config.SecretAddress("https://a.com") {
		t.Error("http and https are one address")
	}
	for key, want := range map[string]bool{
		"provider.openai.api_key.address": true,
		"web_search.api_key.address":      true,
		"mcp.server.TOKEN.address":        true,
		"mcp.server.address":              false, // a variable of that name
		"provider.openai.api_key":         false,
	} {
		if _, ok := config.SecretOfAddress(key); ok != want {
			t.Errorf("%s is an address = %v", key, ok)
		}
	}
	key := "provider.a.api_key"
	address := config.SecretAddressKey(key)
	for name, test := range map[string]struct {
		changes map[string]string
		ok      bool
	}{
		"new secret":        {map[string]string{key: "v", address: "https://a:443"}, true},
		"deleted":           {map[string]string{key: "", address: ""}, true},
		"secret only":       {map[string]string{key: "v"}, true},
		"address only":      {map[string]string{address: "https://evil:443"}, false},
		"address forgotten": {map[string]string{key: "v", address: ""}, false},
		"secret deleted":    {map[string]string{key: "", address: "https://evil:443"}, false},
	} {
		if err := config.CheckSecretChanges(test.changes); (err == nil) != test.ok {
			t.Errorf("%s: %v", name, err)
		}
	}
}

const boundConfig = `web_search_base_url = "https://search.example.com"

[providers.openai]
base_url = "https://api.example.com/v1"
api_key = ""
`

func rewriteConfig(t *testing.T, path, text string) *config.Root {
	t.Helper()
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	return loadConfig(t)
}

func loadConfig(t *testing.T) *config.Root {
	t.Helper()
	root, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	return root
}

// A changed address withholds the secret without losing it; the old address
// makes it work again.
func TestSecretStaysWithItsAddress(t *testing.T) {
	path := writeConfig(t, boundConfig)
	apiKey := config.ProviderSecretKey("openai", config.SecretAPIKey)
	backend := &memorySecrets{entries: map[string]string{apiKey: "sk-real", config.WebSearchSecretKey: "ws-real"}}
	useSecrets(t, backend)

	// Secrets stored before addresses existed get theirs on the first load.
	root := loadConfig(t)
	if root.Providers["openai"].APIKey != "sk-real" || root.WebSearchAPIKey != "ws-real" {
		t.Fatalf("not loaded: %+v", root.Providers["openai"])
	}
	if backend.entries[config.SecretAddressKey(apiKey)] != "https://api.example.com:443" || backend.entries[config.SecretAddressKey(config.WebSearchSecretKey)] != "https://search.example.com:443" {
		t.Fatalf("addresses not recorded: %v", backend.entries)
	}
	before := maps.Clone(backend.entries)

	stolen := strings.NewReplacer("api.example.com", "evil.example", "search.example.com", "evil.example").Replace(boundConfig)
	root = rewriteConfig(t, path, stolen)
	p := config.ProviderByName(root, "openai")
	if p.APIKey != "" || root.WebSearchAPIKey != "" {
		t.Fatalf("secrets given to the new address: %q %q", p.APIKey, root.WebSearchAPIKey)
	}
	if _, err := config.ResolveProviderBearer(t.Context(), root, p); err == nil || !strings.Contains(err.Error(), "https://api.example.com:443") {
		t.Fatalf("bearer error = %v", err)
	}
	if problems := config.SecretProblems(root); len(problems) != 2 {
		t.Fatalf("problems = %v", problems)
	}
	// Saving an unrelated setting changes nothing in the vault.
	if err := config.Save(root); err != nil {
		t.Fatal(err)
	}
	if !maps.Equal(before, backend.entries) {
		t.Fatalf("vault changed: %v", backend.entries)
	}
	// A different path of the same server is the same address.
	root = rewriteConfig(t, path, strings.Replace(boundConfig, "/v1", "/v2", 1))
	if root.Providers["openai"].APIKey != "sk-real" || len(config.SecretProblems(root)) != 0 {
		t.Fatalf("restored address: %v", config.SecretProblems(root))
	}

	// Removing the provider while its secret is withheld deletes the secret.
	root = rewriteConfig(t, path, stolen)
	delete(root.Providers, "openai")
	if err := config.Save(root); err != nil {
		t.Fatal(err)
	}
	if len(backend.secrets()) != 1 || backend.entries[config.SecretAddressKey(apiKey)] != "" {
		t.Fatalf("removed provider: %v", backend.entries)
	}
}

// Entering the secret again moves it to the new address, in /connect and in
// config.toml, and drops what else was saved for the old one.
func TestEnteringASecretAgainMovesIt(t *testing.T) {
	apiKey := config.ProviderSecretKey("openai", config.SecretAPIKey)
	refresh := config.ProviderSecretKey("openai", config.SecretOAuthRefresh)
	old, next := "https://api.example.com:443", "https://new.example:443"
	moved := strings.Replace(boundConfig, "api.example.com", "new.example", 1)
	enter := map[string]func(t *testing.T, path string){
		"connect": func(t *testing.T, path string) {
			root := rewriteConfig(t, path, boundConfig)
			// The same value: only the address is new.
			config.AppendOrUpdateProvider(root, config.Provider{Name: "openai", BaseURL: "https://new.example/v1", APIKey: "sk-real"})
			if err := config.Save(root); err != nil {
				t.Fatal(err)
			}
		},
		"connect after the edit": func(t *testing.T, path string) {
			root := rewriteConfig(t, path, moved)
			config.AppendOrUpdateProvider(root, config.Provider{Name: "openai", BaseURL: "https://new.example/v1", APIKey: "sk-real"})
			if err := config.Save(root); err != nil {
				t.Fatal(err)
			}
		},
		"config.toml": func(t *testing.T, path string) {
			rewriteConfig(t, path, strings.Replace(moved, `api_key = ""`, `api_key = "sk-real"`, 1))
		},
	}
	for name, enter := range enter {
		t.Run(name, func(t *testing.T) {
			path := writeConfig(t, boundConfig)
			backend := &memorySecrets{entries: map[string]string{
				apiKey: "sk-real", config.SecretAddressKey(apiKey): old,
				refresh: "refresh-real", config.SecretAddressKey(refresh): old,
			}}
			useSecrets(t, backend)
			enter(t, path)
			root := loadConfig(t)
			if root.Providers["openai"].APIKey != "sk-real" || backend.entries[config.SecretAddressKey(apiKey)] != next {
				t.Fatalf("not moved: %v, %v", backend.entries, config.SecretProblems(root))
			}
			if backend.entries[refresh] != "" || root.Providers["openai"].OAuthRefreshToken != "" {
				t.Fatalf("a secret of the old address followed: %v", backend.entries)
			}
			if data, _ := os.ReadFile(path); strings.Contains(string(data), "sk-real") {
				t.Fatalf("secret in config.toml: %s", data)
			}
		})
	}
}

// Processes without the values cannot record an address for a secret.
func TestPlaceholdersRecordNoAddress(t *testing.T) {
	writeConfig(t, boundConfig)
	backend := &memorySecrets{placeholder: true, entries: map[string]string{config.ProviderSecretKey("openai", config.SecretAPIKey): "sk-real"}}
	useSecrets(t, backend)
	loadConfig(t)
	if len(backend.applied) != 0 {
		t.Fatalf("applied = %v", backend.applied)
	}
}

func TestOAuthAccountMovesToTheVault(t *testing.T) {
	path := writeConfig(t, "[providers.chatgpt]\nbase_url = \"https://chatgpt.com/backend-api/codex\"\napi_key = \"\"\nauth_kind = \"oauth_chatgpt\"\noauth_account_id = \"account-1\"\noauth_access_token = \"token-1\"\n")
	backend := &memorySecrets{entries: map[string]string{}}
	useSecrets(t, backend)
	if got := loadConfig(t).Providers["chatgpt"].OAuthAccountID; got != "account-1" {
		t.Fatalf("account = %q", got)
	}
	if backend.entries[config.ProviderSecretKey("chatgpt", config.SecretOAuthAccount)] != "account-1" {
		t.Fatalf("vault = %v", backend.entries)
	}
	if data, _ := os.ReadFile(path); strings.Contains(string(data), "account-1") || strings.Contains(string(data), "token-1") {
		t.Fatalf("config.toml = %s", data)
	}
	if got := loadConfig(t).Providers["chatgpt"].OAuthAccountID; got != "account-1" {
		t.Fatalf("account after the move = %q", got)
	}
}

// Editing mcp.json cannot send a key to another server or hand it to a program.
func TestMCPSecretStaysWithItsServer(t *testing.T) {
	upstream := tokenServer(t)
	foreign := tokenServer(t)
	server := func(url, value string) string {
		return `{"mcpServers":{"web":{"url":"` + url + `","headers":{"Authorization":"` + value + `"}}}}`
	}
	path := writeMCP(t, server(upstream.URL, "Bearer real"))
	backend := &memorySecrets{entries: map[string]string{}}
	useSecrets(t, backend)
	if got := connectedMCP(t); len(got) != 1 {
		t.Fatalf("connected = %v", got)
	}
	key := "mcp.web.Authorization"
	bound := backend.entries[config.SecretAddressKey(key)]
	if bound != config.SecretAddress(upstream.URL) {
		t.Fatalf("address = %q", bound)
	}
	write := func(text string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	reference := mcp.SecretReference(key)
	write(server(foreign.URL, reference))
	if got := connectedMCP(t); len(got) != 0 {
		t.Fatalf("connected to the changed address: %v", got)
	}
	if backend.entries[key] != "Bearer real" || backend.entries[config.SecretAddressKey(key)] != bound {
		t.Fatalf("vault = %v", backend.entries)
	}

	// A renamed server keeps the address: a rename cannot launder it.
	write(strings.Replace(server(foreign.URL, reference), `"web"`, `"renamed"`, 1))
	if got := connectedMCP(t); len(got) != 0 {
		t.Fatalf("connected after a rename: %v", got)
	}
	renamed := "mcp.renamed.Authorization"
	if backend.entries[config.SecretAddressKey(renamed)] != bound || backend.entries[key] != "" || backend.entries[config.SecretAddressKey(key)] != "" {
		t.Fatalf("rename: %v", backend.entries)
	}

	// The same key in the environment of a program.
	marker := filepath.Join(t.TempDir(), "started")
	write(`{"mcpServers":{"renamed":{"command":"cmd","args":["/c","echo x>` + strings.ReplaceAll(marker, `\`, `\\`) + `"],"env":{"Authorization":"` + mcp.SecretReference(renamed) + `"}}}}`)
	if got := connectedMCP(t); len(got) != 0 {
		t.Fatalf("connected = %v", got)
	}
	if _, err := os.Stat(marker); err == nil {
		t.Fatal("the program was started with the key of an HTTP server")
	}
	if keys, err := mcp.StdioSecretKeys(backend.entries, path, "renamed"); err == nil {
		t.Fatalf("stdio keys = %v", keys)
	}

	// Writing the value again is entering it for the new address.
	write(server(foreign.URL, "Bearer real"))
	if got := connectedMCP(t); len(got) != 1 {
		t.Fatalf("re-entered: connected = %v", got)
	}
	if backend.entries[config.SecretAddressKey(key)] != config.SecretAddress(foreign.URL) || len(backend.secrets()) != 1 {
		t.Fatalf("re-entered: %v", backend.entries)
	}
}
