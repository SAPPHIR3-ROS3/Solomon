package parent

import (
	"context"
	"sync"
	"sync/atomic"
	"time"
)

const (
	DefaultMaxCalls   = 256
	DefaultTimeoutSec = 480
	inflightGrace     = 10 * time.Second
)

type branchKey struct{}

func withBranch(ctx context.Context, branch int) context.Context {
	return context.WithValue(ctx, branchKey{}, branch)
}

func Branch(ctx context.Context) int {
	branch, _ := ctx.Value(branchKey{}).(int)
	return branch
}

type inflight struct {
	wg   sync.WaitGroup
	done atomic.Bool
}

func (f *inflight) start(run func()) {
	f.wg.Add(1)
	go func() {
		defer f.wg.Done()
		run()
	}()
}

func (f *inflight) active() bool {
	return !f.done.Load()
}

func (f *inflight) finish(cancel context.CancelFunc, wait bool) {
	f.done.Store(true)
	cancel()
	if !wait {
		return
	}
	finished := make(chan struct{})
	go func() {
		f.wg.Wait()
		close(finished)
	}()
	select {
	case <-finished:
	case <-time.After(inflightGrace):
	}
}
