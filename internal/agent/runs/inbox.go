package runs

import (
	"context"
	"sync"
)

type Message struct {
	Text       string
	Result     any
	ToolCallID string
}

type Inbox struct {
	mu      sync.Mutex
	active  int
	pending []Message
	changed chan struct{}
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
