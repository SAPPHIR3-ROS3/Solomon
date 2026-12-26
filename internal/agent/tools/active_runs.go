package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/runs"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/approvalwait"
	"github.com/openai/openai-go/v2"
)

const (
	defaultRunWait   = 60
	maxRunWait       = 600
	runStopWait      = 15 * time.Second
	defaultLogLines  = 100
	maxLogLines      = 2000
	stoppedLogLines  = 20
	activeRunsText   = "Inspect and control the background work of this chat: orchestrate scripts and shell processes (dev servers, watchers) started with run_in_background or sdk.StartShell, and scripts that moved to the background. status shows one run, or all of yours without runId, with elapsed time, calls in progress and ports. awaitingApproval means the run is paused until the user answers a permission request: its time does not pass, so do not stop it or start it again. wait blocks until the run ends, or any run without runId, for at most seconds (default 60, max 600); do not wait for a dev server to end, nor for a background script when you have nothing else to do: end your answer instead. stop ends the run and every process it started. The result of a background script is delivered to you by itself: never start the script again to get it."
	runLogsText      = "Read the output of a run listed by activeRuns, also after it ended. Returns the last lines (default 100), its status and, once it ended, exit code and reason. onlyNew returns only what was written since your previous read; contains keeps the lines with that text, ignoring case. Logs keep the newest 10 MB."
	activeRunsAction = "status, wait or stop"
)

func signatureActiveRuns(action, runId string, seconds int, intent string) {}

func signatureRunLogs(runId string, lines int, onlyNew bool, contains, intent string) {}

var (
	activeRunsDump = toolDump{"activeRuns", activeRunsText, signatureActiveRuns}
	runLogsDump    = toolDump{"runLogs", runLogsText, signatureRunLogs}
)

func activeRunsOpenAI() openai.ChatCompletionToolUnionParam {
	return nativeToolUnion("activeRuns", activeRunsText, map[string]any{
		"action":  map[string]any{"type": "string", "enum": []string{"status", "wait", "stop"}, "description": activeRunsAction},
		"runId":   map[string]any{"type": "string", "description": "Run to act on. Required by stop"},
		"seconds": map[string]any{"type": "integer", "minimum": 1, "maximum": maxRunWait, "description": "Longest wait, default 60"},
	}, []string{"action"})
}

func runLogsOpenAI() openai.ChatCompletionToolUnionParam {
	return nativeToolUnion("runLogs", runLogsText, map[string]any{
		"runId":    map[string]any{"type": "string", "description": "Run ID from orchestrate, sdk.StartShell or activeRuns"},
		"lines":    map[string]any{"type": "integer", "minimum": 1, "maximum": maxLogLines, "description": "Number of last lines, default 100"},
		"onlyNew":  map[string]any{"type": "boolean", "description": "Only output written since your previous read of this run"},
		"contains": map[string]any{"type": "string", "description": "Keep only lines with this text"},
	}, []string{"runId"})
}

func execActiveRuns(ctx context.Context, env *Env, raw json.RawMessage) (any, error) {
	args := struct {
		Action  string `json:"action"`
		RunID   string `json:"runId"`
		Seconds int    `json:"seconds"`
	}{Seconds: defaultRunWait}
	if err := json.Unmarshal(raw, &args); err != nil {
		return nil, err
	}
	if args.Seconds < 1 || args.Seconds > maxRunWait {
		return nil, fmt.Errorf("activeRuns: seconds must be between 1 and %d", maxRunWait)
	}
	project, chat := env.ProjHex, runsChatID(env)
	if args.RunID == "" {
		switch args.Action {
		case "status":
			return runList(runs.Default.List(project, chat, env.Agent)), nil
		case "wait":
			return waitForAnyRun(ctx, env.Inbox, runs.Default.List(project, chat, env.Agent), time.Duration(args.Seconds)*time.Second)
		case "stop":
			return nil, fmt.Errorf("activeRuns: stop needs a runId")
		}
		return nil, fmt.Errorf("activeRuns: action must be %s", activeRunsAction)
	}
	run, err := runs.Default.Find(project, chat, args.RunID, env.Agent)
	if err != nil {
		return nil, err
	}
	switch args.Action {
	case "status":
	case "wait":
		return waitForAnyRun(ctx, env.Inbox, []*runs.Run{run}, time.Duration(args.Seconds)*time.Second)
	case "stop":
		run.MarkTold()
		wait, cancel := context.WithTimeout(ctx, runStopWait)
		defer cancel()
		if err := run.StopAndWait(wait, runs.ErrStoppedByAgent); err != nil {
			return nil, fmt.Errorf("run %s was told to stop but is still ending: %w", run.ID, err)
		}
		return withLastLines(run), nil
	default:
		return nil, fmt.Errorf("activeRuns: action must be %s", activeRunsAction)
	}
	return runList([]*runs.Run{run}), nil
}

func runList(found []*runs.Run) map[string]any {
	list := make([]runs.Info, 0, len(found))
	for _, run := range found {
		info := run.Info()
		if info.Status != runs.StatusRunning {
			run.MarkTold()
		}
		list = append(list, info)
	}
	return map[string]any{"runs": list, "count": len(list)}
}

func withLastLines(run *runs.Run) map[string]any {
	out := map[string]any{"run": run.Info()}
	if lines, err := run.Log.Tail("", stoppedLogLines, false, ""); err == nil && lines.Text != "" {
		out["last_output"] = lines.Text
	}
	return out
}

func waitForAnyRun(ctx context.Context, inbox *runs.Inbox, watched []*runs.Run, limit time.Duration) (any, error) {
	var running []*runs.Run
	for _, run := range watched {
		if run.Outcome().Status == runs.StatusRunning {
			running = append(running, run)
		}
	}
	if len(running) == 0 {
		return runList(watched), nil
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	expired := make(chan struct{})
	defer pauseWhileAllWait(running, limit, func() { close(expired) })()
	ended := make(chan struct{}, len(running))
	for _, run := range running {
		go func() {
			select {
			case <-run.Done():
				ended <- struct{}{}
			case <-ctx.Done():
			}
		}()
	}
	select {
	case <-ended:
		return runList(watched), nil
	case <-inbox.Posted():
		out := runList(watched)
		out["note"] = "The wait ended early because the user wrote a message, which follows."
		return out, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-expired:
	}
	out := runList(watched)
	out["timed_out"] = true
	return out, nil
}

func pauseWhileAllWait(running []*runs.Run, limit time.Duration, expire func()) func() {
	budget := approvalwait.NewBudget(limit, expire)
	var mu sync.Mutex
	waiting := 0
	var release []func()
	for _, run := range running {
		release = append(release, run.OnWaiting(func(started bool) {
			mu.Lock()
			defer mu.Unlock()
			if started {
				if waiting++; waiting == len(running) {
					budget.Pause()
				}
				return
			}
			if waiting == len(running) {
				budget.Resume()
			}
			waiting--
		}))
	}
	budget.Start()
	return func() {
		budget.Stop()
		for _, stop := range release {
			stop()
		}
	}
}

func execRunLogs(env *Env, raw json.RawMessage) (any, error) {
	args := struct {
		RunID    string `json:"runId"`
		Lines    int    `json:"lines"`
		OnlyNew  bool   `json:"onlyNew"`
		Contains string `json:"contains"`
	}{Lines: defaultLogLines}
	if err := json.Unmarshal(raw, &args); err != nil {
		return nil, err
	}
	if args.Lines < 1 || args.Lines > maxLogLines {
		return nil, fmt.Errorf("runLogs: lines must be between 1 and %d", maxLogLines)
	}
	args.RunID = strings.TrimSpace(args.RunID)
	project, chat := env.ProjHex, runsChatID(env)
	var log *runs.Log
	var info runs.Info
	run, err := runs.Default.Find(project, chat, args.RunID, env.Agent)
	if err == nil {
		log, info = run.Log, run.Info()
	} else if saved, details, ok := runs.SavedLog(project, chat, args.RunID); ok && len(env.Agent.Ancestors) == 0 {
		log, info = saved, details
	} else {
		return nil, err
	}
	lines, err := log.Tail(env.Agent.ID, args.Lines, args.OnlyNew, args.Contains)
	if err != nil {
		return nil, fmt.Errorf("read the log of run %s: %w", args.RunID, err)
	}
	out := map[string]any{"runId": info.RunID, "status": info.Status, "output": lines.Text, "lines": lines.Shown}
	if lines.Matched > lines.Shown {
		out["earlier_lines"] = lines.Matched - lines.Shown
	}
	if lines.Dropped {
		out["note"] = "Older output was dropped: the log keeps the newest 10 MB."
	}
	if info.Status != runs.StatusRunning {
		if info.ExitCode != nil {
			out["exitCode"] = *info.ExitCode
		}
		if info.Reason != "" {
			out["reason"] = info.Reason
		}
	}
	return out, nil
}
