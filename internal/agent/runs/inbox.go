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
	endFor  string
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
	q.interruptWaits()
	return true
}

func (q *Inbox) EndTurn(requestID string) {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.endFor = requestID
	q.interruptWaits()
}

func (q *Inbox) Ending() bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	return q.endFor != ""
}

func (q *Inbox) interruptWaits() {
	if q.changed != nil {
		close(q.changed)
		q.changed = make(chan struct{})
	}
	if q.posted != nil {
		close(q.posted)
		q.posted = nil
	}
}

func (q *Inbox) Withdraw(requestID string) bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	if requestID == "" {
		return false
	}
	before, ending := len(q.pending), q.endFor == requestID
	q.pending = slices.DeleteFunc(q.pending, func(message Message) bool { return message.RequestID == requestID })
	if ending {
		q.endFor = ""
	}
	return ending || len(q.pending) < before
}

func (q *Inbox) Posted() <-chan struct{} {
	if q == nil {
		return nil
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.endFor != "" || slices.ContainsFunc(q.pending, func(message Message) bool { return message.RequestID != "" }) {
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
		if len(q.pending) > 0 || !wait || q.active == 0 || q.endFor != "" {
			messages := q.takePending()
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

func (q *Inbox) takePending() []Message {
	if q.endFor == "" {
		messages := q.pending
		q.pending = nil
		return messages
	}
	// The turn ends without another reply. A posted message stays here, so its
	// sender sends it as a new turn.
	var messages, posted []Message
	for _, message := range q.pending {
		if message.RequestID != "" {
			posted = append(posted, message)
		} else {
			messages = append(messages, message)
		}
	}
	q.pending = posted
	return messages
}

func (q *Inbox) Discard() {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.pending = nil
}
