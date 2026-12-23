package server

import (
	"context"
	"os"
)

// EnsureDaemonForTest is EnsureVaultDaemon with start in place of solomonh.
// start receives the daemon arguments and returns the PID of what it started.
func EnsureDaemonForTest(ctx context.Context, served bool, start func(args []string) (int, error)) error {
	return ensureDaemon(ctx, func(context.Context) bool { return served }, func(_ string, args []string, _ *os.File, _ string) (startedDaemon, error) {
		pid, err := start(args)
		return startedDaemon{pid: pid, exited: make(chan error), kill: func() {}}, err
	})
}
