package secretrequest

import (
	"bytes"
	"crypto/rand"
	"errors"
	"sync"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/secureinput"
)

const Lifetime = time.Hour

var ErrUnknown = errors.New("the secret reference is unknown or expired: ask the user again with sdk.RequestSecret")

var Held Store

type Store struct {
	mu      sync.Mutex
	entries map[string]*entry
}

type entry struct {
	chat   string
	secret *secureinput.Secret
	timer  *time.Timer
}

func (s *Store) Put(chat string, secret *secureinput.Secret, lifetime time.Duration) string {
	reference := "secret-" + rand.Text()
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.entries == nil {
		s.entries = make(map[string]*entry)
	}
	s.entries[reference] = &entry{chat: chat, secret: secret, timer: time.AfterFunc(lifetime, func() {
		s.drop(func(candidate string, _ *entry) bool { return candidate == reference })
	})}
	return reference
}

func (s *Store) Use(chat, reference string, use func([]byte) error) error {
	s.mu.Lock()
	held := s.entries[reference]
	if held == nil || held.chat != chat {
		s.mu.Unlock()
		return ErrUnknown
	}
	value := bytes.Clone(held.secret.Reveal())
	s.mu.Unlock()
	defer clear(value)
	return use(value)
}

func (s *Store) Rename(from, to string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, held := range s.entries {
		if held.chat == from {
			held.chat = to
		}
	}
}

func (s *Store) Forget(chat string) {
	s.drop(func(_ string, held *entry) bool { return held.chat == chat })
}

func (s *Store) drop(match func(string, *entry) bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for reference, held := range s.entries {
		if match(reference, held) {
			held.timer.Stop()
			held.secret.Clear()
			delete(s.entries, reference)
		}
	}
}
