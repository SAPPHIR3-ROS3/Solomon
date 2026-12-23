package config

import "sync/atomic"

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
