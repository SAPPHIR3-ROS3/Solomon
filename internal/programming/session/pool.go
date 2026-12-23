package session

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sync"
	"time"
)

const (
	maxSessions = 8
	idleTimeout = 15 * time.Minute
)

type slot struct {
	key     string
	root    string
	ready   chan struct{}
	session *Session
	err     error
	users   int
	used    time.Time
	timer   *time.Timer
}

type Pool struct {
	mu    sync.Mutex
	slots map[string]*slot
}

func NewPool() *Pool {
	return &Pool{slots: map[string]*slot{}}
}

func (o Options) key(scope string) (string, error) {
	identity, err := json.Marshal([]any{o.Root, o.Server.Command, o.Language.Settings, o.Language.InitializationOptions, scope})
	return string(identity), err
}

func (p *Pool) Reuse(ctx context.Context, options Options, editor bool) (*Session, func(), error) {
	scopes := []string{options.Scope}
	if editor && options.Scope != "" {
		scopes = []string{"", options.Scope}
	}
	for _, scope := range scopes {
		key, err := options.key(scope)
		if err != nil {
			return nil, nil, err
		}
		p.mu.Lock()
		entry := p.slots[key]
		if entry == nil || entry.session != nil && entry.session.closed() || scope != options.Scope && (entry.session == nil || !entry.session.edited()) {
			p.mu.Unlock()
			continue
		}
		entry.users++
		p.mu.Unlock()
		select {
		case <-entry.ready:
		case <-ctx.Done():
			p.release(entry)
			return nil, nil, ctx.Err()
		}
		if entry.err == nil {
			return entry.session, p.releaser(entry), nil
		}
		p.release(entry)
	}
	return nil, nil, nil
}

func (p *Pool) Acquire(ctx context.Context, options Options) (*Session, func(), error) {
	key, err := options.key(options.Scope)
	if err != nil {
		return nil, nil, err
	}
	for {
		p.mu.Lock()
		entry, exists := p.slots[key]
		if exists && entry.session != nil && entry.session.closed() {
			p.discard(entry)
			exists = false
		}
		if !exists {
			entry = &slot{key: key, root: options.Root, ready: make(chan struct{}), users: 1}
			p.slots[key] = entry
			p.evict()
			p.mu.Unlock()
			session, err := start(ctx, options)
			p.mu.Lock()
			entry.session, entry.err = session, err
			current := p.slots[key] == entry
			if err != nil && current {
				delete(p.slots, key)
			}
			close(entry.ready)
			p.mu.Unlock()
			if err != nil {
				return nil, nil, err
			}
			if !current {
				session.stop()
				return nil, nil, fmt.Errorf("the language server was stopped while starting")
			}
			return session, p.releaser(entry), nil
		}
		entry.users++
		p.mu.Unlock()
		select {
		case <-entry.ready:
		case <-ctx.Done():
			p.release(entry)
			return nil, nil, ctx.Err()
		}
		if entry.err == nil {
			return entry.session, p.releaser(entry), nil
		}
		p.release(entry)
		if !errors.Is(entry.err, context.Canceled) && !errors.Is(entry.err, context.DeadlineExceeded) {
			return nil, nil, entry.err
		}
		if err := ctx.Err(); err != nil {
			return nil, nil, err
		}
	}
}

func (p *Pool) releaser(entry *slot) func() {
	return sync.OnceFunc(func() { p.release(entry) })
}

func (p *Pool) release(entry *slot) {
	p.mu.Lock()
	defer p.mu.Unlock()
	entry.users--
	entry.used = time.Now()
	if entry.users > 0 || p.slots[entry.key] != entry {
		return
	}
	if entry.timer != nil {
		entry.timer.Stop()
	}
	entry.timer = time.AfterFunc(idleTimeout, func() {
		p.mu.Lock()
		defer p.mu.Unlock()
		if entry.users == 0 && time.Since(entry.used) >= idleTimeout && p.slots[entry.key] == entry {
			p.discard(entry)
		}
	})
}

func (p *Pool) discard(entry *slot) {
	delete(p.slots, entry.key)
	if entry.timer != nil {
		entry.timer.Stop()
	}
	if entry.session != nil {
		go entry.session.stop()
	}
}

func (p *Pool) evict() {
	for len(p.slots) > maxSessions {
		var oldest *slot
		for _, entry := range p.slots {
			if entry.users == 0 && entry.session != nil && (oldest == nil || entry.used.Before(oldest.used)) {
				oldest = entry
			}
		}
		if oldest == nil {
			return
		}
		p.discard(oldest)
	}
}

type Status struct {
	Server    string
	Command   []string
	Documents []string
}

func (p *Pool) Status(root string) []Status {
	p.mu.Lock()
	var sessions []*Session
	for _, entry := range p.slots {
		if entry.root == root && entry.session != nil && !entry.session.closed() {
			sessions = append(sessions, entry.session)
		}
	}
	p.mu.Unlock()
	result := []Status{}
	for _, session := range sessions {
		status := Status{Server: session.Name(), Command: session.server.Command}
		session.syncing.Lock()
		for path := range session.documents {
			status.Documents = append(status.Documents, path)
		}
		session.syncing.Unlock()
		slices.Sort(status.Documents)
		result = append(result, status)
	}
	slices.SortFunc(result, func(a, b Status) int { return slices.Compare(a.Command, b.Command) })
	return result
}

func (p *Pool) Close() { p.Stop(func(string) bool { return true }) }

func (p *Pool) Stop(selected func(root string) bool) {
	var group sync.WaitGroup
	p.mu.Lock()
	for key, entry := range p.slots {
		if !selected(entry.root) {
			continue
		}
		delete(p.slots, key)
		if entry.timer != nil {
			entry.timer.Stop()
		}
		if entry.session != nil {
			group.Go(entry.session.stop)
		}
	}
	p.mu.Unlock()
	group.Wait()
}
