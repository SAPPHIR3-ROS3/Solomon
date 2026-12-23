//go:build !windows && !linux && !darwin

package server

import (
	"context"
	"os"
)

// EnsureVaultDaemon does nothing: this system has no vault service.
func EnsureVaultDaemon(context.Context) error { return nil }

func startDaemon(executable string, args []string, logFile *os.File, _ string) (startedDaemon, error) {
	return startDirect(executable, args, logFile)
}
