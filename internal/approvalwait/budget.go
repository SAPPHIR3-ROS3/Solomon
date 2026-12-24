package approvalwait

import (
	"sync"
	"time"
)

type Budget struct {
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

func NewBudget(limit time.Duration, fire func()) *Budget {
	return &Budget{limit: limit, fire: fire}
}

func (b *Budget) Start() {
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

func (b *Budget) Pause() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.paused++
	if b.paused == 1 && b.running && b.timer != nil {
		b.timer.Stop()
		b.timer = nil
		b.used += time.Since(b.started)
	}
}

func (b *Budget) Resume() {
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

func (b *Budget) Stop() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.stopped = true
	if b.timer != nil {
		b.timer.Stop()
		b.timer = nil
	}
}

func (b *Budget) resumeLocked() {
	if b.stopped {
		return
	}
	b.started = time.Now()
	b.timer = time.AfterFunc(max(b.limit-b.used, 0), b.fire)
}
