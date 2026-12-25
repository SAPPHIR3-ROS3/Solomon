package test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	agentruntime "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/runtime"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/tools"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/chatstore"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/checkpoint"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/checkpoint/staging"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/llm"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/tooling"
)

const editsProject = "checkpoint-edits"

type editsChat struct {
	*testing.T
	r    *agentruntime.Runtime
	out  *bytes.Buffer
	root string
}

func newEditsChat(t *testing.T, last int) *editsChat {
	t.Helper()
	root := canonicalTempDir(t)
	setSolomonHome(t, t.TempDir())
	provider := &config.Provider{Name: "test", AuthKind: config.AuthKindAPIKey, APIKey: "key"}
	cfg := &config.Root{Current: config.Current{Provider: "test", Model: "test-model"}, Providers: map[string]*config.Provider{"test": provider}}
	out := &bytes.Buffer{}
	r := agentruntime.NewTestRuntime(cfg, provider, editsProject, root, &chatstore.Session{ID: "chat", Title: "chat", CheckpointLast: -1, CheckpointCP0: true}, out)
	r.HostPersisted = true
	c := &editsChat{T: t, r: r, out: out, root: root}
	c.write("a.txt", "original")
	for c.r.Session.CheckpointLast < last {
		c.message()
	}
	return c
}

func (c *editsChat) write(name, text string) {
	c.Helper()
	if err := os.WriteFile(filepath.Join(c.root, name), []byte(text), 0o600); err != nil {
		c.Fatal(err)
	}
}

func (c *editsChat) message() int {
	s := c.r.Session
	seq := checkpoint.Bump(s)
	message := chatstore.Message{Role: "user", Content: "m"}
	checkpoint.StampMsg(&message, s, seq)
	s.Messages = append(s.Messages, message)
	return seq
}

func (c *editsChat) edit(name, text string) int {
	c.Helper()
	seq := c.message()
	env := c.r.ToolEnvForInvocationForTest(tooling.Invocation{Name: "orchestrate", ToolCallID: "call", CheckpointSeq: seq})
	env.AllowDeferredTools = true
	args, _ := json.Marshal(map[string]any{"path": name, "oldString": "", "newString": text, "intent": "edit"})
	if _, err := tools.Exec(c.Context(), env, "agent", tooling.Invocation{Name: "editFile", Args: args}); err != nil {
		c.Fatal(err)
	}
	return seq
}

func (c *editsChat) jump(command, raw string) {
	c.Helper()
	id, err := checkpoint.ParseFullCheckpointID(raw)
	if err != nil {
		c.Fatal(err)
	}
	if command == "goto" {
		err = c.r.ApplyGotoCheckpoint(id)
	} else {
		var plan *checkpoint.RewindPlan
		if plan, err = checkpoint.PlanSessionRewind(c.r.Session, id); err == nil {
			err = c.r.ApplyRewindCheckpoint(plan)
		}
	}
	if err != nil {
		c.Fatalf("%s %s: %v", command, raw, err)
	}
}

func (c *editsChat) want(name, text string) {
	c.Helper()
	data, err := os.ReadFile(filepath.Join(c.root, name))
	if text == "" {
		if !os.IsNotExist(err) {
			c.Fatalf("%s should not exist: %q err=%v", name, data, err)
		}
		return
	}
	if err != nil || string(data) != text {
		c.Fatalf("%s=%q err=%v, want %q", name, data, err, text)
	}
}

type editingBackend struct {
	lifecycleBackend
	wait chan struct{}
}

func (b *editingBackend) StreamTurn(ctx context.Context, req llm.TurnRequest, _ io.Writer, _ llm.StreamOpts) (llm.AssistantTurnResult, error) {
	if req.Messages[len(req.Messages)-1].Role == "tool" {
		return llm.AssistantTurnResult{Content: "done"}, nil
	}
	if b.wait != nil {
		select {
		case <-b.wait:
		case <-ctx.Done():
			return llm.AssistantTurnResult{}, ctx.Err()
		}
	}
	args, _ := json.Marshal(map[string]string{"intent": "edit", "source": `package main
import "sdk"
func main() {
	if err := sdk.WriteFile("a.txt", "subagent", "edit"); err != nil { panic(err) }
}`})
	return llm.AssistantTurnResult{ToolCalls: []llm.AssistantToolCall{{ID: "write", Name: "orchestrate", Arguments: string(args)}}}, nil
}

func TestGotoUndoesSubagentEditsMadeLater(t *testing.T) {
	c := newEditsChat(t, 20)
	c.r.Backend = &editingBackend{}
	if _, err := c.r.RunSubagentToolForTest(t.Context(), agentruntime.NestedRunConfig{Task: "edit"}); err != nil {
		t.Fatal(err)
	}
	c.want("a.txt", "subagent")
	c.jump("goto", "10")
	c.want("a.txt", "original")
	if strings.Contains(c.out.String(), "outside project") {
		t.Fatalf("output=%q", c.out)
	}
	c.jump("goto", "20")
	c.want("a.txt", "subagent")
}

func TestBackgroundSubagentEditsUseTheCheckpointOfTheEdit(t *testing.T) {
	c := newEditsChat(t, 3)
	backend := &editingBackend{wait: make(chan struct{})}
	c.r.Backend = backend
	if _, err := c.r.RunSubagentToolForTest(t.Context(), agentruntime.NestedRunConfig{Task: "edit", RunInBackground: true}); err != nil {
		t.Fatal(err)
	}
	before := c.edit("a.txt", "chat")
	after := c.message()
	close(backend.wait)
	if _, err := c.r.DeliverSubagentCompletions(t.Context(), true); err != nil {
		t.Fatal(err)
	}
	c.want("a.txt", "subagent")
	if before != 4 || after != 5 {
		t.Fatalf("before=%d after=%d", before, after)
	}
	c.jump("goto", "4")
	c.want("a.txt", "chat")
	c.jump("goto", "5")
	c.want("a.txt", "subagent")
}

func TestSynchronousSubagentEditsBelongToItsToolCall(t *testing.T) {
	c := newEditsChat(t, 6)
	c.r.Backend = &editingBackend{}
	env := c.r.ToolEnvForInvocationForTest(tooling.Invocation{Name: "subagent", ToolCallID: "spawn", CheckpointSeq: 5})
	if _, err := env.RunSubagent(t.Context(), tools.SubagentRequest{Task: "edit"}); err != nil {
		t.Fatal(err)
	}
	c.jump("goto", "5")
	c.want("a.txt", "subagent")
	c.jump("goto", "4")
	c.want("a.txt", "original")
}

func TestRewindForgetsDiscardedEdits(t *testing.T) {
	c := newEditsChat(t, 4)
	c.edit("a.txt", "kept")
	c.edit("b.txt", "discarded")
	c.jump("rewind", "5")
	c.want("a.txt", "kept")
	c.want("b.txt", "")
	c.write("b.txt", "written by the user")
	c.message()
	c.message()
	c.edit("a.txt", "newer")
	c.jump("goto", "7a")
	c.want("a.txt", "kept")
	c.want("b.txt", "written by the user")
}

func TestGotoKeepsTheEditsOfEachBranch(t *testing.T) {
	c := newEditsChat(t, 4)
	c.edit("a.txt", "shared")
	c.edit("a.txt", "main")
	c.edit("b.txt", "main only")
	c.jump("goto", "5")
	c.want("a.txt", "shared")
	c.want("b.txt", "")
	c.edit("a.txt", "first")
	c.jump("goto", "5")
	c.edit("a.txt", "second")
	c.edit("a.txt", "second again")
	c.jump("goto", "6a")
	c.want("a.txt", "first")
	c.jump("goto", "7")
	c.want("a.txt", "main")
	c.want("b.txt", "main only")
	c.jump("goto", "6b")
	c.want("a.txt", "second")
	c.want("b.txt", "")
}

func TestGotoAfterCompactionKeepsEarlierEdits(t *testing.T) {
	c := newEditsChat(t, 10)
	c.edit("a.txt", "before compaction")
	c.edit("b.txt", "abandoned")
	c.jump("goto", "11")
	chatstore.ApplyCompaction(c.r.Session, "summary", time.Now())
	c.message()
	c.message()
	c.edit("a.txt", "after compaction")
	c.jump("goto", "1")
	c.want("a.txt", "before compaction")
	c.want("b.txt", "")
}

func TestGotoUnknownCheckpointLeavesFilesAlone(t *testing.T) {
	c := newEditsChat(t, 1)
	c.edit("a.txt", "edited")
	id, _ := checkpoint.ParseFullCheckpointID("1z")
	if err := c.r.ApplyGotoCheckpoint(id); err == nil {
		t.Fatal("goto should fail")
	}
	c.want("a.txt", "edited")
}

func TestRewindStopsBackgroundSubagents(t *testing.T) {
	c := newEditsChat(t, 3)
	c.r.Backend = &editingBackend{wait: make(chan struct{})}
	if _, err := c.r.RunSubagentToolForTest(t.Context(), agentruntime.NestedRunConfig{Task: "edit", RunInBackground: true}); err != nil {
		t.Fatal(err)
	}
	c.jump("rewind", "1")
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	if delivered, err := c.r.DeliverSubagentCompletions(ctx, true); err != nil || delivered {
		t.Fatalf("delivered=%v err=%v", delivered, err)
	}
	c.want("a.txt", "original")
}

func TestStagingKeepsEditsRecordedByOlderVersions(t *testing.T) {
	dir := t.TempDir()
	root := filepath.Join(dir, "project")
	path := filepath.Join(root, "a.txt")
	if err := os.MkdirAll(filepath.Join(dir, "blobs"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "blobs", "one.bin"), []byte("edited"), 0o600); err != nil {
		t.Fatal(err)
	}
	data, _ := json.Marshal(map[string]any{
		"baselines": map[string]any{path: map[string]any{"missing": true}},
		"ops":       []any{map[string]any{"cp_seq": 9, "kind": "create", "path": path, "rename_to": ".", "blob": filepath.Join("blobs", "one.bin")}},
	})
	if err := os.WriteFile(filepath.Join(dir, "staging.json"), data, 0o600); err != nil {
		t.Fatal(err)
	}
	store, err := staging.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.EnterEpoch(1); err != nil {
		t.Fatal(err)
	}
	res, err := store.Restore(upTo(0), root)
	if err != nil || len(res.Warnings) != 0 {
		t.Fatalf("res=%+v err=%v", res, err)
	}
	if text, err := os.ReadFile(path); err != nil || string(text) != "edited" {
		t.Fatalf("text=%q err=%v", text, err)
	}
}
