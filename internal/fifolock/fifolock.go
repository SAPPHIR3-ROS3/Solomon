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

type Keyed struct {
	mu    sync.Mutex
	locks map[string]*keyed
}

type keyed struct {
	lock Mutex
	refs int
}

func (k *Keyed) Lock(ctx context.Context, key string) (func(), error) {
	k.mu.Lock()
	if k.locks == nil {
		k.locks = make(map[string]*keyed)
	}
	entry := k.locks[key]
	if entry == nil {
		entry = &keyed{}
		k.locks[key] = entry
	}
	entry.refs++
	k.mu.Unlock()
	if err := entry.lock.Lock(ctx); err != nil {
		k.release(key, entry)
		return nil, err
	}
	var once sync.Once
	return func() {
		once.Do(func() {
			entry.lock.Unlock()
			k.release(key, entry)
		})
	}, nil
}

func (k *Keyed) release(key string, entry *keyed) {
	k.mu.Lock()
	defer k.mu.Unlock()
	entry.refs--
	if entry.refs == 0 {
		delete(k.locks, key)
	}
}
