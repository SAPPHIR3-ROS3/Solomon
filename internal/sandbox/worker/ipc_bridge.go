package worker

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync/atomic"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/sandbox/host"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/sandbox/ipc"
)

var errIPCClosed = errors.New("sandbox ipc closed")

type IPCBridge struct {
	conn  *conn
	runID string
	seq   atomic.Uint64
	live  *liveOutput
}

func (b *IPCBridge) Call(ctx context.Context, name string, args json.RawMessage) (json.RawMessage, error) {
	b.live.flush()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	reqID := fmt.Sprintf("%s-%d", b.runID, b.seq.Add(1))
	branch, _ := host.Branch(ctx)
	call := b.conn.register(reqID, host.WaitHook(ctx))
	msg := ipc.ToolRequest{Type: ipc.TypeToolRequest, RunID: b.runID, ReqID: reqID, Name: name, Args: args, Branch: branch}
	if err := b.conn.send(msg); err != nil {
		b.conn.forget(reqID)
		return nil, err
	}
	select {
	case resp := <-call.reply:
		if resp.Error != "" {
			return nil, errors.New(resp.Error)
		}
		return resp.Result, nil
	case <-ctx.Done():
		b.conn.forget(reqID)
		return nil, context.Cause(ctx)
	case <-b.conn.closed:
		b.conn.forget(reqID)
		if err := b.conn.err(); err != nil {
			return nil, err
		}
		return nil, errIPCClosed
	}
}
