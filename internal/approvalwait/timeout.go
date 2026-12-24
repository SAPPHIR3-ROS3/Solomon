package approvalwait

import (
	"context"
	"sync"
	"time"
)

type timeoutContext struct {
	context.Context
	done chan struct{}
	mu   sync.Mutex
	err  error
}

func WithTimeout(parent context.Context, limit time.Duration) (context.Context, context.CancelFunc) {
	ctx := &timeoutContext{Context: parent, done: make(chan struct{})}
	budget := NewBudget(limit, func() { ctx.finish(context.DeadlineExceeded) })
	stop := context.AfterFunc(parent, func() { ctx.finish(parent.Err()) })
	budget.Start()
	waiting := With(ctx, func(waiting bool) {
		if waiting {
			budget.Pause()
		} else {
			budget.Resume()
		}
	})
	return waiting, func() {
		stop()
		budget.Stop()
		ctx.finish(context.Canceled)
	}
}

func (c *timeoutContext) Done() <-chan struct{} { return c.done }

func (c *timeoutContext) Err() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.err
}

func (c *timeoutContext) finish(err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.err == nil {
		c.err = err
		close(c.done)
	}
}
