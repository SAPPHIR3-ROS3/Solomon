package test

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
)

const pendingConfig = `[providers.sub]
base_url = "https://api.openai.com/v1"
auth_kind = "oauth_chatgpt"
`

func pendingSetup(t *testing.T) (string, string, *memorySecrets) {
	t.Helper()
	path := writeConfig(t, pendingConfig)
	key := config.ProviderSecretKey("sub", config.SecretOAuthRefresh)
	backend := &memorySecrets{entries: map[string]string{key: "earlier"}}
	useSecrets(t, backend)
	return path, key, backend
}

func mustLoad(t *testing.T) *config.Root {
	t.Helper()
	root, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	return root
}

func mustSave(t *testing.T, root *config.Root) {
	t.Helper()
	if err := config.Save(root); err != nil {
		t.Fatal(err)
	}
}

func assertNoPending(t *testing.T, path string, secrets ...string) {
	t.Helper()
	data, _ := os.ReadFile(path)
	for _, text := range append(secrets, "pending_vault_secrets") {
		if strings.Contains(string(data), text) {
			t.Fatalf("config.toml still holds %s:\n%s", text, data)
		}
	}
}

func TestSecretIsRefusedWhileVaultIsAway(t *testing.T) {
	for _, loadedWithVault := range []bool{true, false} {
		path, key, backend := pendingSetup(t)
		if !loadedWithVault {
			backend.fail = errors.New("denied")
		}
		root := mustLoad(t)
		backend.fail = errors.New("denied")
		root.ResponseLanguage = "it"
		mustSave(t, root)
		assertNoPending(t, path, "earlier")
		config.ProviderByName(root, "sub").OAuthRefreshToken = "renewed"
		if err := config.Save(root); err == nil || !strings.Contains(err.Error(), "only in its vault") {
			t.Fatalf("save error = %v", err)
		}
		assertNoPending(t, path, "renewed", "earlier")

		backend.fail = nil
		mustSave(t, root)
		if backend.entries[key] != "renewed" {
			t.Fatalf("vault = %q", backend.entries[key])
		}
		assertNoPending(t, path, "renewed")
	}
}

func TestSecretLeftByAnEarlierVersionMovesToTheVault(t *testing.T) {
	path, key, backend := pendingSetup(t)
	pending := "pending_vault_secrets = [\"" + key + "\"]\n" + pendingConfig + "oauth_refresh_token = \"renewed\"\n"
	if err := os.WriteFile(path, []byte(pending), 0o600); err != nil {
		t.Fatal(err)
	}
	backend.fail = errors.New("denied")
	root := mustLoad(t)
	root.ResponseLanguage = "it"
	mustSave(t, root)
	if data, _ := os.ReadFile(path); !strings.Contains(string(data), "renewed") {
		t.Fatalf("the only copy of the token was lost:\n%s", data)
	}
	backend.fail = nil
	if got := config.ProviderByName(mustLoad(t), "sub").OAuthRefreshToken; got != "renewed" || backend.entries[key] != "renewed" {
		t.Fatalf("after return: %q, vault %q", got, backend.entries[key])
	}
	assertNoPending(t, path, "renewed")
}

func TestTokenIsNotRenewedWhileVaultIsAway(t *testing.T) {
	_, _, backend := pendingSetup(t)
	root := mustLoad(t)
	backend.fail = errors.New("denied")
	_, err := config.ResolveProviderBearer(t.Context(), root, config.ProviderByName(root, "sub"))
	if err == nil || !strings.Contains(err.Error(), "denied") {
		t.Fatalf("error = %v", err)
	}
}

func TestEnsureVaultRecoversBeforeASignIn(t *testing.T) {
	_, _, backend := pendingSetup(t)
	backend.fail = errors.New("stopped")
	t.Cleanup(func() { config.RecoverVault = nil })
	if err := config.EnsureVault(t.Context()); err == nil || !strings.Contains(err.Error(), "stopped") {
		t.Fatalf("error = %v", err)
	}
	config.RecoverVault = func(context.Context) error { backend.fail = nil; return nil }
	if err := config.EnsureVault(t.Context()); err != nil {
		t.Fatal(err)
	}
}

func TestProviderRemovedWhileVaultIsAway(t *testing.T) {
	path, key, backend := pendingSetup(t)
	root := mustLoad(t)
	backend.fail = errors.New("denied")
	delete(root.Providers, "sub")
	mustSave(t, root)
	backend.fail = nil
	mustLoad(t)
	if _, ok := backend.entries[key]; ok {
		t.Fatal("the vault kept a removed provider's token")
	}
	assertNoPending(t, path)
}

func TestPendingListCannotNameReservedKeys(t *testing.T) {
	path := writeConfig(t, "pending_vault_secrets = [\"proxy_ca.key\"]\n"+pendingConfig)
	backend := &memorySecrets{entries: map[string]string{"proxy_ca.key": "k"}}
	useSecrets(t, backend)
	mustLoad(t)
	if backend.entries["proxy_ca.key"] != "k" {
		t.Fatal("a config.toml entry changed a reserved key")
	}
	assertNoPending(t, path)
}

func TestUnknownPendingNameDoesNotKeepSecretsInTheFile(t *testing.T) {
	path := writeConfig(t, "pending_vault_secrets = [\"provider.not a key.api_key\"]\n"+pendingConfig+"oauth_refresh_token = \"newer\"\n")
	key := config.ProviderSecretKey("sub", config.SecretOAuthRefresh)
	backend := &memorySecrets{entries: map[string]string{}}
	useSecrets(t, backend)
	mustLoad(t)
	assertNoPending(t, path, "newer")
	if len(backend.entries) == 0 || backend.entries[key] != "newer" {
		t.Fatalf("vault holds %d entries", len(backend.entries))
	}
	for name := range backend.entries {
		if strings.Contains(name, "not a key") {
			t.Fatalf("the vault was sent %q", name)
		}
	}
}
