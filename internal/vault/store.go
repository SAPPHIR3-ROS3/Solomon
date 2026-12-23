package vault

import (
	"context"
	"errors"
	"maps"
	"slices"
	"sync"
)

// Store caches the vault entries for the daemon, the only process solomonh
// serves. Every vault change made by Solomon goes through the daemon, so the
// cache stays current; Invalidate covers unlock, lock and import.
type Store struct {
	Client *Client

	mu      sync.Mutex
	entries map[string]string
}

// NewStore returns a cache over client.
func NewStore(client *Client) *Store { return &Store{Client: client} }

// Entries returns a copy of every entry.
func (s *Store) Entries(ctx context.Context) (map[string]string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.entries != nil {
		return maps.Clone(s.entries), nil
	}
	keys, err := s.Client.List(ctx)
	if err != nil {
		return nil, err
	}
	entries := make(map[string]string, len(keys))
	for _, key := range keys {
		value, err := s.Client.Get(ctx, key)
		if errors.Is(err, ErrNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		entries[key] = value
	}
	s.entries = entries
	return maps.Clone(entries), nil
}

// Apply sets each key to its value; an empty value deletes the key.
func (s *Store) Apply(ctx context.Context, changes map[string]string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	// In order, so a secret is stored before its address (<key>.address): a
	// failure in between never pairs the old secret with a new address.
	for _, key := range slices.Sorted(maps.Keys(changes)) {
		value := changes[key]
		var err error
		if value == "" {
			if err = s.Client.Delete(ctx, key); errors.Is(err, ErrNotFound) {
				err = nil
			}
		} else {
			err = s.Client.Set(ctx, key, value)
		}
		if err != nil {
			s.entries = nil
			return err
		}
		if s.entries != nil {
			if value == "" {
				delete(s.entries, key)
			} else {
				s.entries[key] = value
			}
		}
	}
	return nil
}

// Invalidate drops the cache.
func (s *Store) Invalidate() {
	s.mu.Lock()
	s.entries = nil
	s.mu.Unlock()
}
