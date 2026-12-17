package host

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"sync/atomic"
)

type CountingCaller struct {
	Inner    ToolCaller
	MaxCalls int
	count    atomic.Int32
	limit    atomic.Int32
	mu       sync.Mutex
	lastErr  error
}

func (c *CountingCaller) Call(ctx context.Context, name string, args json.RawMessage) (json.RawMessage, error) {
	n := c.count.Add(1)
	if max := c.Limit(); max > 0 && int(n) > max {
		err := fmt.Errorf("max tool calls exceeded (%d)", max)
		c.mu.Lock()
		c.lastErr = err
		c.mu.Unlock()
		return nil, err
	}
	return c.Inner.Call(ctx, name, args)
}

func (c *CountingCaller) Limit() int {
	if raised := int(c.limit.Load()); raised > c.MaxCalls {
		return raised
	}
	return c.MaxCalls
}

func (c *CountingCaller) Raise(max int) {
	for {
		current := c.limit.Load()
		if int(current) >= max || c.limit.CompareAndSwap(current, int32(max)) {
			return
		}
	}
}

func (c *CountingCaller) LastError() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.lastErr
}

func (c *CountingCaller) ToolCalls() int {
	return int(c.count.Load())
}
