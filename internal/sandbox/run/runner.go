package run

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/approvalwait"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/logging"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/sandbox/host"
	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/imports/wasi_snapshot_preview1"
)

const (
	DefaultMaxToolCalls = 256
	DefaultTimeout      = 8 * time.Minute
	MemoryLimitPages    = 16384
)

type Config struct {
	MaxToolCalls int
	Timeout      time.Duration
	Output       io.Writer
}

type Runner struct {
	mu      sync.Mutex
	runtime wazero.Runtime
	cache   map[string]wazero.CompiledModule
	caller  host.ToolCaller
	cfg     Config
}

func NewRunner(ctx context.Context, caller host.ToolCaller, cfg Config) (*Runner, error) {
	rn := &Runner{cache: make(map[string]wazero.CompiledModule), caller: caller, cfg: cfg}
	r := wazero.NewRuntimeWithConfig(ctx, wazero.NewRuntimeConfig().WithCloseOnContextDone(true).WithMemoryLimitPages(MemoryLimitPages))
	if _, err := wasi_snapshot_preview1.Instantiate(ctx, r); err != nil {
		r.Close(ctx)
		logging.Log(logging.ERROR_LOG_LEVEL, "sandbox runner wasi instantiate failed", logging.LogOptions{Params: map[string]any{"err": err.Error()}})
		return nil, err
	}
	if err := host.RegisterHandler(ctx, r, rn.handle); err != nil {
		r.Close(ctx)
		logging.Log(logging.ERROR_LOG_LEVEL, "sandbox runner host register failed", logging.LogOptions{Params: map[string]any{"err": err.Error()}})
		return nil, err
	}
	if rn.cfg.MaxToolCalls <= 0 {
		rn.cfg.MaxToolCalls = DefaultMaxToolCalls
	}
	if rn.cfg.Timeout <= 0 {
		rn.cfg.Timeout = DefaultTimeout
	}
	rn.runtime = r
	return rn, nil
}

func (rn *Runner) handle(ctx context.Context, req []byte) []byte {
	sess, _ := ctx.Value(sessionKey{}).(*session)
	if sess == nil {
		return host.Respond(nil, fmt.Errorf("sandbox rpc outside a script run"))
	}
	return sess.handle(ctx, req)
}

func moduleConfig() wazero.ModuleConfig {
	return wazero.NewModuleConfig().WithEnv("GODEBUG", "gcstoptheworld=1")
}

type sessionKey struct{}

func (rn *Runner) Close(ctx context.Context) {
	rn.mu.Lock()
	defer rn.mu.Unlock()
	if rn.runtime != nil {
		rn.runtime.Close(ctx)
		rn.runtime = nil
	}
	rn.cache = nil
}

func (rn *Runner) Run(ctx context.Context, wasm []byte) (output string, err error) {
	rn.mu.Lock()
	defer rn.mu.Unlock()
	if rn.runtime == nil {
		logging.Log(logging.WARNING_LOG_LEVEL, "sandbox run on closed runner")
		return "", fmt.Errorf("runner closed")
	}
	h := sha256.Sum256(wasm)
	key := hex.EncodeToString(h[:])
	compiled, ok := rn.cache[key]
	if !ok {
		var errCompile error
		compiled, errCompile = rn.runtime.CompileModule(ctx, wasm)
		if errCompile != nil {
			logging.Log(logging.ERROR_LOG_LEVEL, "sandbox wasm compile failed", logging.LogOptions{Params: map[string]any{"err": errCompile.Error()}})
			return "", errCompile
		}
		rn.cache[key] = compiled
	}
	var stdout, stderr bytes.Buffer
	live := rn.cfg.Output
	if live == nil {
		live = io.Discard
	}
	runCtx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	sess := &session{
		runtime:  rn.runtime,
		compiled: compiled,
		name:     "solomon-script-" + key[:8],
		caller:   rn.caller,
		shared:   newSharedStore(),
		stdout:   &stdout,
		live:     live,
		limit:    rn.cfg.Timeout,
	}
	sess.budget = approvalwait.NewBudget(rn.cfg.Timeout, func() {
		cancel(&TimeoutError{Scope: "orchestrate script", Limit: rn.cfg.Timeout})
	})
	sess.budget.Start()
	defer sess.budget.Stop()
	main := &instance{branch: -1, budget: sess.budget, cancel: cancel}
	instCtx := context.WithValue(context.WithValue(runCtx, sessionKey{}, sess), instanceKey{}, main)
	cfg := moduleConfig().
		WithStdout(io.MultiWriter(&stdout, live)).
		WithStderr(&stderr).
		WithName(sess.name)
	mod, err := rn.runtime.InstantiateModule(instCtx, compiled, cfg)
	if mod != nil {
		defer mod.Close(context.WithoutCancel(ctx))
	}
	var timeout *TimeoutError
	if cause := context.Cause(runCtx); errors.As(cause, &timeout) {
		logging.Log(logging.WARNING_LOG_LEVEL, "sandbox script timed out", logging.LogOptions{Params: map[string]any{"limit": rn.cfg.Timeout.String()}})
		return strings.TrimSpace(stdout.String()), timeout
	}
	if err != nil {
		params := map[string]any{"err": err.Error()}
		if msg := strings.TrimSpace(stderr.String()); msg != "" {
			logging.Log(logging.ERROR_LOG_LEVEL, "sandbox module instantiate failed", logging.LogOptions{Params: map[string]any{"err": err.Error(), "stderr": msg}})
			return stdout.String(), fmt.Errorf("%v: %s", err, msg)
		}
		logging.Log(logging.ERROR_LOG_LEVEL, "sandbox module instantiate failed", logging.LogOptions{Params: params})
		return stdout.String(), err
	}
	if cc, ok := rn.caller.(*host.CountingCaller); ok && cc.LastError() != nil {
		logging.Log(logging.WARNING_LOG_LEVEL, "sandbox tool call failed", logging.LogOptions{Params: map[string]any{"err": cc.LastError().Error()}})
		return stdout.String(), cc.LastError()
	}
	out := strings.TrimSpace(stdout.String())
	if out == "" && stderr.Len() > 0 {
		out = strings.TrimSpace(stderr.String())
	}
	return out, nil
}
