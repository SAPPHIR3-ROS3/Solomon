package test

import (
	"errors"
	"strings"
	"testing"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/vault"
)

// A key that is in the vault but cannot be read now is not a missing setup.
func TestUnreadableVaultIsNotAnIncompleteSetup(t *testing.T) {
	writeConfig(t, "[current]\nprovider = \"p\"\nmodel = \"m\"\n[providers.p]\nbase_url = \"https://a.example/v1\"\n")
	key := config.ProviderSecretKey("p", config.SecretAPIKey)
	backend := &memorySecrets{entries: map[string]string{key: "sk"}}
	useSecrets(t, backend)
	for _, test := range []struct {
		fail error
		want string
	}{
		{vault.ErrLocked, "solomon vault unlock"},
		{config.ErrDaemonOff, "solomon server start"},
		{errors.New("broken"), "broken"},
	} {
		backend.fail = test.fail
		root := mustLoad(t)
		if err := config.SetupError(root); err == nil || !strings.Contains(err.Error(), test.want) || strings.Contains(err.Error(), "/onboard") {
			t.Errorf("%v: %v", test.fail, err)
		}
		var warning strings.Builder
		config.WriteConfigSetupWarning(&warning, root)
		if !strings.Contains(warning.String(), test.want) || strings.Contains(warning.String(), "incomplete") {
			t.Errorf("%v: %q", test.fail, warning.String())
		}
	}
	backend.fail = nil
	root := mustLoad(t)
	if err := config.SetupError(root); err != nil {
		t.Fatal(err)
	}
	// A key withheld because the address changed says so.
	backend.entries[config.SecretAddressKey(key)] = "https://b.example"
	if err := config.SetupError(mustLoad(t)); err == nil || strings.Contains(err.Error(), "/onboard") {
		t.Fatalf("withheld key: %v", err)
	}
	if err := config.SetupError(config.EmptyRoot()); err == nil || !strings.Contains(err.Error(), "/onboard") {
		t.Fatalf("empty setup: %v", err)
	}
}
