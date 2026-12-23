package session

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"sync"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/programming"
)

var ErrClosed = errors.New("language server connection closed")

type connection struct {
	input     io.WriteCloser
	writing   sync.Mutex
	mu        sync.Mutex
	sequence  int64
	pending   map[string]chan message
	done      chan struct{}
	onRequest func(method string, params json.RawMessage) (any, *ResponseError)
	onNotify  func(method string, params json.RawMessage)
}

func newConnection(input io.WriteCloser) *connection {
	return &connection{input: input, pending: map[string]chan message{}, done: make(chan struct{})}
}

func (c *connection) listen(output io.Reader) {
	defer close(c.done)
	reader := bufio.NewReader(output)
	for {
		data, err := programming.ReadMessage(reader)
		if err != nil {
			return
		}
		var incoming message
		if json.Unmarshal(data, &incoming) != nil {
			continue
		}
		switch {
		case incoming.Method != "" && incoming.ID != nil:
			result, failure := c.onRequest(incoming.Method, incoming.Params)
			reply := message{ID: incoming.ID, Error: failure}
			if failure == nil {
				reply.Result, _ = json.Marshal(result)
			}
			go func() { _ = c.write(reply) }()
		case incoming.Method != "":
			c.onNotify(incoming.Method, incoming.Params)
		case incoming.ID != nil:
			c.mu.Lock()
			waiter := c.pending[string(*incoming.ID)]
			delete(c.pending, string(*incoming.ID))
			c.mu.Unlock()
			if waiter != nil {
				waiter <- incoming
			}
		}
	}
}

func (c *connection) write(outgoing message) error {
	outgoing.JSONRPC = "2.0"
	data, err := json.Marshal(outgoing)
	if err != nil {
		return err
	}
	c.writing.Lock()
	defer c.writing.Unlock()
	if pipe, ok := c.input.(interface{ SetWriteDeadline(time.Time) error }); ok {
		_ = pipe.SetWriteDeadline(time.Now().Add(30 * time.Second))
	}
	return programming.WriteMessage(c.input, data)
}

func (c *connection) notify(method string, params any) error {
	data, err := json.Marshal(params)
	if err != nil {
		return err
	}
	return c.write(message{Method: method, Params: data})
}

func (c *connection) request(ctx context.Context, method string, params any) (json.RawMessage, error) {
	for {
		result, err := c.send(ctx, method, params)
		var failure *ResponseError
		if !errors.As(err, &failure) || (failure.Code != codeContentModified && failure.Code != codeServerCancelled) {
			return result, err
		}
		select {
		case <-ctx.Done():
			return nil, fmt.Errorf("%s: %w", method, err)
		case <-time.After(250 * time.Millisecond):
		}
	}
}

func (c *connection) send(ctx context.Context, method string, params any) (json.RawMessage, error) {
	wait, err := c.issue(method, params)
	if err != nil {
		return nil, err
	}
	return wait(ctx)
}

func (c *connection) issue(method string, params any) (func(context.Context) (json.RawMessage, error), error) {
	outgoing := message{Method: method}
	if params != nil {
		data, err := json.Marshal(params)
		if err != nil {
			return nil, err
		}
		outgoing.Params = data
	}
	c.mu.Lock()
	c.sequence++
	id := strconv.FormatInt(c.sequence, 10)
	waiter := make(chan message, 1)
	c.pending[id] = waiter
	c.mu.Unlock()
	raw := json.RawMessage(id)
	outgoing.ID = &raw
	abandon := func() {
		c.mu.Lock()
		delete(c.pending, id)
		c.mu.Unlock()
	}
	if err := c.write(outgoing); err != nil {
		abandon()
		return nil, fmt.Errorf("%s: %w", method, errors.Join(ErrClosed, err))
	}
	return func(ctx context.Context) (json.RawMessage, error) {
		select {
		case reply := <-waiter:
			if reply.Error != nil {
				return nil, reply.Error
			}
			return reply.Result, nil
		case <-c.done:
			abandon()
			return nil, fmt.Errorf("%s: %w", method, ErrClosed)
		case <-ctx.Done():
			abandon()
			go func() { _ = c.notify("$/cancelRequest", map[string]any{"id": raw}) }()
			return nil, fmt.Errorf("%s: %w", method, ctx.Err())
		}
	}, nil
}
