package test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/filelocks"
	agentruntime "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/runtime"
	. "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/tools"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/chatstore"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/llm"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/tooling"
)

func lockingAgent(root, id string, ancestors ...string) *Env {
	env, _ := sharedAgent(root)
	env.Agent = filelocks.Agent{ID: id, Name: "chat " + id, Ancestors: ancestors}
	return env
}

func callLocked(env *Env, tool string, args map[string]any) (map[string]any, error) {
	args["intent"] = "test " + tool
	raw, _ := json.Marshal(args)
	result, err := Exec(context.Background(), env, "agent", tooling.Invocation{Name: tool, Args: raw})
	if err != nil {
		return nil, err
	}
	data, _ := json.Marshal(result)
	var values map[string]any
	return values, json.Unmarshal(data, &values)
}

func TestFileLocksKeepOtherAgentsAway(t *testing.T) {
	root := sharedProject(t)
	setSolomonHome(t, t.TempDir())
	if err := os.WriteFile(filepath.Join(root, "a.txt"), []byte("one two\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	first, second, child := lockingAgent(root, "first"), lockingAgent(root, "second"), lockingAgent(root, "child", "first")
	must := func(env *Env, tool string, args map[string]any) map[string]any {
		t.Helper()
		result, err := callLocked(env, tool, args)
		if err != nil {
			t.Fatal(err)
		}
		return result
	}
	refused := func(env *Env, tool string, args map[string]any) {
		t.Helper()
		if _, err := callLocked(env, tool, args); err == nil || !strings.Contains(err.Error(), "chat first") {
			t.Fatalf("expected a refusal naming the holder, got %v", err)
		}
	}
	lock := func(paths ...string) map[string]any { return map[string]any{"action": "lock", "paths": paths} }

	must(first, "fileLock", lock("a.txt", "folder"))
	refused(second, "editFile", map[string]any{"path": "a.txt", "oldString": "one", "newString": "1"})
	refused(second, "editFile", map[string]any{"path": "folder/new.txt", "oldString": "", "newString": "x"})
	refused(second, "fileLock", lock("a.txt"))
	if runtime.GOOS != "windows" {
		refused(second, "shell", map[string]any{"command": "echo x > a.txt"})
	}
	must(first, "editFile", map[string]any{"path": "a.txt", "oldString": "one", "newString": "1"})
	must(child, "editFile", map[string]any{"path": "a.txt", "oldString": "two", "newString": "2"})

	listed := must(second, "fileLock", map[string]any{"action": "list"})
	if data, _ := json.Marshal(listed); !strings.Contains(string(data), `"path":"a.txt"`) || !strings.Contains(string(data), `"mine":false`) {
		t.Fatalf("list=%s", data)
	}
	must(second, "fileLock", map[string]any{"action": "unlock"})
	refused(second, "editFile", map[string]any{"path": "a.txt", "oldString": "1", "newString": "one"})

	go func() {
		time.Sleep(300 * time.Millisecond)
		_, _ = callLocked(first, "fileLock", map[string]any{"action": "unlock", "paths": []string{"a.txt"}})
	}()
	must(second, "fileLock", map[string]any{"action": "lock", "paths": []string{"a.txt"}, "waitSeconds": 30})
	must(second, "editFile", map[string]any{"path": "a.txt", "oldString": "1", "newString": "one"})
	if _, err := callLocked(first, "fileLock", lock(".")); err == nil {
		t.Fatal("the whole project was locked")
	}
}

func TestFileLocksWarnAboutSharedFiles(t *testing.T) {
	root := sharedProject(t)
	setSolomonHome(t, t.TempDir())
	path := filepath.Join(root, "a.txt")
	if err := os.WriteFile(path, []byte("one two\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	first, second := lockingAgent(root, "first"), lockingAgent(root, "second")
	result, err := callLocked(first, "editFile", map[string]any{"path": "a.txt", "oldString": "one", "newString": "1"})
	if err != nil || result["notice"] != nil {
		t.Fatalf("result=%v err=%v", result, err)
	}
	for name, args := range map[string]map[string]any{
		"overwrite": {"path": "a.txt", "oldString": "", "newString": "all mine"},
		"delete":    {"path": "a.txt", "delete": true},
		"rename":    {"path": "a.txt", "renameTo": "b.txt"},
	} {
		if _, err := callLocked(second, "editFile", args); err == nil || !strings.Contains(err.Error(), "chat first") {
			t.Fatalf("%s: err=%v", name, err)
		}
	}
	result, err = callLocked(second, "editFile", map[string]any{"path": "a.txt", "oldString": "two", "newString": "2"})
	if err != nil || !strings.Contains(fmt.Sprint(result["notice"]), "chat first") {
		t.Fatalf("result=%v err=%v", result, err)
	}
	if text, _ := os.ReadFile(path); string(text) != "1 2\n" {
		t.Fatalf("text=%q", text)
	}
	if _, err := callLocked(second, "fileLock", map[string]any{"action": "lock", "paths": []string{"a.txt"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := callLocked(second, "editFile", map[string]any{"path": "a.txt", "oldString": "", "newString": "all mine"}); err != nil {
		t.Fatal(err)
	}
}

func TestFileLocksOfStoppedAgentsAreDropped(t *testing.T) {
	home, path := t.TempDir(), filepath.Join(t.TempDir(), "a.txt")
	setSolomonHome(t, home)
	agent := filelocks.Agent{ID: "current", Name: "current"}
	if err := filelocks.Acquire(t.Context(), agent, []string{path}, "own", 0); err != nil {
		t.Fatal(err)
	}
	store := filepath.Join(home, "run", "file-locks.json")
	data, err := os.ReadFile(store)
	if err != nil {
		t.Fatal(err)
	}
	var saved []filelocks.Lock
	if err := json.Unmarshal(data, &saved); err != nil || len(saved) != 1 {
		t.Fatalf("saved=%s err=%v", data, err)
	}
	stopped, expired := saved[0], saved[0]
	stopped.AgentID, stopped.Process = "stopped", "another start time"
	expired.AgentID, expired.Expires = "expired", time.Now().Add(-time.Second)
	data, _ = json.Marshal([]filelocks.Lock{stopped, expired})
	if err := os.WriteFile(store, data, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := filelocks.Check(agent, []string{path}); err != nil {
		t.Fatal(err)
	}
}

type lockingBackend struct {
	lifecycleBackend
	t     *testing.T
	root  string
	tools []string
}

func (b *lockingBackend) StreamTurn(_ context.Context, req llm.TurnRequest, _ io.Writer, _ llm.StreamOpts) (llm.AssistantTurnResult, error) {
	call := func(name string, args map[string]any) (llm.AssistantTurnResult, error) {
		args["intent"] = "exercise file locks"
		raw, _ := json.Marshal(args)
		return llm.AssistantTurnResult{ToolCalls: []llm.AssistantToolCall{{ID: fmt.Sprintf("call-%d", len(b.tools)), Name: name, Arguments: string(raw)}}}, nil
	}
	script := func(body string) (llm.AssistantTurnResult, error) {
		return call("orchestrate", map[string]any{"source": "package main\nimport (\"fmt\"; \"sdk\")\nfunc main() {\n" + body + "\nfmt.Println(\"done\")\n}"})
	}
	last := req.Messages[len(req.Messages)-1]
	if last.Role == "tool" {
		b.tools = append(b.tools, last.Content)
	}
	if strings.HasPrefix(req.Messages[0].Content, "child") {
		if last.Role != "tool" {
			return script(`if err := sdk.ReplaceInFile("a.txt", "one", "1", "edit the parent's file"); err != nil { panic(err) }`)
		}
		return llm.AssistantTurnResult{Content: "child complete"}, nil
	}
	switch len(b.tools) {
	case 0:
		return script(`if err := sdk.LockFiles([]string{"a.txt"}, 0, "reserve the file"); err != nil { panic(err) }`)
	case 1:
		return call("subagent", map[string]any{"task": "child"})
	}
	locks, err := filelocks.List(b.root)
	if err != nil || len(locks) != 1 || !locks[0].Exclusive || locks[0].Agent != "parent chat" {
		b.t.Errorf("locks during the turn: %+v err=%v", locks, err)
	}
	return llm.AssistantTurnResult{Content: "parent complete"}, nil
}

func TestFileLocksFollowTheRunningAgents(t *testing.T) {
	root := canonicalTempDir(t)
	setSolomonHome(t, t.TempDir())
	path := filepath.Join(root, "a.txt")
	if err := os.WriteFile(path, []byte("one\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	provider := &config.Provider{Name: "test", AuthKind: config.AuthKindAPIKey, APIKey: "key"}
	cfg := &config.Root{Current: config.Current{Provider: "test", Model: "test-model"}, Providers: map[string]*config.Provider{"test": provider}}
	r := agentruntime.NewTestRuntime(cfg, provider, "file-locks", root, &chatstore.Session{ID: "chat", Title: "parent chat", Messages: []chatstore.Message{{Role: "user", Content: "parent"}}}, io.Discard)
	backend := &lockingBackend{t: t, root: root}
	r.Backend = backend
	if err := r.RunAgentTurnsForTest(t.Context()); err != nil {
		t.Fatal(err)
	}
	if text, _ := os.ReadFile(path); string(text) != "1\n" {
		t.Fatalf("text=%q results=%v", text, backend.tools)
	}
	if locks, err := filelocks.List(root); err != nil || len(locks) != 0 {
		t.Fatalf("locks after the turn: %+v err=%v", locks, err)
	}
}
