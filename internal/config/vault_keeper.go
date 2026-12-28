package config

import "sync"

var vaultKeeper struct {
	sync.Mutex
	on       bool
	expiries map[string]string
}

func KeepVaultOnly(on bool) {
	vaultKeeper.Lock()
	defer vaultKeeper.Unlock()
	vaultKeeper.on, vaultKeeper.expiries = on, map[string]string{}
}

func keepingVault() bool {
	vaultKeeper.Lock()
	defer vaultKeeper.Unlock()
	return vaultKeeper.on
}

func forgetFileSecrets(r *Root) {
	r.PendingVaultSecrets = nil
	for _, field := range secretFields(r) {
		*field.value = ""
	}
	r.secretsInFile = nil
}

func rememberExpiries(r *Root) {
	vaultKeeper.Lock()
	defer vaultKeeper.Unlock()
	expiries := map[string]string{}
	for _, p := range r.Providers {
		if p.OAuthAccessToken != "" && p.OAuthExpiresAt != "" {
			expiries[p.OAuthAccessToken] = p.OAuthExpiresAt
		}
	}
	vaultKeeper.expiries = expiries
}

func recallExpiries(r *Root) {
	vaultKeeper.Lock()
	defer vaultKeeper.Unlock()
	for _, p := range r.Providers {
		if expiry := vaultKeeper.expiries[p.OAuthAccessToken]; expiry != "" {
			p.OAuthExpiresAt = expiry
		}
	}
}
