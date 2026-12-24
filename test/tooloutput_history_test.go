package test

import (
	"context"
	"os"
	"strings"
	"testing"

	agentruntime "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/runtime"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/chatstore"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/llm"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/tooling"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/tooloutput"
)

func cutScript(steps ...llm.AssistantTurnResult) *turnScriptBackend {
	return &turnScriptBackend{protocol: llm.ProtocolOpenAI, turns: steps}
}

func shellStep(id string, promptTokens int64) llm.AssistantTurnResult {
	return llm.AssistantTurnResult{
		ToolCalls: []llm.AssistantToolCall{{ID: id, Name: "shell", Arguments: shellEchoArgs()}},
		Usage:     llm.UsageStats{PromptTokens: promptTokens},
	}
}

func answerStep(promptTokens int64) llm.AssistantTurnResult {
	return llm.AssistantTurnResult{Content: "done", FinishReason: llm.FinishReasonStop, Usage: llm.UsageStats{PromptTokens: promptTokens}}
}

func toolMessage(t *testing.T, messages []chatstore.Message, id string) chatstore.Message {
	t.Helper()
	for _, message := range messages {
		if message.ToolCallID == id {
			return message
		}
	}
	t.Fatalf("tool result %s is missing", id)
	return chatstore.Message{}
}

func TestHistoryCutsAtTheThresholds(t *testing.T) {
	log := jobLog(400, "worker")
	defer agentruntime.SetExecToolHookForTest(func(context.Context, tooling.Invocation) (any, error) {
		return map[string]any{"exit": 0, "output": log}, nil
	})()
	backend := cutScript(
		shellStep("first", 100), answerStep(2000),
		shellStep("second", 3000), answerStep(3100),
		shellStep("third", 3500), answerStep(4500),
		shellStep("fourth", 5200), answerStep(5300),
	)
	rt := newTurnLoopRuntime(t, backend, nil, func(r *agentruntime.Runtime) { r.CompactionThresholdTokens = 10000 })
	run := func() []chatstore.Message {
		t.Helper()
		if err := rt.RunAgentTurnsForTest(context.Background()); err != nil {
			t.Fatal(err)
		}
		messages := append([]chatstore.Message(nil), rt.Session.Messages...)
		rt.Session.Messages = append(rt.Session.Messages, chatstore.Message{Role: "user", Content: "go on"})
		return messages
	}

	first := toolMessage(t, run(), "first")
	if first.CutLevel != 0 || !strings.Contains(first.APIContent, "Shortened:") || !strings.Contains(first.Content, "finished job 200") {
		t.Fatalf("below 25%%: level %d, api %.80q", first.CutLevel, first.APIContent)
	}
	messages := run()
	if request := toolMessage(t, backend.requests[3].Messages, "second"); request.CutLevel != 0 {
		t.Fatal("a result was cut while the model was still working")
	}
	first, second := toolMessage(t, messages, "first"), toolMessage(t, messages, "second")
	for _, message := range []chatstore.Message{first, second} {
		if message.CutLevel != 1 || strings.Contains(message.APIContent, "\n") || len(message.APIContent) > 500 || !strings.Contains(message.APIContent, "Earlier output of shell (turn loop test)") {
			t.Fatalf("at 31%%: level %d, api %.200q", message.CutLevel, message.APIContent)
		}
		if saved := savedOriginals(t, message.APIContent); len(saved) != 1 || saved[0] != log {
			t.Fatal("the cut output cannot be reopened")
		}
		if !strings.Contains(message.Content, "finished job 200") {
			t.Fatal("the visible output changed")
		}
	}
	messages = run()
	if third := toolMessage(t, messages, "third"); third.CutLevel != 0 {
		t.Fatal("45% must not trigger a second cut")
	}
	messages = run()
	if toolMessage(t, messages, "third").CutLevel != 2 || toolMessage(t, messages, "fourth").CutLevel != 2 {
		t.Fatal("53% must cut the newer results")
	}
	if toolMessage(t, messages, "first").APIContent != first.APIContent || toolMessage(t, messages, "second").APIContent != second.APIContent {
		t.Fatal("an earlier cut changed, which breaks the provider cache")
	}
	for i, message := range messages {
		if message.ToolCallID == "" && message.APIContent != "" {
			t.Fatalf("message %d with role %s changed", i, message.Role)
		}
	}
}

func TestHistoryCutLevels(t *testing.T) {
	done := []chatstore.Message{{Role: "tool", CutLevel: 1}}
	cases := []struct {
		messages []chatstore.Message
		tokens   int64
		want     int
	}{{nil, 2499, 0}, {nil, 2500, 1}, {nil, 7600, 3}, {done, 4900, 0}, {done, 5000, 2}, {done, 9999, 3}, {done, 10000, 0}}
	for _, test := range cases {
		if got := tooloutput.NextCutLevel(test.messages, test.tokens, 10000); got != test.want {
			t.Errorf("%d tokens after %d results: level %d, want %d", test.tokens, len(test.messages), got, test.want)
		}
	}
	if tooloutput.NextCutLevel(nil, 5000, 0) != 0 {
		t.Error("cuts need a compaction threshold")
	}
}

func TestHistoryCutSkipsWhatMustStay(t *testing.T) {
	setSolomonHome(t, t.TempDir())
	svc := testToolOutputService(tooloutput.DefaultLimits())
	long := capabilityJSON(t, map[string]string{"output": jobLog(200, "worker")})
	call := func(id, name string) chatstore.ToolCall {
		return chatstore.ToolCall{ID: id, Name: name, Arguments: "{}"}
	}
	messages := []chatstore.Message{
		{Role: "user", Content: strings.Repeat("a long request ", 200)},
		{Role: "assistant", ToolCalls: []chatstore.ToolCall{call("a", "loadSkill"), call("b", "readFile"), call("c", "shell")}},
		{Role: "tool", ToolCallID: "a", Content: long},
		{Role: "tool", ToolCallID: "b", Content: capabilityJSON(t, map[string]string{"content": jobLog(200, "file")})},
		{Role: "tool", ToolCallID: "c", Content: "{\"output\":\"short\"}"},
		{Role: "assistant", ToolCalls: []chatstore.ToolCall{call("", "shell"), call("", "loadSkill")}},
		chatstore.ToolResultMessage("", long, ""),
		chatstore.ToolResultMessage("", long, ""),
		{Role: "assistant", Content: strings.Repeat("a long answer ", 200)},
	}
	cut := svc.CutHistory(messages, "compress-chat", 1)
	if len(cut) != 2 || cut[3] == "" || !strings.HasPrefix(cut[6], "tool_result([Earlier output of shell") {
		t.Fatalf("cut results: %v", cut)
	}
	if saved := savedOriginals(t, cut[3]); len(saved) != 1 || saved[0] != jobLog(200, "file") {
		t.Fatal("the file text was not saved")
	}
}

func TestHistoryCutWarnsAboutOldFileContents(t *testing.T) {
	setSolomonHome(t, t.TempDir())
	svc := testToolOutputService(tooloutput.DefaultLimits())
	text := jobLog(200, "file")
	orchestrated := func(name string) string {
		return capabilityJSON(t, map[string]any{"output": text, "sdk_tool_calls": []map[string]any{{"name": "shell"}, {"name": name}}})
	}
	for name, test := range map[string]struct {
		tool, payload string
		want          bool
	}{
		"direct read":      {"readFile", capabilityJSON(t, map[string]string{"content": text}), true},
		"read in a script": {"orchestrate", orchestrated("readFile"), true},
		"script, no read":  {"orchestrate", orchestrated("find"), false},
		"shell":            {"shell", capabilityJSON(t, map[string]string{"output": text}), false},
	} {
		messages := []chatstore.Message{
			{Role: "assistant", ToolCalls: []chatstore.ToolCall{{ID: "a", Name: test.tool, Arguments: "{}"}}},
			chatstore.ToolResultMessage("a", test.payload, ""),
		}
		cut := svc.CutHistory(messages, "compress-chat", 1)[1]
		if cut == "" || strings.Contains(cut, "read the files again") != test.want {
			t.Errorf("%s: %q", name, cut)
		}
		if saved := savedOriginals(t, cut); len(saved) != 1 || saved[0] != text {
			t.Errorf("%s: the original cannot be reopened", name)
		}
	}
}

func TestHistoryCutReusesTheTruncatedOriginal(t *testing.T) {
	setSolomonHome(t, t.TempDir())
	svc := testToolOutputService(tooloutput.Limits{MaxBytes: 40000, MaxLines: 100})
	log := jobLog(400, "worker")
	result := map[string]any{"output": log}
	applied := svc.Apply(result, compressMeta("shell")).(map[string]any)
	path := applied["spill_path"].(string)
	message := chatstore.ToolResultMessage("a", capabilityJSON(t, applied), svc.Compress(result, compressMeta("shell"), "", nil))
	if message.APIContent == "" {
		t.Fatal("expected a compressed result")
	}
	cut := svc.CutHistory([]chatstore.Message{{Role: "assistant", ToolCalls: []chatstore.ToolCall{{ID: "a", Name: "shell"}}}, message}, "compress-chat", 1)
	if !strings.Contains(cut[1], path) {
		t.Fatalf("cut %q does not point to %s", cut[1], path)
	}
	if content, err := os.ReadFile(path); err != nil || string(content) != log {
		t.Fatalf("original: %v", err)
	}
}

func TestHistoryCutRespectsTheSetting(t *testing.T) {
	defer agentruntime.SetExecToolHookForTest(func(context.Context, tooling.Invocation) (any, error) {
		return map[string]any{"output": jobLog(400, "worker")}, nil
	})()
	rt := newTurnLoopRuntime(t, cutScript(shellStep("only", 100), answerStep(6000)), nil, func(r *agentruntime.Runtime) {
		disabled := false
		r.Cfg.ToolOutput.Compress = &disabled
		r.CompactionThresholdTokens = 10000
	})
	if err := rt.RunAgentTurnsForTest(context.Background()); err != nil {
		t.Fatal(err)
	}
	if message := toolMessage(t, rt.Session.Messages, "only"); message.CutLevel != 0 || message.APIContent != "" {
		t.Fatalf("setting ignored: %+v", message)
	}
}
