package parent

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/approvalwait"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/childproc"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/logging"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/sandbox/ipc"
)

type Options struct {
	Mode    string
	Timeout time.Duration
	Output  func(string)
}

type ToolExec func(ctx context.Context, name string, args json.RawMessage) (json.RawMessage, error)

type Client struct {
	mu      sync.Mutex
	writeMu sync.Mutex
	cmd     *exec.Cmd
	in      io.WriteCloser
	out     *bufio.Reader
	closed  bool
}

func Start(ctx context.Context) (*Client, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	exe, err := workerExecutablePath()
	if err != nil {
		logging.Log(logging.ERROR_LOG_LEVEL, "sandbox worker executable resolve failed", logging.LogOptions{Params: map[string]any{"err": err.Error()}})
		return nil, err
	}
	cmd := childproc.Command(exe, "sandbox-worker")
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		stdin.Close()
		return nil, err
	}
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		stdin.Close()
		logging.Log(logging.ERROR_LOG_LEVEL, "sandbox worker start failed", logging.LogOptions{Params: map[string]any{"err": err.Error()}})
		return nil, err
	}
	c := &Client{cmd: cmd, in: stdin, out: bufio.NewReader(stdout)}
	err = c.pingLocked(ctx)
	if err != nil {
		c.markBroken()
		logging.Log(logging.ERROR_LOG_LEVEL, "sandbox worker ping failed", logging.LogOptions{Params: map[string]any{"err": err.Error()}})
		return nil, err
	}
	return c, nil
}

// workerExecutablePath prefers the launch path over os.Executable. On Linux,
// os.Executable can point into an updater's temporary backup after an in-place
// replacement; that path disappears when the updater cleans up its transaction.
func workerExecutablePath() (string, error) {
	if raceEnabled() {
		return uninstrumentedWorkerPath()
	}
	if argv0 := strings.TrimSpace(os.Args[0]); argv0 != "" {
		if path, err := exec.LookPath(argv0); err == nil {
			path, err = filepath.Abs(path)
			return childproc.Readable(path), err
		}
	}
	return childproc.Executable()
}

func (c *Client) pingIfIdle(ctx context.Context) (bool, error) {
	if !c.mu.TryLock() {
		return false, nil
	}
	defer c.mu.Unlock()
	return true, c.pingLocked(ctx)
}

func (c *Client) pingLocked(ctx context.Context) (err error) {
	if c.closed {
		return fmt.Errorf("worker closed")
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	stop := context.AfterFunc(ctx, func() { _ = c.cmd.Process.Kill() })
	defer func() {
		if !stop() {
			err = ctx.Err()
		}
	}()
	if err := c.writeJSON(ipc.Ping{Type: ipc.TypePing}); err != nil {
		return err
	}
	line, err := c.out.ReadBytes('\n')
	if err != nil {
		return err
	}
	var pong ipc.Pong
	if err := json.Unmarshal(line, &pong); err != nil {
		return err
	}
	if pong.Type != ipc.TypePong || !pong.OK {
		return fmt.Errorf("worker ping failed")
	}
	return nil
}

func (c *Client) Run(ctx context.Context, wasm []byte, mode string, exec ToolExec) (ipc.RunDone, error) {
	return c.RunScript(ctx, wasm, Options{Mode: mode}, exec)
}

func (c *Client) RunScript(ctx context.Context, wasm []byte, options Options, exec ToolExec) (done ipc.RunDone, err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return ipc.RunDone{}, fmt.Errorf("worker closed")
	}
	if err := ctx.Err(); err != nil {
		return ipc.RunDone{}, err
	}
	stop := context.AfterFunc(ctx, func() { _ = c.cmd.Process.Kill() })
	defer func() {
		if !stop() {
			c.markBroken()
			done, err = ipc.RunDone{}, ctx.Err()
		}
	}()
	id := fmt.Sprintf("run-%d", time.Now().UnixNano())
	req := ipc.RunRequest{
		Type:       ipc.TypeRun,
		ID:         id,
		WASM:       wasm,
		Mode:       options.Mode,
		MaxCalls:   DefaultMaxCalls,
		TimeoutSec: DefaultTimeoutSec,
	}
	if options.Timeout > 0 {
		req.TimeoutSec = int(options.Timeout.Seconds())
	}
	if err := c.writeJSON(req); err != nil {
		c.markBroken()
		return ipc.RunDone{}, err
	}
	calls := &inflight{}
	execCtx, cancelExec := context.WithCancel(ctx)
	defer func() { calls.finish(cancelExec, ctx.Err() == nil) }()
	for {
		line, err := c.out.ReadBytes('\n')
		if err != nil {
			c.markBroken()
			if ctx.Err() == nil {
				logging.Log(logging.WARNING_LOG_LEVEL, "sandbox worker ipc read failed", logging.LogOptions{Params: map[string]any{"run_id": id, "err": err.Error()}})
			}
			return ipc.RunDone{}, err
		}
		var env ipc.Envelope
		if err := json.Unmarshal(line, &env); err != nil {
			c.markBroken()
			return ipc.RunDone{}, err
		}
		switch env.Type {
		case ipc.TypeToolRequest:
			var tr ipc.ToolRequest
			if err := json.Unmarshal(line, &tr); err != nil {
				c.markBroken()
				return ipc.RunDone{}, err
			}
			if tr.RunID != id {
				c.markBroken()
				return ipc.RunDone{}, fmt.Errorf("unexpected sandbox tool request run ID %q", tr.RunID)
			}
			calls.start(func() { c.serveToolRequest(execCtx, tr, exec, calls) })
		case ipc.TypeRunOutput:
			var output ipc.RunOutput
			if err := json.Unmarshal(line, &output); err != nil {
				c.markBroken()
				return ipc.RunDone{}, err
			}
			if output.RunID == id && options.Output != nil {
				options.Output(output.Text)
			}
		case ipc.TypeRunDone:
			var done ipc.RunDone
			if err := json.Unmarshal(line, &done); err != nil {
				c.markBroken()
				return ipc.RunDone{}, err
			}
			if done.RunID != id {
				c.markBroken()
				return ipc.RunDone{}, fmt.Errorf("unexpected sandbox completion run ID %q", done.RunID)
			}
			return done, nil
		default:
			c.markBroken()
			logging.Log(logging.WARNING_LOG_LEVEL, "sandbox worker unexpected ipc message", logging.LogOptions{Params: map[string]any{"type": env.Type, "run_id": id}})
			return ipc.RunDone{}, fmt.Errorf("unexpected ipc %q during run", env.Type)
		}
	}
}

func (c *Client) serveToolRequest(ctx context.Context, tr ipc.ToolRequest, exec ToolExec, calls *inflight) {
	ctx = approvalwait.With(withBranch(ctx, tr.Branch), func(waiting bool) {
		if calls.active() {
			_ = c.writeJSON(ipc.ToolWait{Type: ipc.TypeToolWait, RunID: tr.RunID, ReqID: tr.ReqID, Waiting: waiting})
		}
	})
	resp := ipc.ToolResponse{Type: ipc.TypeToolResponse, RunID: tr.RunID, ReqID: tr.ReqID}
	if exec == nil {
		resp.Error = fmt.Sprintf("sandbox tool %q has no executor", tr.Name)
	} else if result, err := exec(ctx, tr.Name, tr.Args); err != nil {
		resp.Error = err.Error()
	} else {
		resp.Result = result
	}
	if !calls.active() {
		return
	}
	if err := c.writeJSON(resp); err != nil {
		logging.Log(logging.WARNING_LOG_LEVEL, "sandbox tool response write failed", logging.LogOptions{Params: map[string]any{"run_id": tr.RunID, "err": err.Error()}})
	}
}

func (c *Client) Close() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return nil
	}
	c.closed = true
	if c.cmd != nil && c.cmd.Process != nil {
		timer := time.AfterFunc(5*time.Second, func() { _ = c.cmd.Process.Kill() })
		defer timer.Stop()
	}
	_ = c.writeJSON(ipc.Shutdown{Type: ipc.TypeShutdown})
	if c.in != nil {
		_ = c.in.Close()
	}
	if c.cmd != nil && c.cmd.Process != nil {
		started := time.Now()
		err := c.cmd.Wait()
		logging.ProcessFinished(context.Background(), c.cmd, "sandbox.worker.wait", started, err)
	}
	return nil
}

func (c *Client) writeJSON(v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	_, err = fmt.Fprintf(c.in, "%s\n", b)
	return err
}

var (
	globalMu        sync.Mutex
	globalClient    *Client
	globalRefs      int
	globalRunClient *Client
)

func Global(ctx context.Context) (*Client, error) {
	globalMu.Lock()
	defer globalMu.Unlock()
	if err := ensureGlobalLocked(ctx); err != nil {
		return nil, err
	}
	return globalClient, nil
}

// RetainGlobal keeps the shared sandbox worker alive across concurrent runtimes.
func RetainGlobal(ctx context.Context) error {
	globalMu.Lock()
	defer globalMu.Unlock()
	if err := ensureGlobalLocked(ctx); err != nil {
		return err
	}
	globalRefs++
	return nil
}

// ReleaseGlobal drops one retain. The worker closes when the last retain is gone.
func ReleaseGlobal() {
	globalMu.Lock()
	if globalRefs > 0 {
		globalRefs--
	}
	var client *Client
	if globalRefs == 0 {
		if globalClient != globalRunClient {
			client = globalClient
		}
		globalClient = nil
	}
	globalMu.Unlock()
	if client != nil {
		_ = client.Close()
	}
}

func ensureGlobalLocked(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if globalClient != nil {
		idle, pingErr := globalClient.pingIfIdle(ctx)
		if !idle || pingErr == nil {
			return nil
		}
		logging.Log(logging.WARNING_LOG_LEVEL, "sandbox worker reconnecting after ping failure", logging.LogOptions{Params: map[string]any{"err": pingErr.Error()}})
		globalClient.forceKill()
		globalClient = nil
	}
	c, err := Start(ctx)
	if err != nil {
		return err
	}
	globalClient = c
	return nil
}

func RunGlobal(ctx context.Context, wasm []byte, mode string, exec ToolExec) (ipc.RunDone, error) {
	return RunScript(ctx, wasm, Options{Mode: mode}, exec)
}

func RunScript(ctx context.Context, wasm []byte, options Options, exec ToolExec) (ipc.RunDone, error) {
	var toolDispatched atomic.Bool
	firstExec := func(ctx context.Context, name string, args json.RawMessage) (json.RawMessage, error) {
		toolDispatched.Store(true)
		if exec == nil {
			return nil, fmt.Errorf("sandbox tool %q has no executor", name)
		}
		return exec(ctx, name, args)
	}
	done, err := runOnce(ctx, wasm, options, firstExec)
	if err == nil || !isIPCDead(err) || toolDispatched.Load() || ctx.Err() != nil {
		if err != nil {
			logging.Log(logging.WARNING_LOG_LEVEL, "sandbox run failed", logging.LogOptions{Params: map[string]any{"err": err.Error()}})
		} else if strings.TrimSpace(done.Error) != "" {
			logging.Log(logging.WARNING_LOG_LEVEL, "sandbox script run error", logging.LogOptions{Params: map[string]any{"error": done.Error, "tool_calls": done.ToolCalls}})
		}
		return done, err
	}
	logging.Log(logging.WARNING_LOG_LEVEL, "sandbox worker ipc dead; retrying run", logging.LogOptions{Params: map[string]any{"err": err.Error()}})
	return runOnce(ctx, wasm, options, firstExec)
}

// runOnce uses the retained global worker when it is idle. If another
// RunGlobal call is already using that worker, it starts a dedicated worker so
// independent orchestration calls do not queue behind one another on the
// global Client mutex.
func runOnce(ctx context.Context, wasm []byte, options Options, exec ToolExec) (ipc.RunDone, error) {
	client, shared, err := acquireGlobalRunClient(ctx)
	if err != nil {
		return ipc.RunDone{}, err
	}
	if !shared {
		defer client.Close()
	}
	defer releaseGlobalRunClient(client, shared)
	return client.RunScript(ctx, wasm, options, exec)
}

func acquireGlobalRunClient(ctx context.Context) (*Client, bool, error) {
	globalMu.Lock()
	if globalRunClient != nil {
		globalMu.Unlock()
		client, err := Start(ctx)
		return client, false, err
	}
	if err := ensureGlobalLocked(ctx); err != nil {
		globalMu.Unlock()
		return nil, false, err
	}
	client := globalClient
	globalRunClient = client
	globalMu.Unlock()
	return client, true, nil
}

func releaseGlobalRunClient(client *Client, shared bool) {
	if !shared {
		return
	}
	globalMu.Lock()
	globalRunClient = nil
	closeClient := globalClient != client
	globalMu.Unlock()
	if closeClient {
		_ = client.Close()
	}
}

func CloseGlobal() {
	globalMu.Lock()
	globalRefs = 0
	client := globalClient
	globalClient = nil
	globalMu.Unlock()
	if client != nil {
		_ = client.Close()
	}
}

func SimulateWorkerCrash() {
	globalMu.Lock()
	c := globalClient
	globalMu.Unlock()
	if c == nil {
		return
	}
	c.forceKill()
}

func (c *Client) markBroken() {
	if c.closed {
		return
	}
	c.closed = true
	if c.in != nil {
		_ = c.in.Close()
	}
	if c.cmd != nil && c.cmd.Process != nil {
		logging.ProcessTermination(c.cmd.Process.Pid, "sandbox.worker", "ipc_broken")
		_ = c.cmd.Process.Kill()
		_ = c.cmd.Wait()
	}
}

func (c *Client) forceKill() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.markBroken()
}

func isIPCDead(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrClosedPipe) || errors.Is(err, syscall.EPIPE) {
		return true
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "broken pipe") || strings.Contains(msg, "file already closed")
}
