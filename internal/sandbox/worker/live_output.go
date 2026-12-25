package worker

import (
	"strings"
	"sync"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/sandbox/ipc"
)

const (
	liveOutputDelay = 100 * time.Millisecond
	liveOutputBatch = 256 << 10
)

type liveOutput struct {
	conn  *conn
	runID string

	mu      sync.Mutex
	pending []byte
	timer   *time.Timer
	closed  bool
}

func (o *liveOutput) Write(p []byte) (int, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.closed {
		return len(p), nil
	}
	o.pending = append(o.pending, p...)
	if len(o.pending) >= liveOutputBatch {
		o.sendLocked()
	} else if o.timer == nil {
		o.timer = time.AfterFunc(liveOutputDelay, func() {
			o.mu.Lock()
			defer o.mu.Unlock()
			o.sendLocked()
		})
	}
	return len(p), nil
}

func (o *liveOutput) sendLocked() {
	if o.timer != nil {
		o.timer.Stop()
		o.timer = nil
	}
	if len(o.pending) == 0 {
		return
	}
	_ = o.conn.send(ipc.RunOutput{Type: ipc.TypeRunOutput, RunID: o.runID, Text: strings.ToValidUTF8(string(o.pending), "\uFFFD")})
	o.pending = nil
}

// flush makes what the script printed so far arrive before what is sent next.
func (o *liveOutput) flush() {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.sendLocked()
}

func (o *liveOutput) close() {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.sendLocked()
	o.closed = true
}
