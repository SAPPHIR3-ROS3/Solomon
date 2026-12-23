package announced

import (
	"context"
	"net/http"
	"sync"
	"time"
)

const (
	refreshInterval = 10 * time.Minute
	fetchTimeout    = 20 * time.Second
)

type Cache struct {
	mu        sync.Mutex
	reset     *Reset
	attempted time.Time
}

func (c *Cache) Current(client *http.Client, now time.Time) *Reset {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.attempted.IsZero() || now.Sub(c.attempted) >= refreshInterval {
		c.attempted = now
		go c.refresh(client, now)
	}
	if c.reset == nil || c.reset.At <= now.UnixMilli() {
		return nil
	}
	return c.reset
}

func (c *Cache) refresh(client *http.Client, now time.Time) {
	ctx, cancel := context.WithTimeout(context.Background(), fetchTimeout)
	defer cancel()
	reset, answered := Fetch(ctx, client, now)
	if !answered {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.reset = reset
}
