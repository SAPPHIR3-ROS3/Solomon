//go:build windows || darwin

package server

import "context"

// startVaultService: here the system always starts the service.
func startVaultService(context.Context) {}
