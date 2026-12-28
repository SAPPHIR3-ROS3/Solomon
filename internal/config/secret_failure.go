package config

import (
	"fmt"
	"sync/atomic"
)

// lastSecretError holds a secretFailure: why the last load found no secrets.
var lastSecretError atomic.Value

type secretFailure struct{ err error }

// SecretsUnavailable is why the last load could not read the stored secrets,
// or nil.
func SecretsUnavailable() error {
	if CurrentSecretBackend() == nil {
		return nil
	}
	failure, _ := lastSecretError.Load().(secretFailure)
	return failure.err
}

var vaultFailure atomic.Value

// SetVaultProblem records why this process keeps its secrets outside the
// vault, to explain the credentials that are missing because of it.
func SetVaultProblem(err error) {
	vaultFailure.Store(secretFailure{err})
}

func vaultProblem() string {
	err := SecretsUnavailable()
	if failure, _ := vaultFailure.Load().(secretFailure); err == nil {
		err = failure.err
	}
	if err == nil {
		return ""
	}
	return err.Error()
}

func missingSignIn(p *Provider) error {
	if reason := vaultProblem(); reason != "" {
		return fmt.Errorf("%s: Solomon cannot read the vault, where your sign-in may be saved (%s)", p.Name, reason)
	}
	return fmt.Errorf("%s: no sign-in is saved; sign in from Settings > Models or with /connect", p.Name)
}
