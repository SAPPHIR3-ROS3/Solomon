package test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/filelocks"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/runs"
	agentruntime "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/runtime"
	agenttools "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/tools"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/chatstore"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/llm"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/tooling"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/usage"
)

func pauseCommand(seconds int) string {
	if runtime.GOOS == "windows" {
		return fmt.Sprintf("Start-Sleep -Seconds %d", seconds)
	}
	return fmt.Sprintf("sleep %d", seconds)
}

func scriptCall(id, body string, options map[string]any) llm.AssistantToolCall {
	args := map[string]any{"intent": "script " + id, "source": "package main\nimport (\n\"fmt\"\n\"sdk\"\n)\nvar _ = sdk.Stat\nfunc main() {\n" + body + "\n}"}
	for key, value := range options {
		args[key] = value
	}
	raw, _ := json.Marshal(args)
	return llm.AssistantToolCall{ID: id, Name: "orchestrate", Arguments: string(raw)}
}

func slowScript(seconds int) string { return scriptWithCommand(pauseCommand(seconds), false) }

func scriptWithCommand(command string, host bool) string {
	return fmt.Sprintf("fmt.Println(\"first line\")\n_, err := sdk.ShellWithTimeout(%q, \"pause\", 300, %t)\nfmt.Println(\"last line\", err)", command, host)
}

func callRuntimeTool(t *testing.T, r *agentruntime.Runtime, name string, args map[string]any) (map[string]any, error) {
	t.Helper()
	args["intent"] = "test " + name
	raw, _ := json.Marshal(args)
	env := r.ToolEnvForTest()
	env.Agent = filelocks.Agent{ID: "main-agent", Name: "main"}
	env.Inbox = &runs.Inbox{}
	result, err := agenttools.Exec(t.Context(), env, "agent", tooling.Invocation{Name: name, Args: raw})
	if err != nil {
		return nil, err
	}
	data, _ := json.Marshal(result)
	var values map[string]any
	return values, json.Unmarshal(data, &values)
}

func scriptHeldUntilSecondTurn(t *testing.T, body string) (string, func()) {
	t.Helper()
	answer := make(chan struct{})
	finish := sync.OnceFunc(func() { close(answer) })
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { <-answer }))
	t.Cleanup(server.Close)
	t.Cleanup(finish)
	curl := "curl"
	if runtime.GOOS == "windows" {
		curl = "curl.exe"
	}
	turns := 0
	onTurn := func() {
		if turns++; turns == 2 {
			finish()
		}
	}
	command := curl + " -sS --noproxy 127.0.0.1 " + server.URL
	return fmt.Sprintf("if _, err := sdk.ShellWithTimeout(%q, \"wait for the second turn\", 300, true); err != nil { panic(err) }\n", command) + body, onTurn
}

func allowExecution(ctx context.Context, root string) context.Context {
	return usage.WithPolicy(ctx, usage.Policy{Level: "ask-execution", Root: root, Files: "workspace",
		Approve: func(context.Context, usage.Request) error { return nil }})
}

func TestBackgroundScriptDeliversItsResult(t *testing.T) {
	script, onTurn := scriptHeldUntilSecondTurn(t, `if err := sdk.WriteFile("made.txt", "made", "create the file"); err != nil { panic(err) }
fmt.Println("script output")`)
	backend := &turnScriptBackend{protocol: llm.ProtocolOpenAI, onTurn: onTurn, turns: []llm.AssistantTurnResult{
		{ToolCalls: []llm.AssistantToolCall{scriptCall("bg", script, map[string]any{"run_in_background": true})}},
		{Content: "nothing else to do"},
		{Content: "finished"},
	}}
	rt := newTurnLoopRuntime(t, backend, nil, nil)
	if err := rt.RunAgentTurnsForTest(allowExecution(t.Context(), rt.ProjRoot)); err != nil {
		t.Fatal(err)
	}
	messages := rt.Session.Messages
	var launch, completion chatstore.Message
	for _, message := range messages {
		if message.Role == "tool" {
			launch = message
		}
		if strings.HasPrefix(message.Content, "[run-completed]") {
			completion = message
		}
	}
	if !strings.Contains(launch.APIContent, `"runId"`) || strings.Contains(launch.APIContent, "script output") {
		t.Fatalf("the model must keep seeing the launch result: %q", launch.APIContent)
	}
	if !strings.Contains(launch.Content, `"sdk_tool_calls"`) || !strings.Contains(launch.Content, "made.txt") {
		t.Fatalf("the saved call lost its SDK calls: %q", launch.Content)
	}
	if !completion.GUIHidden || !strings.Contains(completion.Content, "script output") || strings.Contains(completion.Content, "sdk_tool_calls") {
		t.Fatalf("completion=%+v", completion)
	}
	if messages[len(messages)-1].Content != "finished" {
		t.Fatalf("last=%+v", messages[len(messages)-1])
	}
	if data, err := os.ReadFile(filepath.Join(rt.ProjRoot, "made.txt")); err != nil || string(data) != "made" {
		t.Fatalf("made.txt=%q err=%v", data, err)
	}
	if len(rt.Session.FileChanges) == 0 {
		t.Fatal("the edit made in the background is missing from the changes of the turn")
	}
}

func TestSlowScriptMovesToTheBackground(t *testing.T) {
	var promote func()
	defer agenttools.SetScriptPromotionForTest(func(now func()) { promote = now })()
	answer := make(chan struct{})
	finish := sync.OnceFunc(func() { close(answer) })
	// The command of the script lasts until this server answers it.
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		promote()
		<-answer
	}))
	defer server.Close()
	defer finish()
	curl := "curl"
	if runtime.GOOS == "windows" {
		curl = "curl.exe"
	}
	turns := 0
	backend := &turnScriptBackend{protocol: llm.ProtocolOpenAI, turns: []llm.AssistantTurnResult{
		{ToolCalls: []llm.AssistantToolCall{scriptCall("slow", scriptWithCommand(curl+" -sS --noproxy 127.0.0.1 "+server.URL, true), nil)}},
		{Content: "waiting"},
		{Content: "finished"},
	}, onTurn: func() {
		if turns++; turns == 2 {
			finish()
		}
	}}
	rt := newTurnLoopRuntime(t, backend, nil, nil)
	ctx := usage.WithPolicy(t.Context(), usage.Policy{Level: "ask-execution", Root: rt.ProjRoot, Files: "workspace",
		Approve: func(context.Context, usage.Request) error { return nil }})
	if err := rt.RunAgentTurnsForTest(ctx); err != nil {
		t.Fatal(err)
	}
	launch := rt.Session.Messages[2].APIContent
	for _, want := range []string{`"runId"`, "first line", "shell: pause"} {
		if !strings.Contains(launch, want) {
			t.Fatalf("missing %q in %q\nresult: %s", want, launch, rt.Session.Messages[2].Content)
		}
	}
	completion := rt.Session.Messages[len(rt.Session.Messages)-2]
	if !strings.HasPrefix(completion.Content, "[run-completed]") || !strings.Contains(completion.Content, "last line") {
		t.Fatalf("completion=%+v", completion)
	}
}

func TestActiveRunsAndRunLogs(t *testing.T) {
	rt := newTurnLoopRuntime(t, &turnScriptBackend{}, nil, nil)
	var ids []string
	for range runs.MaxBackground {
		var args map[string]any
		_ = json.Unmarshal([]byte(scriptCall("x", slowScript(60), map[string]any{"run_in_background": true}).Arguments), &args)
		result, err := callRuntimeTool(t, rt, "orchestrate", args)
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, result["runId"].(string))
	}
	var args map[string]any
	_ = json.Unmarshal([]byte(scriptCall("x", slowScript(60), map[string]any{"run_in_background": true}).Arguments), &args)
	if _, err := callRuntimeTool(t, rt, "orchestrate", args); err == nil || !strings.Contains(err.Error(), "already has 4") {
		t.Fatalf("fifth background script: %v", err)
	}
	if status, err := callRuntimeTool(t, rt, "activeRuns", map[string]any{"action": "status"}); err != nil || strings.Count(fmt.Sprint(status), "status:running") != runs.MaxBackground {
		t.Fatalf("status=%v err=%v", status, err)
	}
	deadline := time.Now().Add(30 * time.Second)
	for {
		logs, err := callRuntimeTool(t, rt, "runLogs", map[string]any{"runId": ids[0], "onlyNew": true})
		if err != nil {
			t.Fatal(err)
		}
		if logs["output"] == "first line" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("logs=%v", logs)
		}
		time.Sleep(50 * time.Millisecond)
	}
	if logs, err := callRuntimeTool(t, rt, "runLogs", map[string]any{"runId": ids[0], "onlyNew": true}); err != nil || logs["output"] != "" {
		t.Fatalf("second read=%v err=%v", logs, err)
	}
	if waited, err := callRuntimeTool(t, rt, "activeRuns", map[string]any{"action": "wait", "runId": ids[0], "seconds": 1}); err != nil || waited["timed_out"] != true {
		t.Fatalf("wait=%v err=%v", waited, err)
	}
	started := time.Now()
	stopped, err := callRuntimeTool(t, rt, "activeRuns", map[string]any{"action": "stop", "runId": ids[0]})
	if err != nil || stopped["run"].(map[string]any)["status"] != "stopped" || time.Since(started) > 10*time.Second {
		t.Fatalf("stop=%v err=%v after %s", stopped, err, time.Since(started))
	}
	if logs, err := callRuntimeTool(t, rt, "runLogs", map[string]any{"runId": ids[0]}); err != nil || logs["status"] != "stopped" || !strings.Contains(logs["output"].(string), "first line") {
		t.Fatalf("logs after the end=%v err=%v", logs, err)
	}
	if err := rt.Close(); err != nil {
		t.Fatal(err)
	}
	if status, err := callRuntimeTool(t, rt, "activeRuns", map[string]any{"action": "status"}); err != nil || strings.Contains(fmt.Sprint(status), "running") {
		t.Fatalf("runs survive Close: %v err=%v", status, err)
	}
}

func TestScriptLocksFollowTheRun(t *testing.T) {
	rt := newTurnLoopRuntime(t, &turnScriptBackend{}, nil, nil)
	root, err := filepath.EvalSymlinks(rt.ProjRoot)
	if err != nil {
		t.Fatal(err)
	}
	owner := func(path string) string {
		t.Helper()
		locks, err := filelocks.List(root)
		if err != nil {
			t.Fatal(err)
		}
		for _, lock := range locks {
			if lock.Exclusive && filepath.Base(lock.Path) == path {
				return lock.AgentID
			}
		}
		return ""
	}
	run := func(body string) {
		t.Helper()
		var args map[string]any
		_ = json.Unmarshal([]byte(scriptCall("locks", body, nil).Arguments), &args)
		if result, err := callRuntimeTool(t, rt, "orchestrate", args); err != nil {
			t.Fatal(err)
		} else if result["sdk_error"] != nil {
			t.Fatal(result["sdk_error"])
		}
	}
	run(`fmt.Println(sdk.LockFiles([]string{"kept.txt"}, 0, "keep it"))`)
	if got := owner("kept.txt"); got != "main-agent" {
		t.Fatalf("the lock did not pass to the agent: %q", got)
	}
	run(`fmt.Println(sdk.UnlockFiles([]string{"kept.txt"}, "free it"))`)
	if got := owner("kept.txt"); got != "" {
		t.Fatalf("a script could not free the lock of its agent: %q", got)
	}
	run(`fmt.Println(sdk.LockFiles([]string{"failed.txt"}, 0, "lock and fail")); panic("stop here")`)
	if got := owner("failed.txt"); got != "" {
		t.Fatalf("a failed script left its lock: %q", got)
	}
}

func TestStoppingTheTurnStopsBackgroundScripts(t *testing.T) {
	backend := &turnScriptBackend{protocol: llm.ProtocolOpenAI, turns: []llm.AssistantTurnResult{
		{ToolCalls: []llm.AssistantToolCall{scriptCall("long", slowScript(60), map[string]any{"run_in_background": true})}},
		{Content: "waiting"},
	}}
	rt := newTurnLoopRuntime(t, backend, nil, nil)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	started := time.Now()
	_ = rt.RunAgentTurnsForTest(ctx)
	if elapsed := time.Since(started); elapsed > 20*time.Second {
		t.Fatalf("the turn ended after %s", elapsed)
	}
	status, err := callRuntimeTool(t, rt, "activeRuns", map[string]any{"action": "status"})
	if err != nil || strings.Contains(fmt.Sprint(status), "running") {
		t.Fatalf("status=%v err=%v", status, err)
	}
}

func TestSubagentWaitsForItsBackgroundScript(t *testing.T) {
	script, onTurn := scriptHeldUntilSecondTurn(t, `fmt.Println("nested output")`)
	backend := &turnScriptBackend{protocol: llm.ProtocolOpenAI, onTurn: onTurn, turns: []llm.AssistantTurnResult{
		{ToolCalls: []llm.AssistantToolCall{scriptCall("nested", script, map[string]any{"run_in_background": true})}},
		{Content: "waiting"},
		{Content: "nested finished"},
	}}
	rt := newTurnLoopRuntime(t, backend, nil, nil)
	result, err := rt.RunSubagentToolForTest(allowExecution(t.Context(), rt.ProjRoot), agentruntime.NestedRunConfig{Task: "run it", Origin: chatstore.SubOriginParent, ProjectHex: rt.ProjHex, SysPrompt: "test"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(result.Output, "nested finished") {
		t.Fatalf("output=%q", result.Output)
	}
	last := backend.requests[len(backend.requests)-1].Messages
	if !strings.Contains(last[len(last)-1].Content, "nested output") {
		t.Fatalf("last message=%+v", last[len(last)-1])
	}
}
