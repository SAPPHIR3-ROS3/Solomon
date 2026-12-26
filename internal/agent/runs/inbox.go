package runs

import (
	"context"
	"slices"
	"sync"
)

type Message struct {
	Text       string
	Result     any
	ToolCallID string
	RequestID  string
}

type Inbox struct {
	mu      sync.Mutex
	active  int
	pending []Message
	changed chan struct{}
	posted  chan struct{}
}

func (q *Inbox) Begin() {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.active++
	if q.changed == nil {
		q.changed = make(chan struct{})
	}
}

func (q *Inbox) Finish(message Message) {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.active--
	q.pending = append(q.pending, message)
	if q.changed != nil {
		close(q.changed)
	}
	q.changed = make(chan struct{})
}

func (q *Inbox) Post(message Message) bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.active == 0 || message.RequestID == "" {
		return false
	}
	if slices.ContainsFunc(q.pending, func(other Message) bool { return other.RequestID == message.RequestID }) {
		return true
	}
	q.pending = append(q.pending, message)
	close(q.changed)
	q.changed = make(chan struct{})
	if q.posted != nil {
		close(q.posted)
		q.posted = nil
	}
	return true
}

func (q *Inbox) Withdraw(requestID string) bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	before := len(q.pending)
	q.pending = slices.DeleteFunc(q.pending, func(message Message) bool { return requestID != "" && message.RequestID == requestID })
	return len(q.pending) < before
}

func (q *Inbox) Posted() <-chan struct{} {
	if q == nil {
		return nil
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	if slices.ContainsFunc(q.pending, func(message Message) bool { return message.RequestID != "" }) {
		ready := make(chan struct{})
		close(ready)
		return ready
	}
	if q.posted == nil {
		q.posted = make(chan struct{})
	}
	return q.posted
}

func (q *Inbox) Take(ctx context.Context, wait bool) ([]Message, error) {
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		q.mu.Lock()
		if len(q.pending) > 0 || !wait || q.active == 0 {
			messages := q.pending
			q.pending = nil
			q.mu.Unlock()
			return messages, nil
		}
		changed := q.changed
		q.mu.Unlock()
		select {
		case <-changed:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
}

func (q *Inbox) Discard() {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.pending = nil
}
