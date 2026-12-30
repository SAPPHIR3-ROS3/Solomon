package secretrequest

import (
	"context"
	"crypto/rand"
	"errors"
	"slices"
	"sync"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/approvalwait"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/secureinput"
)

var ErrNotPending = errors.New("the secret request is no longer pending")

type Pending struct {
	Request
	ID    string `json:"id"`
	reply chan *secureinput.Secret
	ctx   context.Context
}

type Broker struct {
	mu      sync.Mutex
	pending map[string][]Pending
}

func (b *Broker) Asker(chat string) Asker { return b.AnnouncedAsker(chat, nil) }

func (b *Broker) AnnouncedAsker(chat string, announce func(Request)) Asker {
	return func(ctx context.Context, request Request) (*secureinput.Secret, error) {
		pending := Pending{Request: request, ID: rand.Text(), reply: make(chan *secureinput.Secret, 1), ctx: ctx}
		defer approvalwait.Begin(ctx)()
		b.mu.Lock()
		if b.pending == nil {
			b.pending = make(map[string][]Pending)
		}
		b.pending[chat] = append(b.pending[chat], pending)
		b.mu.Unlock()
		if announce != nil {
			announce(request)
		}
		select {
		case <-ctx.Done():
			if b.take(chat, pending.ID) == nil {
				if secret := <-pending.reply; secret != nil {
					secret.Clear()
				}
			}
			return nil, context.Cause(ctx)
		case secret := <-pending.reply:
			if secret == nil {
				return nil, ErrDeclined
			}
			return secret, nil
		}
	}
}

func (b *Broker) Pending(chat string) []Pending {
	b.mu.Lock()
	defer b.mu.Unlock()
	return slices.DeleteFunc(slices.Clone(b.pending[chat]), func(p Pending) bool { return p.ctx.Err() != nil })
}

func (b *Broker) PendingChats() []string {
	b.mu.Lock()
	defer b.mu.Unlock()
	chats := make([]string, 0, len(b.pending))
	for chat, requests := range b.pending {
		if slices.ContainsFunc(requests, func(p Pending) bool { return p.ctx.Err() == nil }) {
			chats = append(chats, chat)
		}
	}
	slices.Sort(chats)
	return chats
}

func (b *Broker) Answer(chat, id string, secret *secureinput.Secret) error {
	pending := b.take(chat, id)
	if pending == nil {
		if secret != nil {
			secret.Clear()
		}
		return ErrNotPending
	}
	pending.reply <- secret
	return nil
}

func (b *Broker) AnswerFromTerminal(ctx context.Context, chat string) error {
	pending := b.Pending(chat)
	if len(pending) == 0 {
		return ErrNotPending
	}
	first := pending[0]
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	defer context.AfterFunc(first.ctx, func() { cancel(ErrNotPending) })()
	secret, err := FromTerminal(ctx, first.Request)
	if err != nil && !errors.Is(err, ErrDeclined) {
		return err
	}
	return b.Answer(chat, first.ID, secret)
}

func (b *Broker) take(chat, id string) *Pending {
	b.mu.Lock()
	defer b.mu.Unlock()
	requests := b.pending[chat]
	index := slices.IndexFunc(requests, func(p Pending) bool { return p.ID == id })
	if index < 0 {
		return nil
	}
	pending := requests[index]
	if b.pending[chat] = slices.Delete(requests, index, index+1); len(b.pending[chat]) == 0 {
		delete(b.pending, chat)
	}
	return &pending
}
