package run

import (
	"sync"
	"time"
)

type budget struct {
	mu      sync.Mutex
	limit   time.Duration
	used    time.Duration
	started time.Time
	running bool
	stopped bool
	paused  int
	timer   *time.Timer
	fire    func()
}

func newBudget(limit time.Duration, fire func()) *budget {
	return &budget{limit: limit, fire: fire}
}

func (b *budget) start() {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.running || b.stopped {
		return
	}
	b.running = true
	if b.paused == 0 {
		b.resumeLocked()
	}
}

func (b *budget) pause() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.paused++
	if b.paused == 1 && b.running && b.timer != nil {
		b.timer.Stop()
		b.timer = nil
		b.used += time.Since(b.started)
	}
}

func (b *budget) resume() {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.paused == 0 {
		return
	}
	b.paused--
	if b.paused == 0 && b.running {
		b.resumeLocked()
	}
}

func (b *budget) stop() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.stopped = true
	if b.timer != nil {
		b.timer.Stop()
		b.timer = nil
	}
}

func (b *budget) resumeLocked() {
	if b.stopped {
		return
	}
	b.started = time.Now()
	b.timer = time.AfterFunc(max(b.limit-b.used, 0), b.fire)
}
