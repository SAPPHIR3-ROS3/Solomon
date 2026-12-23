package test

import (
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/vault"
)

const pendingConfig = `[providers.sub]
base_url = "https://api.openai.com/v1"
auth_kind = "oauth_chatgpt"
`

func pendingSetup(t *testing.T) (string, string, *memorySecrets) {
	t.Helper()
	path := writeConfig(t, pendingConfig)
	key := config.ProviderSecretKey("sub", config.SecretOAuthRefresh)
	backend := &memorySecrets{entries: map[string]string{key: "old"}}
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

// A token renewed while the vault refuses writes must win over the older one
// in the vault once it is back.
func TestSecretChangedWhileVaultIsAwayWins(t *testing.T) {
	for _, loadedWithVault := range []bool{true, false} {
		path, key, backend := pendingSetup(t)
		if !loadedWithVault {
			backend.fail = errors.New("denied")
		}
		root := mustLoad(t)
		backend.fail = errors.New("denied")
		config.ProviderByName(root, "sub").OAuthRefreshToken = "renewed"
		mustSave(t, root)
		if got := config.ProviderByName(mustLoad(t), "sub").OAuthRefreshToken; got != "renewed" {
			t.Fatalf("while away: %q", got)
		}

		backend.fail = nil
		if got := config.ProviderByName(mustLoad(t), "sub").OAuthRefreshToken; got != "renewed" || backend.entries[key] != "renewed" {
			t.Fatalf("after return: %q, vault %q", got, backend.entries[key])
		}
		assertNoPending(t, path, "renewed")

		// root is now stale: a later renewal elsewhere must survive its save.
		backend.entries[key] = "later"
		mustSave(t, root)
		if backend.entries[key] != "later" {
			t.Fatalf("stale root overwrote the vault with %q", backend.entries[key])
		}
		assertNoPending(t, path, "renewed", "later")
	}
}

// Another root saved after the vault returns must not drop the pending token.
func TestPendingSecretSurvivesSaveOfAnotherRoot(t *testing.T) {
	path, key, backend := pendingSetup(t)
	other := mustLoad(t)
	renewing := mustLoad(t)
	backend.fail = errors.New("denied")
	config.ProviderByName(renewing, "sub").OAuthRefreshToken = "renewed"
	mustSave(t, renewing)

	other.ResponseLanguage = "it"
	mustSave(t, other)
	data, _ := os.ReadFile(path)
	if !strings.Contains(string(data), "renewed") {
		t.Fatalf("pending token lost while the vault was away:\n%s", data)
	}
	backend.fail = nil
	mustSave(t, other)
	if backend.entries[key] != "renewed" {
		t.Fatalf("vault = %q", backend.entries[key])
	}
	assertNoPending(t, path, "renewed")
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

func TestSecretChangedWithoutVaultAccessWins(t *testing.T) {
	if !vault.Installed() {
		t.Skip("solomonh is not installed with the vault service")
	}
	path, key, backend := pendingSetup(t)
	config.SetSecretBackend(nil)
	root := mustLoad(t)
	config.ProviderByName(root, "sub").OAuthRefreshToken = "renewed"
	mustSave(t, root)
	config.SetSecretBackend(backend)
	mustLoad(t)
	if backend.entries[key] != "renewed" {
		t.Fatalf("vault = %q", backend.entries[key])
	}
	assertNoPending(t, path, "renewed")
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
