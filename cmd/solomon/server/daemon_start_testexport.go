package server

import (
	"context"
	"os"
)

// EnsureDaemonForTest is EnsureDaemon with start in place of the real one.
// start receives the daemon arguments and returns the PID of what it started.
func EnsureDaemonForTest(ctx context.Context, start func(args []string) (int, error)) error {
	return ensureDaemon(ctx, func(_ string, args []string, _ string, _ *os.File, _ string) (startedDaemon, error) {
		pid, err := start(args)
		return startedDaemon{pid: pid, exited: make(chan error), kill: func() {}}, err
	})
}
