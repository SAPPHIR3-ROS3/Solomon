package test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/gofrs/flock"
)

type interruptedSecrets struct {
	*memorySecrets
	during func()
}

func (s *interruptedSecrets) Entries(ctx context.Context) (map[string]string, error) {
	entries, err := s.memorySecrets.Entries(ctx)
	if during := s.during; during != nil {
		s.during = nil
		during()
	}
	return entries, err
}

func TestMovingSecretsKeepsAChangeMadeMeanwhile(t *testing.T) {
	const address = "http://127.0.0.1:9/v1"
	for name, change := range map[string]config.Provider{
		"added provider": {Name: "added", BaseURL: address, APIKey: "sk-added"},
		"new key":        {Name: "local", BaseURL: address, APIKey: "sk-new"},
	} {
		t.Run(name, func(t *testing.T) {
			path := writeConfig(t, "[providers.local]\nbase_url = \""+address+"\"\napi_key = \"sk-plain\"\n")
			backend := &interruptedSecrets{memorySecrets: &memorySecrets{entries: map[string]string{}}}
			backend.during = func() {
				if _, err := config.UpdateProvider(change); err != nil {
					t.Error(err)
				}
			}
			useSecrets(t, backend)
			loaded := mustLoad(t)
			key := config.ProviderSecretKey(change.Name, config.SecretAPIKey)
			if got := backend.secrets()[key]; got != change.APIKey {
				t.Errorf("vault holds %q, want %q", got, change.APIKey)
			}
			for when, root := range map[string]*config.Root{"this load": loaded, "the next load": mustLoad(t)} {
				if p := config.ProviderByName(root, change.Name); p == nil || p.APIKey != change.APIKey {
					t.Errorf("%s returned %+v", when, p)
				}
			}
			assertNoPending(t, path, "sk-plain", change.APIKey)
		})
	}
}

func TestSecretsStayInPlaceWhileAnotherProcessWritesTheConfiguration(t *testing.T) {
	text := "[providers.local]\nbase_url = \"http://127.0.0.1:9/v1\"\napi_key = \"sk-plain\"\n"
	path := writeConfig(t, text)
	backend := &memorySecrets{entries: map[string]string{}}
	useSecrets(t, backend)
	lock := flock.New(filepath.Join(filepath.Dir(path), "config.lock"))
	if err := lock.Lock(); err != nil {
		t.Fatal(err)
	}
	if got := config.ProviderByName(mustLoad(t), "local").APIKey; got != "sk-plain" {
		t.Errorf("key = %q", got)
	}
	if data, _ := os.ReadFile(path); string(data) != text || len(backend.secrets()) != 0 {
		t.Errorf("the secret moved without the lock: vault %v, config.toml:\n%s", backend.secrets(), data)
	}
	if err := lock.Unlock(); err != nil {
		t.Fatal(err)
	}
	mustLoad(t)
	assertNoPending(t, path, "sk-plain")
	if got := backend.secrets()[config.ProviderSecretKey("local", config.SecretAPIKey)]; got != "sk-plain" {
		t.Errorf("vault holds %q", got)
	}
}
