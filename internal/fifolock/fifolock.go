package fifolock

import (
	"context"
	"slices"
	"sync"
)

type Mutex struct {
	mu    sync.Mutex
	held  bool
	queue []chan struct{}
}

func (m *Mutex) Lock(ctx context.Context) error {
	m.mu.Lock()
	if !m.held && len(m.queue) == 0 {
		m.held = true
		m.mu.Unlock()
		return nil
	}
	ready := make(chan struct{})
	m.queue = append(m.queue, ready)
	m.mu.Unlock()
	select {
	case <-ready:
		return nil
	case <-ctx.Done():
		m.mu.Lock()
		index := slices.Index(m.queue, ready)
		if index >= 0 {
			m.queue = slices.Delete(m.queue, index, index+1)
		}
		m.mu.Unlock()
		if index < 0 {
			m.Unlock()
		}
		return context.Cause(ctx)
	}
}

func (m *Mutex) Unlock() {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.queue) == 0 {
		m.held = false
		return
	}
	next := m.queue[0]
	m.queue = m.queue[1:]
	close(next)
}
