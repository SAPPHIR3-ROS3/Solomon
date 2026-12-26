package test

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/filelocks"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/runs"
	agenttools "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/tools"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/approvalwait"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/tooling"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/usage"
)

func TestApprovalAfterTheLimitDoesNotFireItAgain(t *testing.T) {
	t.Parallel()
	fired := make(chan struct{}, 2)
	budget := approvalwait.NewBudget(time.Millisecond, func() { fired <- struct{}{} })
	budget.Start()
	<-fired
	budget.Pause()
	budget.Resume()
	select {
	case <-fired:
		t.Fatal("the limit fired twice")
	case <-time.After(200 * time.Millisecond):
	}
}

func TestBackgroundScriptPausesUntilTheUserAnswers(t *testing.T) {
	rt := newTurnLoopRuntime(t, &turnScriptBackend{}, nil, nil)
	asked, answer := make(chan struct{}), make(chan struct{})
	ctx := usage.WithPolicy(t.Context(), usage.Policy{Level: "ask-execution", Root: rt.ProjRoot, Files: "workspace",
		Approve: func(ctx context.Context, _ usage.Request) error {
			defer approvalwait.Begin(ctx)()
			close(asked)
			select {
			case <-answer:
				return nil
			case <-ctx.Done():
				return ctx.Err()
			}
		}})
	env := rt.ToolEnvForTest()
	env.Agent = filelocks.Agent{ID: "main-agent", Name: "main"}
	env.Inbox = &runs.Inbox{}
	call := func(name string, args map[string]any) map[string]any {
		t.Helper()
		args["intent"] = "test " + name
		raw, _ := json.Marshal(args)
		result, err := agenttools.Exec(ctx, env, "agent", tooling.Invocation{Name: name, Args: raw})
		if err != nil {
			t.Fatal(err)
		}
		data, _ := json.Marshal(result)
		var values map[string]any
		if err := json.Unmarshal(data, &values); err != nil {
			t.Fatal(err)
		}
		return values
	}
	var args map[string]any
	_ = json.Unmarshal([]byte(scriptCall("ask", scriptWithCommand("echo allowed", true), map[string]any{"run_in_background": true}).Arguments), &args)
	id := call("orchestrate", args)["runId"]
	status := func() map[string]any {
		t.Helper()
		return call("activeRuns", map[string]any{"action": "status", "runId": id})["runs"].([]any)[0].(map[string]any)
	}
	<-asked
	before := status()
	if before["awaitingApproval"] != true || before["status"] != runs.StatusRunning {
		t.Fatalf("status=%v", before)
	}
	waited := make(chan map[string]any, 1)
	go func() {
		waited <- call("activeRuns", map[string]any{"action": "wait", "runId": id, "seconds": 1})
	}()
	select {
	case result := <-waited:
		t.Fatalf("the wait ended while the script was paused: %v", result)
	case <-time.After(2500 * time.Millisecond):
	}
	if after := status(); after["seconds"] != before["seconds"] || fmt.Sprint(after["runningCalls"]) != fmt.Sprint(before["runningCalls"]) {
		t.Fatalf("the time passed during the approval: %v, then %v", before, after)
	}
	close(answer)
	<-waited
	if _, err := env.Inbox.Take(t.Context(), true); err != nil {
		t.Fatal(err)
	}
	if ended := status(); ended["status"] != runs.StatusDone || ended["awaitingApproval"] != nil {
		t.Fatalf("status=%v", ended)
	}
}
