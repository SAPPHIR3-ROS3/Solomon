package run

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/approvalwait"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/sandbox/host"
	"github.com/tetratelabs/wazero"
)

const (
	MaxActiveBranches    = 8
	MaxBranches          = 256
	ParallelMaxToolCalls = 1024
)

type branchResult struct {
	Value  json.RawMessage `json:"value,omitempty"`
	Error  string          `json:"error,omitempty"`
	Output string          `json:"output,omitempty"`
}

func (s *session) fork(ctx context.Context, main *instance, raw json.RawMessage, hash [sha256.Size]byte) []byte {
	var args struct {
		N int `json:"n"`
	}
	if err := json.Unmarshal(raw, &args); err != nil {
		return host.Respond(nil, err)
	}
	if args.N < 1 || args.N > MaxBranches {
		return host.Respond(nil, fmt.Errorf("sdk.Parallel needs between 1 and %d branches, got %d", MaxBranches, args.N))
	}
	if s.shared.holds(main) {
		return host.Respond(nil, errors.New("unlock shared keys before calling sdk.Parallel"))
	}
	if counter, ok := s.caller.(*host.CountingCaller); ok {
		counter.Raise(ParallelMaxToolCalls)
	}
	s.forks++
	replay := s.log[:len(s.log):len(s.log)]
	results := make([]branchResult, args.N)
	slots := make(chan struct{}, MaxActiveBranches)
	var wg sync.WaitGroup
	for i := range args.N {
		select {
		case slots <- struct{}{}:
		case <-ctx.Done():
			results[i].Error = context.Cause(ctx).Error()
			continue
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer func() { <-slots }()
			results[i] = s.runBranch(ctx, i, replay, hash)
		}()
	}
	wg.Wait()
	for i, result := range results {
		if result.Output != "" {
			fmt.Fprintf(s.stdout, "[branch %d]\n%s\n", i, result.Output)
		}
	}
	return respondJSON(map[string]any{"results": results})
}

func (s *session) runBranch(ctx context.Context, index int, replay []logEntry, hash [sha256.Size]byte) branchResult {
	branchCtx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	inst := &instance{
		branch:   index,
		replay:   replay,
		forkHash: hash,
		stdout:   &gate{live: &branchLines{out: s.live, prefix: fmt.Sprintf("[branch %d] ", index)}},
		stderr:   &gate{},
		parent:   s.budget,
		cancel:   cancel,
	}
	inst.budget = approvalwait.NewBudget(s.limit, func() {
		cancel(&TimeoutError{Scope: fmt.Sprintf("branch %d", index), Limit: s.limit})
	})
	defer inst.budget.Stop()
	defer s.shared.releaseAll(inst)
	cfg := wazero.NewModuleConfig().
		WithStdout(inst.stdout).
		WithStderr(inst.stderr).
		WithName(fmt.Sprintf("%s-fork-%d-branch-%d", s.name, s.forks, index))
	mod, err := s.runtime.InstantiateModule(context.WithValue(branchCtx, instanceKey{}, inst), s.compiled, cfg)
	if mod != nil {
		_ = mod.Close(context.WithoutCancel(ctx))
	}
	result := branchResult{Output: strings.TrimSpace(inst.stdout.String())}
	switch {
	case inst.result != nil:
		result.Value, result.Error = inst.result.Value, inst.result.Error
	case inst.failure != nil:
		result.Error = inst.failure.Error()
	case branchCtx.Err() != nil:
		result.Error = context.Cause(branchCtx).Error()
	case err != nil:
		result.Error = err.Error()
		if msg := strings.TrimSpace(inst.stderr.String()); msg != "" {
			result.Error += ": " + msg
		}
	default:
		result.Error = "branch finished without returning a result"
	}
	return result
}
