package test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	agenttools "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/tools"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/tooling"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/tooloutput"
)

const testProjectHex = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"

func testToolOutputService(lim tooloutput.Limits) *tooloutput.Service {
	return tooloutput.NewService(testProjectHex, lim)
}

func TestToolOutputNoTruncateUnderLimits(t *testing.T) {
	svc := testToolOutputService(tooloutput.Limits{MaxBytes: 1024, MaxLines: 100})
	in := map[string]any{"output": "hello", "exit": 0}
	out := svc.Apply(in, tooloutput.Meta{SessionID: "s1", ToolCallID: "tc1", ToolName: "shell"})
	if out == nil {
		t.Fatal("nil result")
	}
	b, err := json.Marshal(out)
	if err != nil {
		t.Fatal(err)
	}
	bIn, _ := json.Marshal(in)
	if string(b) != string(bIn) {
		t.Fatalf("expected unchanged payload, got %s", string(b))
	}
}

func TestToolOutputTruncatesOrchestrateOutputField(t *testing.T) {
	setSolomonHome(t, t.TempDir())
	lim := tooloutput.Limits{MaxBytes: 200, MaxLines: 10}
	svc := testToolOutputService(lim)
	body := strings.Repeat("x", 500)
	in := map[string]any{
		"ok":          true,
		"tool_calls":  2,
		"duration_ms": 900,
		"output":      body,
	}
	out := svc.Apply(in, tooloutput.Meta{SessionID: "sess-orch", ToolCallID: "call-orch", ToolName: "orchestrate"})
	m, ok := out.(map[string]any)
	if !ok {
		t.Fatalf("expected map, got %T", out)
	}
	if m["truncated"] != true {
		t.Fatal("expected truncated true")
	}
	if m["ok"] != true {
		t.Fatal("expected ok preserved")
	}
	if m["tool_calls"] != 2 {
		t.Fatalf("tool_calls: %v", m["tool_calls"])
	}
	spillPath, _ := m["spill_path"].(string)
	if spillPath == "" {
		t.Fatal("expected spill_path")
	}
	got, _ := os.ReadFile(spillPath)
	if string(got) != body {
		t.Fatalf("spill content mismatch: len=%d", len(got))
	}
	spill, err := svc.OpenSpill("sess-orch", spillPath)
	if err != nil {
		t.Fatal(err)
	}
	defer spill.Close()
	got, err = io.ReadAll(spill)
	if err != nil || string(got) != body {
		t.Fatalf("registered spill contents: len=%d, err=%v", len(got), err)
	}
	args, err := json.Marshal(map[string]string{"path": spillPath, "intent": "Read the full result"})
	if err != nil {
		t.Fatal(err)
	}
	env := &agenttools.Env{
		ProjRoot:           t.TempDir(),
		FileAccess:         agenttools.FileAccessWorkspace,
		AllowDeferredTools: true,
		OpenToolSpill:      func(path string) (*os.File, error) { return svc.OpenSpill("sess-orch", path) },
	}
	result, err := agenttools.Exec(context.Background(), env, "agent", tooling.Invocation{Name: "readFile", Args: args})
	if err != nil {
		t.Fatal(err)
	}
	if result, ok := result.(map[string]any); !ok || result["content"] != body {
		t.Fatalf("readFile spill result: %v", result)
	}
	if other, err := svc.OpenSpill("other-session", spillPath); !errors.Is(err, os.ErrNotExist) {
		if other != nil {
			other.Close()
		}
		t.Fatalf("another session could access the spill: %v", err)
	}
	outText, _ := m["output"].(string)
	if !strings.Contains(outText, spillPath) {
		t.Fatalf("output should reference spill: %q", outText)
	}
}

func TestToolOutputTruncatesReadFileContentField(t *testing.T) {
	setSolomonHome(t, t.TempDir())
	lim := tooloutput.Limits{MaxBytes: 100, MaxLines: 5}
	svc := testToolOutputService(lim)
	body := strings.Repeat("line\n", 20)
	in := map[string]any{
		"path":        "/proj/README.md",
		"total_lines": 20,
		"content":     body,
	}
	out := svc.Apply(in, tooloutput.Meta{SessionID: "sess-rf", ToolCallID: "call-rf", ToolName: "readFile"})
	m := out.(map[string]any)
	if m["truncated"] != true {
		t.Fatal("expected truncated")
	}
	if m["total_lines"] != 20 {
		t.Fatalf("total_lines: %v", m["total_lines"])
	}
	if _, ok := m["spill_path"].(string); !ok {
		t.Fatal("expected spill_path")
	}
}

func TestToolOutputTruncatesLargePayload(t *testing.T) {
	setSolomonHome(t, t.TempDir())
	lim := tooloutput.Limits{MaxBytes: 200, MaxLines: 10}
	svc := testToolOutputService(lim)
	lines := make([]string, 50)
	for i := range lines {
		lines[i] = strings.Repeat("x", 20)
	}
	in := map[string]any{"output": strings.Join(lines, "\n"), "exit": 0}
	out := svc.Apply(in, tooloutput.Meta{SessionID: "sess-trunc", ToolCallID: "call-trunc", ToolName: "shell"})
	m, ok := out.(map[string]any)
	if !ok {
		t.Fatalf("expected map, got %T", out)
	}
	if m["truncated"] != true {
		t.Fatal("expected truncated true")
	}
	spillPath, _ := m["spill_path"].(string)
	if spillPath == "" {
		t.Fatal("expected spill_path")
	}
	if _, err := os.Stat(spillPath); err != nil {
		t.Fatalf("spill file missing: %v", err)
	}
	if m["exit"] != 0 {
		t.Fatalf("exit should be preserved: %v", m["exit"])
	}
	msg, _ := m["output"].(string)
	want := tooloutput.FormatTruncatedMessage(spillPath)
	if msg != want {
		t.Fatalf("output message\n got: %q\nwant: %q", msg, want)
	}
}

func TestToolOutputLimitsFromConfig(t *testing.T) {
	lim := tooloutput.LimitsFromConfig(&config.Root{
		ToolOutput: config.ToolOutput{MaxBytes: 4096, MaxLines: 512},
	})
	if lim.MaxBytes != 4096 || lim.MaxLines != 512 {
		t.Fatalf("unexpected limits: %+v", lim)
	}
	def := tooloutput.LimitsFromConfig(nil)
	if def.MaxBytes != tooloutput.DefaultMaxBytes || def.MaxLines != tooloutput.DefaultMaxLines {
		t.Fatalf("unexpected defaults: %+v", def)
	}
}

func TestToolOutputSpillWritesJSON(t *testing.T) {
	setSolomonHome(t, t.TempDir())
	svc := testToolOutputService(tooloutput.Limits{MaxBytes: 50, MaxLines: 5})
	out := svc.Apply(map[string]any{"k": strings.Repeat("v", 200), "sdk_error": "readFile: failed"}, tooloutput.Meta{SessionID: "s", ToolCallID: "c", ToolName: "orchestrate"})
	m := out.(map[string]any)
	if m["sdk_error"] != "readFile: failed" {
		t.Fatalf("SDK error lost after truncation: %v", m)
	}
	spillPath, _ := m["spill_path"].(string)
	if !strings.HasSuffix(spillPath, ".json") {
		t.Fatalf("expected .json spill, got %q", spillPath)
	}
	dir := filepath.Dir(spillPath)
	if dir == "" {
		t.Fatal("empty spill dir")
	}
}

func TestToolOutputIgnoresHiddenSDKCallsInLimits(t *testing.T) {
	setSolomonHome(t, t.TempDir())
	svc := testToolOutputService(tooloutput.Limits{MaxBytes: 200, MaxLines: 10})
	calls := []map[string]any{{"name": "readFile", "result": strings.Repeat("hidden", 200)}}
	meta := tooloutput.Meta{SessionID: "sess-sdk", ToolCallID: "call-sdk", ToolName: "orchestrate"}

	small := svc.Apply(map[string]any{"ok": true, "output": "short", "sdk_tool_calls": calls}, meta).(map[string]any)
	if small["output"] != "short" || small["ok"] != true || small["truncated"] != nil || small["spill_path"] != nil {
		t.Fatalf("small visible output was truncated: %v", small)
	}
	if small["sdk_tool_calls"] != nil {
		t.Fatal("oversized SDK calls were kept in the persisted result")
	}

	large := svc.Apply(map[string]any{"ok": false, "error": strings.Repeat("e", 500), "sdk_tool_calls": calls}, meta).(map[string]any)
	spillPath, _ := large["spill_path"].(string)
	if large["truncated"] != true || spillPath == "" {
		t.Fatalf("large visible result was not truncated: %v", large)
	}
	spill, err := os.ReadFile(spillPath)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(spill), "hidden") {
		t.Fatal("spill contains hidden SDK calls")
	}
}

func TestFormatTruncatedMessage(t *testing.T) {
	got := tooloutput.FormatTruncatedMessage("/tmp/spill.json")
	if !strings.Contains(got, "---TRUNCATED---") {
		t.Fatalf("missing marker: %q", got)
	}
	if !strings.Contains(got, "full output at /tmp/spill.json") {
		t.Fatalf("missing path line: %q", got)
	}
}
