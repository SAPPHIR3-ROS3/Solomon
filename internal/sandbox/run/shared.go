package run

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"sync"
)

const maxSharedBytes = 256 << 20

type sharedLock struct {
	owner *instance
	queue []*sharedWaiter
}

type sharedWaiter struct {
	owner *instance
	ready chan struct{}
}

type sharedStore struct {
	mu     sync.Mutex
	values map[string]json.RawMessage
	size   int
	locks  map[string]*sharedLock
}

func newSharedStore() *sharedStore {
	return &sharedStore{values: make(map[string]json.RawMessage), locks: make(map[string]*sharedLock)}
}

func (s *sharedStore) handle(ctx context.Context, inst *instance, raw json.RawMessage) (any, error) {
	var args struct {
		Op    string          `json:"op"`
		Key   string          `json:"key"`
		Value json.RawMessage `json:"value"`
	}
	if err := json.Unmarshal(raw, &args); err != nil {
		return nil, err
	}
	if args.Key == "" {
		return nil, fmt.Errorf("shared key must not be empty")
	}
	switch args.Op {
	case "get":
		s.mu.Lock()
		value, found := s.values[args.Key]
		s.mu.Unlock()
		return map[string]any{"found": found, "value": value}, nil
	case "set":
		return nil, s.set(args.Key, args.Value)
	case "delete":
		return nil, s.set(args.Key, nil)
	case "lock":
		return nil, s.lock(ctx, inst, args.Key)
	case "unlock":
		return nil, s.unlock(inst, args.Key)
	default:
		return nil, fmt.Errorf("unknown shared operation %q", args.Op)
	}
}

func (s *sharedStore) set(key string, value json.RawMessage) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	size := s.size - len(s.values[key]) + len(value)
	if size > maxSharedBytes {
		return fmt.Errorf("shared values exceed %d MiB", maxSharedBytes>>20)
	}
	s.size = size
	if value == nil {
		delete(s.values, key)
		return nil
	}
	s.values[key] = append(json.RawMessage(nil), value...)
	return nil
}

func (s *sharedStore) lock(ctx context.Context, inst *instance, key string) error {
	s.mu.Lock()
	held := s.locks[key]
	if held == nil {
		s.locks[key] = &sharedLock{owner: inst}
		s.mu.Unlock()
		return nil
	}
	if held.owner == inst || slices.ContainsFunc(held.queue, func(w *sharedWaiter) bool { return w.owner == inst }) {
		s.mu.Unlock()
		return fmt.Errorf("shared key %q is already locked by this script", key)
	}
	waiter := &sharedWaiter{owner: inst, ready: make(chan struct{})}
	held.queue = append(held.queue, waiter)
	s.mu.Unlock()
	select {
	case <-waiter.ready:
		return nil
	case <-ctx.Done():
		s.mu.Lock()
		if index := slices.Index(held.queue, waiter); index >= 0 {
			held.queue = slices.Delete(held.queue, index, index+1)
			s.mu.Unlock()
		} else {
			s.mu.Unlock()
			_ = s.unlock(inst, key)
		}
		return context.Cause(ctx)
	}
}

func (s *sharedStore) unlock(inst *instance, key string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	held := s.locks[key]
	if held == nil || held.owner != inst {
		return fmt.Errorf("shared key %q is not locked by this script", key)
	}
	s.handOffLocked(key, held)
	return nil
}

func (s *sharedStore) handOffLocked(key string, held *sharedLock) {
	if len(held.queue) == 0 {
		delete(s.locks, key)
		return
	}
	next := held.queue[0]
	held.queue = held.queue[1:]
	held.owner = next.owner
	close(next.ready)
}

func (s *sharedStore) holds(inst *instance) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, held := range s.locks {
		if held.owner == inst {
			return true
		}
	}
	return false
}

func (s *sharedStore) releaseAll(inst *instance) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for key, held := range s.locks {
		held.queue = slices.DeleteFunc(held.queue, func(w *sharedWaiter) bool { return w.owner == inst })
		if held.owner == inst {
			s.handOffLocked(key, held)
		}
	}
}
