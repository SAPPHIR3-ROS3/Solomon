package worker

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/logging"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/sandbox/host"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/sandbox/ipc"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/sandbox/run"
)

func Serve(ctx context.Context, in io.Reader, out io.Writer) error {
	c := newConn(in, out)
	for line := range c.msgs {
		var env ipc.Envelope
		if err := json.Unmarshal(line, &env); err != nil {
			return err
		}
		switch env.Type {
		case ipc.TypePing:
			if err := c.send(ipc.Pong{Type: ipc.TypePong, OK: true}); err != nil {
				return err
			}
		case ipc.TypeShutdown:
			return nil
		case ipc.TypeRun:
			var req ipc.RunRequest
			if err := json.Unmarshal(line, &req); err != nil {
				return err
			}
			if err := handleRun(ctx, c, req); err != nil {
				return err
			}
		default:
			logging.Log(logging.WARNING_LOG_LEVEL, "sandbox worker ignored unknown ipc type", logging.LogOptions{Params: map[string]any{"type": env.Type}})
		}
	}
	return c.err()
}

func handleRun(ctx context.Context, c *conn, req ipc.RunRequest) error {
	start := time.Now()
	live := &liveOutput{conn: c, runID: req.ID}
	bridge := &IPCBridge{conn: c, runID: req.ID, live: live}
	caller := &host.CountingCaller{Inner: bridge, MaxCalls: req.MaxCalls}
	if caller.MaxCalls <= 0 {
		caller.MaxCalls = run.DefaultMaxToolCalls
	}
	timeout := time.Duration(req.TimeoutSec) * time.Second
	if timeout <= 0 {
		timeout = run.DefaultTimeout
	}
	rn, err := run.NewRunner(ctx, caller, run.Config{MaxToolCalls: caller.MaxCalls, Timeout: timeout, Output: live})
	if err != nil {
		return c.send(ipc.RunDone{Type: ipc.TypeRunDone, RunID: req.ID, Error: err.Error()})
	}
	defer rn.Close(ctx)

	output, runErr := rn.Run(ctx, req.WASM)
	live.close()
	done := ipc.RunDone{
		Type:       ipc.TypeRunDone,
		RunID:      req.ID,
		Output:     output,
		DurationMs: time.Since(start).Milliseconds(),
		ToolCalls:  caller.ToolCalls(),
	}
	if runErr != nil {
		done.Error = runErr.Error()
		logging.Log(logging.WARNING_LOG_LEVEL, "sandbox worker script run failed", logging.LogOptions{Params: map[string]any{"run_id": req.ID, "err": runErr.Error()}})
	} else if err := caller.LastError(); err != nil {
		done.Error = err.Error()
		logging.Log(logging.WARNING_LOG_LEVEL, "sandbox worker tool call failed", logging.LogOptions{Params: map[string]any{"run_id": req.ID, "err": err.Error()}})
	}
	return c.send(done)
}

func Main() {
	protocolOut := os.Stdout
	os.Stdout = os.Stderr
	logging.LogInit(logging.INFO_LOG_LEVEL)
	ctx := context.Background()
	if err := Serve(ctx, os.Stdin, protocolOut); err != nil {
		logging.Log(logging.ERROR_LOG_LEVEL, "sandbox worker exited with error", logging.LogOptions{Params: map[string]any{"err": err.Error()}})
		fmt.Fprintf(os.Stderr, "sandbox worker: %v\n", err)
		os.Exit(1)
	}
}
