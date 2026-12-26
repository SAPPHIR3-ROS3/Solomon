package tools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/filelocks"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/runs"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/approvalwait"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/isolation"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/llm/images"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/logging"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/sandbox/ipc"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/sandbox/parent"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/tooling"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/webaccess"
)

const (
	defaultScriptTimeout = 30 * time.Minute
	maxScriptTimeout     = 2 * time.Hour
	scriptStopGrace      = 30 * time.Second
	partialOutputLines   = 100
)

var newScriptPromotion = func(promote func()) *approvalwait.Budget {
	return approvalwait.NewBudget(time.Minute, promote)
}

var errScriptUnresponsive = errors.New("the script passed its time limit and did not stop by itself, so its worker was closed")

type scriptRun struct {
	env    *Env
	run    *runs.Run
	wasm   []byte
	limit  time.Duration
	result chan scriptResult

	mu       sync.Mutex
	settled  bool
	detached bool

	callsMu     sync.Mutex
	calls       []orchestrateCall
	sequence    map[int]int
	eventsMu    sync.Mutex
	attachMu    sync.Mutex
	attachments []images.Attachment
}

type scriptResult struct {
	value any
	err   error
}

func startScript(ctx context.Context, env *Env, wasm []byte, args orchestrateArgs) (any, error) {
	ctx, cancel := context.WithCancelCause(ctx)
	run, err := runs.Default.Start(runs.Spec{
		Kind: runs.Orchestrate, ProjectID: env.ProjHex, ChatID: runsChatID(env), Intent: args.Intent,
		Owner: env.Agent, Background: args.RunInBackground, Timeout: args.Timeout,
	}, cancel)
	if err != nil {
		cancel(err)
		return nil, err
	}
	s := &scriptRun{run: run, wasm: wasm, limit: args.Timeout, result: make(chan scriptResult, 1), detached: args.RunInBackground, sequence: map[int]int{}}
	s.env = s.scriptEnv(env)
	watchdog := approvalwait.NewBudget(args.Timeout+scriptStopGrace, func() { cancel(errScriptUnresponsive) })
	promote := make(chan struct{})
	promotion := newScriptPromotion(func() { close(promote) })
	ctx = approvalwait.With(webaccess.WithBackground(ctx, run.Background), func(waiting bool) {
		run.SetWaiting(waiting)
		for _, budget := range []*approvalwait.Budget{watchdog, promotion} {
			if waiting {
				budget.Pause()
			} else {
				budget.Resume()
			}
		}
	})
	watchdog.Start()
	if s.detached {
		env.Inbox.Begin()
	} else if env.Inbox != nil {
		promotion.Start()
	}
	go func() {
		defer cancel(nil)
		defer watchdog.Stop()
		defer promotion.Stop()
		value, err := s.execute(ctx)
		s.settle(value, err)
	}()
	if s.detached {
		return map[string]any{"ok": true, "status": runs.StatusRunning, "runId": run.ID, "timeout_minutes": int(args.Timeout.Minutes()),
			"note": "The script runs in the background. Its result is delivered to you when it ends, so do not wait for it: go on with other work, or end your answer and you are called again. When the user writes in the meantime you receive its progress with the message."}, nil
	}
	return s.wait(promote)
}

func (s *scriptRun) wait(promote <-chan struct{}) (any, error) {
	var retry <-chan struct{}
	for {
		select {
		case result := <-s.result:
			return result.value, result.err
		case <-promote:
			promote = nil
		case <-retry:
		}
		retry = runs.Default.Changed()
		if s.detach() {
			return s.progress(), nil
		}
	}
}

func (s *scriptRun) detach() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.settled || !s.run.Promote() {
		return false
	}
	s.detached = true
	s.env.Inbox.Begin()
	return true
}

func (s *scriptRun) progress() map[string]any {
	out := map[string]any{"ok": true, "status": runs.StatusRunning, "runId": s.run.ID, "running_calls": s.run.RunningCalls(),
		"note": "The script is still running, so it moved to the background. Do not start it again: its result is delivered to you when it ends, so do not wait for it: go on with other work, or end your answer and you are called again. When the user writes in the meantime you receive its progress with the message."}
	if lines, err := s.run.Log.Tail("", partialOutputLines, false, ""); err == nil && lines.Text != "" {
		out["output_so_far"] = lines.Text
	}
	return out
}

func (s *scriptRun) settle(value any, err error) {
	s.mu.Lock()
	s.settled = true
	detached := s.detached
	s.mu.Unlock()
	outcome := runs.Outcome{Status: runs.StatusDone}
	failure := ""
	if err != nil {
		failure = err.Error()
	} else if out, ok := value.(map[string]any); ok {
		failure, _ = out["error"].(string)
	}
	if failure != "" {
		outcome = runs.Outcome{Status: runs.StatusFailed, Reason: failure}
	}
	if errors.Is(err, errRunStopped) {
		outcome.Status = runs.StatusStopped
	}
	s.handOverLocks(outcome.Status == runs.StatusDone && !detached)
	if !detached {
		s.run.Finish(outcome)
		s.result <- scriptResult{value, err}
		return
	}
	if err != nil {
		value = map[string]any{"ok": false, "error": err.Error(), "output": s.partialOutput(), "sdk_tool_calls": s.recordedCalls()}
	}
	if out, ok := value.(map[string]any); ok {
		out["runId"] = s.run.ID
	}
	s.run.Finish(outcome)
	s.env.Inbox.Finish(runs.Message{
		Text:       fmt.Sprintf("[run-completed] Orchestrate run %s (%s) finished with status %s.", s.run.ID, s.run.Intent, outcome.Status),
		Result:     value,
		ToolCallID: s.env.ParentToolCallID,
	})
}

func (s *scriptRun) partialOutput() string {
	lines, _ := s.run.Log.Tail("", partialOutputLines, false, "")
	return lines.Text
}

func (s *scriptRun) handOverLocks(keep bool) {
	if s.env.Launcher.ID == "" {
		return
	}
	var err error
	if keep {
		err = filelocks.Transfer(s.run.Agent, s.env.Launcher)
	} else {
		_, err = filelocks.Release(s.run.Agent, nil)
	}
	if err != nil {
		logFileLockError(err)
	}
}

func (s *scriptRun) scriptEnv(env *Env) *Env {
	own := *env
	own.InBackground = s.run.Background
	if env.Agent.ID != "" {
		own.Launcher, own.Agent = env.Agent, s.run.Agent
	}
	if record, late := env.CheckpointRecordEdit, env.CheckpointRecordLateEdit; record != nil && late != nil {
		own.CheckpointRecordEdit = func(kind, path, renameTo string, content []byte) {
			if s.run.Background() {
				late(kind, path, renameTo, content)
				return
			}
			record(kind, path, renameTo, content)
		}
	}
	return &own
}

var errRunStopped = errors.New("the run was stopped")

func (s *scriptRun) execute(ctx context.Context) (any, error) {
	ctx, closeShellBatch := isolation.BeginShellBatch(ctx)
	defer closeShellBatch()
	options := parent.Options{Mode: deferredExecMode(s.env), Timeout: s.limit, Output: func(text string) { _, _ = s.run.Log.Write([]byte(text)) }}
	done, err := parent.RunScript(ctx, s.wasm, options, s.call)
	if err != nil {
		logging.Log(logging.WARNING_LOG_LEVEL, "orchestrate sandbox run failed", logging.LogOptions{Params: map[string]any{"err": err.Error()}})
		if cause := context.Cause(ctx); errors.Is(cause, runs.ErrStoppedByAgent) || errors.Is(cause, runs.ErrChatStopped) || errors.Is(cause, runs.ErrTurnEnded) || errors.Is(cause, runs.ErrShutdown) {
			return nil, fmt.Errorf("%w: %w", errRunStopped, cause)
		} else if errors.Is(cause, errScriptUnresponsive) {
			return nil, cause
		}
		return nil, err
	}
	return s.output(done), nil
}

func (s *scriptRun) call(ctx context.Context, name string, args json.RawMessage) (json.RawMessage, error) {
	branch := parent.Branch(ctx)
	s.callsMu.Lock()
	index := len(s.calls)
	s.sequence[branch]++
	call := orchestrateCall{ID: fmt.Sprintf("%s/sdk/%d", s.env.ParentToolCallID, s.sequence[branch]), Name: name, Arguments: args}
	if branch > 0 {
		call.Branch = new(int)
		*call.Branch = branch - 1
		call.ID = fmt.Sprintf("%s/sdk/b%d/%d", s.env.ParentToolCallID, branch-1, s.sequence[branch])
	}
	inv := tooling.Invocation{Name: name, Args: args, ToolCallID: call.ID}
	s.calls = append(s.calls, call)
	s.callsMu.Unlock()
	intent, _ := tooling.ToolIntent(args)
	s.run.BeginCall(call.ID, name, intent)
	defer s.run.EndCall(call.ID)
	if name != "shell" && s.env.DeferredToolStart != nil {
		s.eventsMu.Lock()
		s.env.DeferredToolStart(inv)
		s.eventsMu.Unlock()
	}
	result, callErr := orchestrateHostCall(ctx, s.env, inv, func(found []images.Attachment) {
		s.attachMu.Lock()
		defer s.attachMu.Unlock()
		s.attachments = append(s.attachments, found...)
	})
	if callErr != nil {
		result, _ = json.Marshal(map[string]any{"error": callErr.Error()})
	}
	failure := orchestrationCallFailure(name, result, callErr)
	s.callsMu.Lock()
	s.calls[index].Result = result
	s.calls[index].failure = failure
	s.callsMu.Unlock()
	if failure != "" {
		_, _ = fmt.Fprintf(s.run.Log, "[sdk.%s failed] %s\n", name, failure)
	}
	if name != "shell" && s.env.DeferredToolResult != nil {
		s.eventsMu.Lock()
		s.env.DeferredToolResult(inv, result, callErr)
		s.eventsMu.Unlock()
	}
	return result, callErr
}

func (s *scriptRun) recordedCalls() []orchestrateCall {
	s.callsMu.Lock()
	defer s.callsMu.Unlock()
	return slices.Clone(s.calls)
}

func (s *scriptRun) output(done ipc.RunDone) map[string]any {
	recorded := s.recordedCalls()
	s.attachMu.Lock()
	collected := slices.Clone(s.attachments)
	s.attachMu.Unlock()
	out := map[string]any{
		"ok":             done.Error == "",
		"tool_calls":     done.ToolCalls,
		"sdk_tool_calls": recorded,
		"duration_ms":    done.DurationMs,
	}
	if strings.TrimSpace(done.Output) != "" {
		out["output"] = done.Output
	}
	if done.Error != "" {
		out["error"] = done.Error
	}
	for _, call := range recorded {
		if call.failure != "" {
			count, _ := out["failed_sdk_calls"].(int)
			out["failed_sdk_calls"] = count + 1
			if count == 0 {
				out["sdk_error"] = call.failure
			}
		}
	}
	if notices := callNotices(recorded); len(notices) > 0 {
		out["notices"] = notices
	}
	if len(collected) > 0 {
		out[images.ToolAttachmentsKey] = collected
		vision, previews := 0, 0
		for _, a := range collected {
			if a.PresentationOnly {
				previews++
			} else {
				vision++
			}
		}
		if vision > 0 {
			out["images_attached"] = vision
		}
		if previews > 0 {
			out["media_previews"] = previews
		}
	}
	return out
}

func runsChatID(env *Env) string {
	if env.RunsChatID != nil {
		return env.RunsChatID()
	}
	return env.ChatID
}
