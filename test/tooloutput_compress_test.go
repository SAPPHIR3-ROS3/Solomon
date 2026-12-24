package test

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/chatstore"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/tooloutput"
)

var referencePath = regexp.MustCompile(`Full output at (\S+) \(open it with readFile`)

func compressMeta(tool string) tooloutput.Meta {
	return tooloutput.Meta{SessionID: "compress-chat", ToolCallID: "call-1", ToolName: tool}
}

func jobLog(count int, name string) string {
	lines := make([]string, count)
	for i := range lines {
		lines[i] = fmt.Sprintf("2026-01-02 10:00:%02d INFO %s finished job %d", i%60, name, i)
	}
	return strings.Join(lines, "\n")
}

func savedOriginals(t *testing.T, text string) []string {
	t.Helper()
	var originals []string
	for _, parts := range referencePath.FindAllStringSubmatch(text, -1) {
		content, err := os.ReadFile(parts[1])
		if err != nil {
			t.Fatal(err)
		}
		originals = append(originals, string(content))
	}
	return originals
}

func outputField(t *testing.T, payload string) string {
	t.Helper()
	var fields map[string]any
	if err := json.Unmarshal([]byte(payload), &fields); err != nil {
		t.Fatalf("payload is not JSON: %v", err)
	}
	if _, ok := fields["sdk_tool_calls"]; ok {
		t.Fatal("sdk_tool_calls reached the model")
	}
	text, _ := fields["output"].(string)
	return text
}

func TestToolCompressionShellKeepsOriginal(t *testing.T) {
	setSolomonHome(t, t.TempDir())
	svc := testToolOutputService(tooloutput.DefaultLimits())
	original := jobLog(400, "worker")
	result := map[string]any{"exit": 0, "output": original}
	payload := svc.Compress(result, compressMeta("shell"), "", json.RawMessage(`{"command":"run","intent":"check"}`))
	text := outputField(t, payload)
	if len(text)*5 >= len(original)*4 {
		t.Fatalf("compressed %d of %d bytes", len(text), len(original))
	}
	if saved := savedOriginals(t, text); len(saved) != 1 || saved[0] != original {
		t.Fatalf("saved originals: %d", len(saved))
	}
	if result["output"] != original {
		t.Fatal("the visible result changed")
	}
}

func TestToolCompressionBeforeTruncation(t *testing.T) {
	setSolomonHome(t, t.TempDir())
	svc := testToolOutputService(tooloutput.DefaultLimits())
	original := jobLog(5000, "worker")
	payload := svc.Compress(map[string]any{"output": original}, compressMeta("shell"), "", nil)
	if saved := savedOriginals(t, outputField(t, payload)); len(saved) != 1 || saved[0] != original {
		t.Fatal("a large output must be compressed and saved whole")
	}
	small := testToolOutputService(tooloutput.Limits{MaxBytes: 1500, MaxLines: 100})
	if payload := small.Compress(map[string]any{"output": original}, compressMeta("shell"), "", nil); payload != "" {
		t.Fatalf("result above the limit was sent: %d bytes", len(payload))
	}
}

func TestToolCompressionOrchestratePieces(t *testing.T) {
	setSolomonHome(t, t.TempDir())
	svc := testToolOutputService(tooloutput.DefaultLimits())
	first, second, file := jobLog(300, "alpha"), jobLog(300, "beta"), jobLog(200, "file")
	calls := []map[string]any{
		{"id": "1", "name": "shell", "arguments": map[string]any{"command": "a"}, "result": map[string]any{"output": first + "\n"}},
		{"id": "2", "name": "readFile", "arguments": map[string]any{"path": "b.log"}, "result": map[string]any{"content": file}},
		{"id": "3", "name": "shell", "arguments": map[string]any{"command": "c"}, "result": map[string]any{"output": second}},
	}
	output := "== first\n" + first + "\n== file\n" + file + "\n== second\n" + second + "\n== end"
	text := outputField(t, svc.Compress(map[string]any{"ok": true, "output": output, "sdk_tool_calls": calls}, compressMeta("orchestrate"), "", nil))
	for _, want := range []string{"== first\n", "== file\n" + file + "\n== second\n", "\n== end"} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %.40q", want)
		}
	}
	if saved := savedOriginals(t, text); len(saved) != 2 || saved[0] != first || saved[1] != second {
		t.Fatalf("saved originals: %d", len(saved))
	}
}

func TestToolCompressionNeverTouchesReadFile(t *testing.T) {
	setSolomonHome(t, t.TempDir())
	svc := testToolOutputService(tooloutput.DefaultLimits())
	file := jobLog(400, "file")
	if payload := svc.Compress(map[string]any{"content": file}, compressMeta("readFile"), "", nil); payload != "" {
		t.Fatal("readFile was compressed")
	}
	calls := []map[string]any{{"name": "readFile", "arguments": map[string]any{}, "result": map[string]any{"content": file}}}
	part := strings.Join(strings.Split(file, "\n")[50:250], "\n")
	for name, output := range map[string]string{"whole": file, "part": part} {
		if payload := svc.Compress(map[string]any{"output": output, "sdk_tool_calls": calls}, compressMeta("orchestrate"), "", nil); payload != "" {
			t.Errorf("%s: a printed file was compressed", name)
		}
	}
}

func TestToolCompressionMCPResults(t *testing.T) {
	setSolomonHome(t, t.TempDir())
	svc := testToolOutputService(tooloutput.DefaultLimits())
	structured := map[string]any{"rows": serviceItems(120, nil)}
	encoded := encodeItems(t, structured)
	results := map[string]any{
		"text":       encoded,
		"structured": map[string]any{"structuredContent": structured, "content": []any{encoded}},
	}
	for name, result := range results {
		payload := svc.Compress(result, compressMeta("mcp_list"), "", nil)
		saved := savedOriginals(t, payload)
		if len(saved) != 1 || strings.Count(saved[0], "\n") < 120 {
			t.Fatalf("%s: expected one indented original, got %d", name, len(saved))
		}
		if len(payload)*3 > len(encoded) {
			t.Fatalf("%s: %d of %d bytes", name, len(payload), len(encoded))
		}
	}
}

func TestToolCompressionWithoutSavedOriginal(t *testing.T) {
	home := t.TempDir()
	setSolomonHome(t, home)
	dir, err := chatstore.TempDir(testProjectHex)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(dir), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dir, []byte("blocked"), 0o600); err != nil {
		t.Fatal(err)
	}
	svc := testToolOutputService(tooloutput.DefaultLimits())
	if payload := svc.Compress(map[string]any{"output": jobLog(400, "worker")}, compressMeta("shell"), "", nil); payload != "" {
		t.Fatal("compressed without a saved original")
	}
}

func TestToolOutputCompressSetting(t *testing.T) {
	disabled := false
	if !(config.ToolOutput{}).CompressEnabled() || (config.ToolOutput{Compress: &disabled}).CompressEnabled() {
		t.Fatal("compression must default to on and honour the opt-out")
	}
	setSolomonHome(t, t.TempDir())
	if err := config.Save(&config.Root{}); err != nil {
		t.Fatal(err)
	}
	gui, err := config.UpdateGUIPreferences(config.GUISettingsPatch{Advanced: map[string]json.RawMessage{"tool_output.compress": json.RawMessage("false")}})
	if err != nil || gui.Advanced["tool_output.compress"] != false {
		t.Fatalf("value %v, error %v", gui.Advanced["tool_output.compress"], err)
	}
	loaded, err := config.Load()
	if err != nil || loaded.ToolOutput.CompressEnabled() {
		t.Fatalf("opt-out was not saved: %v", err)
	}
}

func TestToolResultMessageAndLastRequest(t *testing.T) {
	legacy := chatstore.ToolResultMessage("", "full", "short")
	if legacy.Role != "user" || legacy.Content != "tool_result(full)" || legacy.APIContent != "tool_result(short)" {
		t.Fatalf("legacy message: %+v", legacy)
	}
	messages := []chatstore.Message{
		{Role: "user", Content: "find the ledger"},
		{Role: "assistant", Content: "ok"},
		legacy,
		chatstore.ToolResultMessage("id", "full", ""),
		{Role: "user", Content: "restored", GUIHidden: true},
	}
	if got := chatstore.LastRequest(messages); got != "find the ledger" {
		t.Fatalf("last request %q", got)
	}
}
