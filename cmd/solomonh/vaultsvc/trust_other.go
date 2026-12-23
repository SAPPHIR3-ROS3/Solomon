//go:build !windows

package vaultsvc

// defaultTrust is nil: other platforms trust the proxy CA through
// environment variables only.
func defaultTrust() TrustStore { return nil }
