package run

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sync"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/approvalwait"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/sandbox/host"
	"github.com/tetratelabs/wazero"
)

const (
	parallelTool   = "__parallel"
	branchDoneTool = "__branch_done"
	sharedTool     = "__shared"
)

type TimeoutError struct {
	Scope string
	Limit time.Duration
}

func (e *TimeoutError) Error() string {
	return fmt.Sprintf("%s timed out after %s (time spent waiting for approvals is not counted)", e.Scope, e.Limit)
}

type logEntry struct {
	hash [sha256.Size]byte
	resp []byte
}

type instanceKey struct{}

type instance struct {
	branch   int
	replay   []logEntry
	forkHash [sha256.Size]byte
	pos      int
	forked   bool
	stdout   *gate
	stderr   *gate
	budget   *approvalwait.Budget
	parent   *approvalwait.Budget
	cancel   context.CancelCauseFunc
	result   *branchResult
	failure  error
}

func (inst *instance) onWait(waiting bool) {
	for _, b := range []*approvalwait.Budget{inst.budget, inst.parent} {
		if b == nil {
			continue
		}
		if waiting {
			b.Pause()
		} else {
			b.Resume()
		}
	}
}

type session struct {
	runtime  wazero.Runtime
	compiled wazero.CompiledModule
	name     string
	caller   host.ToolCaller
	shared   *sharedStore
	budget   *approvalwait.Budget
	stdout   *bytes.Buffer
	live     io.Writer
	limit    time.Duration
	log      []logEntry
	forks    int
}

func (s *session) handle(ctx context.Context, req []byte) []byte {
	inst, _ := ctx.Value(instanceKey{}).(*instance)
	if inst == nil {
		return host.Respond(nil, errors.New("sandbox rpc outside a script instance"))
	}
	hash := sha256.Sum256(req)
	if inst.branch >= 0 && !inst.forked {
		return s.replay(inst, hash)
	}
	resp := s.dispatch(ctx, inst, req, hash)
	if inst.branch < 0 {
		s.log = append(s.log, logEntry{hash: hash, resp: resp})
	}
	return resp
}

func (s *session) replay(inst *instance, hash [sha256.Size]byte) []byte {
	if inst.pos < len(inst.replay) {
		entry := inst.replay[inst.pos]
		if entry.hash != hash {
			return inst.diverge()
		}
		inst.pos++
		return entry.resp
	}
	if hash != inst.forkHash {
		return inst.diverge()
	}
	inst.forked = true
	inst.stdout.open()
	inst.stderr.open()
	inst.budget.Start()
	return respondJSON(map[string]int{"branch": inst.branch})
}

func (inst *instance) diverge() []byte {
	inst.failure = fmt.Errorf("branch %d diverged from the main script while replaying the code before sdk.Parallel", inst.branch)
	inst.cancel(inst.failure)
	return host.Respond(nil, inst.failure)
}

func (s *session) dispatch(ctx context.Context, inst *instance, req []byte, hash [sha256.Size]byte) []byte {
	tool, args, err := host.DecodeRequest(req)
	if err != nil {
		return host.Respond(nil, err)
	}
	switch tool {
	case parallelTool:
		if inst.branch >= 0 {
			return host.Respond(nil, errors.New("sdk.Parallel cannot be called inside a branch"))
		}
		return s.fork(ctx, inst, args, hash)
	case branchDoneTool:
		if inst.branch < 0 {
			return host.Respond(nil, errors.New("branch result reported outside sdk.Parallel"))
		}
		var result branchResult
		if err := json.Unmarshal(args, &result); err != nil {
			return host.Respond(nil, err)
		}
		inst.result = &result
		return host.Respond(nil, nil)
	case sharedTool:
		value, err := s.shared.handle(ctx, inst, args)
		if err != nil {
			return host.Respond(nil, err)
		}
		return respondJSON(value)
	}
	callCtx := host.WithWaitHook(host.WithBranch(ctx, inst.branch+1), inst.onWait)
	return host.Respond(s.caller.Call(callCtx, tool, args))
}

func respondJSON(value any) []byte {
	raw, err := json.Marshal(value)
	return host.Respond(raw, err)
}

type gate struct {
	mu     sync.Mutex
	opened bool
	buf    bytes.Buffer
	live   io.Writer
}

const maxBranchOutput = 1 << 20

func (g *gate) open() {
	g.mu.Lock()
	g.opened = true
	g.mu.Unlock()
}

func (g *gate) Write(p []byte) (int, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.opened && g.live != nil {
		_, _ = g.live.Write(p)
	}
	if g.opened && g.buf.Len() < maxBranchOutput {
		g.buf.Write(p[:min(len(p), maxBranchOutput-g.buf.Len())])
	}
	return len(p), nil
}

func (g *gate) String() string {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.buf.String()
}
