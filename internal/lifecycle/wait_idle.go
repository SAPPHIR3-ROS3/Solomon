package lifecycle

import (
	"context"
	"fmt"
	"time"

	serverruntime "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/server"
)

// WaitForIdleDaemon blocks until the running daemon reports no active chat
// run, so an installation does not interrupt an agent mid-turn. A stopped or
// unreachable daemon counts as idle. The wait fails after timeout, leaving the
// running service untouched.
func WaitForIdleDaemon(ctx context.Context, timeout time.Duration, waiting func(active int)) error {
	return waitForIdle(ctx, timeout, 2*time.Second, func(ctx context.Context) (int, error) {
		state, err := serverruntime.LoadState()
		if err != nil {
			return 0, nil
		}
		health, err := serverruntime.ReadHealth(ctx, state)
		if err != nil || !health.OK {
			return 0, nil
		}
		return health.ActiveRuns, nil
	}, waiting)
}

func waitForIdle(ctx context.Context, timeout, interval time.Duration, active func(context.Context) (int, error), waiting func(int)) error {
	deadline := time.Now().Add(timeout)
	reported := -1
	for {
		count, err := active(ctx)
		if err != nil {
			return err
		}
		if count == 0 {
			return nil
		}
		if count != reported && waiting != nil {
			waiting(count)
		}
		reported = count
		if time.Now().After(deadline) {
			return fmt.Errorf("%d chat run(s) still active after %s; installation not applied (running service preserved)", count, timeout)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(interval):
		}
	}
}
