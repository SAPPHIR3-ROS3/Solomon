package config

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"runtime"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/paths"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/vault"
)

var RecoverVault func(context.Context) error

func vaultRequired() bool {
	if CurrentSecretBackend() != nil {
		return true
	}
	switch runtime.GOOS {
	case "linux", "darwin", "windows":
		return paths.IsDefaultHome()
	}
	return false
}

func vaultUnavailable(err error) error {
	return fmt.Errorf("Solomon keeps keys and sign-ins only in its vault, which is unavailable: %w", err)
}

func vaultUsable(ctx context.Context) error {
	if !vaultRequired() {
		return nil
	}
	backend := CurrentSecretBackend()
	if backend == nil {
		if reason := vaultProblem(); reason != "" {
			return errors.New(reason)
		}
		return errors.New("this process has no access to it")
	}
	_, err := backend.Entries(ctx)
	return err
}

func EnsureVault(ctx context.Context) error {
	err := vaultUsable(ctx)
	if err == nil {
		return nil
	}
	if RecoverVault != nil && !errors.Is(err, vault.ErrLocked) {
		if err = RecoverVault(ctx); err == nil {
			err = vaultUsable(ctx)
		}
	}
	if err != nil {
		return vaultUnavailable(err)
	}
	return nil
}

func secretsOnDisk() (map[string]string, []string) {
	path, err := paths.ConfigPath()
	if err != nil || keepingVault() {
		return nil, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, nil
	}
	disk, err := decodeRoot(data)
	if err != nil {
		return nil, nil
	}
	normalizeRoot(disk)
	return snapshotSecrets(disk), disk.PendingVaultSecrets
}

func limitFileSecrets(file *rootFile, allowed map[string]string) {
	allowed = maps.Clone(allowed)
	maps.DeleteFunc(allowed, func(_, value string) bool { return vault.IsPlaceholder(value) })
	file.WebSearchAPIKey = allowed[WebSearchSecretKey]
	for name, p := range file.Providers {
		p.APIKey = allowed[ProviderSecretKey(name, SecretAPIKey)]
		p.OAuthAccessToken = allowed[ProviderSecretKey(name, SecretOAuthAccess)]
		p.OAuthRefreshToken = allowed[ProviderSecretKey(name, SecretOAuthRefresh)]
		p.OAuthAccountID = allowed[ProviderSecretKey(name, SecretOAuthAccount)]
		file.Providers[name] = p
	}
}
