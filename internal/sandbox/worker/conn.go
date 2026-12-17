package worker

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"sync"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/logging"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/sandbox/ipc"
)

type pendingCall struct {
	reply  chan ipc.ToolResponse
	onWait func(bool)
	waits  int
}

type conn struct {
	out     io.Writer
	writeMu sync.Mutex
	msgs    chan []byte

	mu      sync.Mutex
	pending map[string]*pendingCall
	readErr error
	closed  chan struct{}
}

func newConn(in io.Reader, out io.Writer) *conn {
	c := &conn{out: out, msgs: make(chan []byte, 16), pending: make(map[string]*pendingCall), closed: make(chan struct{})}
	go c.read(bufio.NewReader(in))
	return c
}

func (c *conn) read(br *bufio.Reader) {
	defer close(c.msgs)
	for {
		line, err := br.ReadBytes('\n')
		if err != nil {
			c.mu.Lock()
			if err != io.EOF {
				c.readErr = err
				logging.Log(logging.ERROR_LOG_LEVEL, "sandbox worker ipc read failed", logging.LogOptions{Params: map[string]any{"err": err.Error()}})
			}
			c.mu.Unlock()
			close(c.closed)
			return
		}
		var env ipc.Envelope
		if err := json.Unmarshal(line, &env); err != nil {
			c.mu.Lock()
			c.readErr = err
			c.mu.Unlock()
			close(c.closed)
			return
		}
		switch env.Type {
		case ipc.TypeToolResponse:
			var resp ipc.ToolResponse
			if json.Unmarshal(line, &resp) == nil {
				c.deliver(resp)
			}
		case ipc.TypeToolWait:
			var wait ipc.ToolWait
			if json.Unmarshal(line, &wait) == nil {
				c.wait(wait)
			}
		default:
			c.msgs <- line
		}
	}
}

func (c *conn) err() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.readErr
}

func (c *conn) register(reqID string, onWait func(bool)) *pendingCall {
	call := &pendingCall{reply: make(chan ipc.ToolResponse, 1), onWait: onWait}
	c.mu.Lock()
	c.pending[reqID] = call
	c.mu.Unlock()
	return call
}

func (c *conn) forget(reqID string) {
	c.mu.Lock()
	call := c.pending[reqID]
	delete(c.pending, reqID)
	c.mu.Unlock()
	if call != nil {
		call.settle()
	}
}

func (c *conn) deliver(resp ipc.ToolResponse) {
	c.mu.Lock()
	call := c.pending[resp.ReqID]
	delete(c.pending, resp.ReqID)
	c.mu.Unlock()
	if call == nil {
		logging.Log(logging.WARNING_LOG_LEVEL, "sandbox worker ignored stale tool response", logging.LogOptions{Params: map[string]any{"run_id": resp.RunID, "req_id": resp.ReqID}})
		return
	}
	call.settle()
	call.reply <- resp
}

func (c *conn) wait(msg ipc.ToolWait) {
	c.mu.Lock()
	defer c.mu.Unlock()
	call := c.pending[msg.ReqID]
	if call == nil || call.onWait == nil {
		return
	}
	if msg.Waiting {
		call.waits++
		call.onWait(true)
		return
	}
	if call.waits > 0 {
		call.waits--
		call.onWait(false)
	}
}

func (p *pendingCall) settle() {
	for ; p.waits > 0; p.waits-- {
		p.onWait(false)
	}
}

func (c *conn) send(v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	_, err = fmt.Fprintf(c.out, "%s\n", b)
	return err
}
