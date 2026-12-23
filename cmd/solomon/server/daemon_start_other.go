//go:build !windows

package server

import (
	"context"
	"os"
)

// EnsureVaultDaemon does nothing: only Windows has the vault service yet.
func EnsureVaultDaemon(context.Context) error { return nil }

func startDaemon(executable string, args []string, logFile *os.File, _ string) (startedDaemon, error) {
	return startDirect(executable, args, logFile)
}
