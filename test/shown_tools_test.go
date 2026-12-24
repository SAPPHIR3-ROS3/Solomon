package test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/runtime"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/tools"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/chatstore"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/llm"
)

func searchPayload(t *testing.T, sdk string, cards ...[2]string) string {
	t.Helper()
	list := []map[string]string{}
	for _, card := range cards {
		list = append(list, map[string]string{"name": card[0], "description": card[1], "sdk_call": card[0] + "(<x>)"})
	}
	return capabilityJSON(t, map[string]any{"tools": list, "count": len(list), "sdk": map[string]string{"contract": sdk}})
}

func searchMessages(id, content string) []chatstore.Message {
	return []chatstore.Message{
		{Role: "assistant", ToolCalls: []chatstore.ToolCall{{ID: id, Name: "searchTools"}}},
		{Role: "tool", ToolCallID: id, Content: content},
	}
}

func unseenNames(t *testing.T, registry chatstore.CapabilityRegistry, payload string, messages []chatstore.Message) (names, repeated []string, sdk bool, changed bool) {
	t.Helper()
	result, changed := registry.UnseenSearchResult(payload, messages)
	if !changed {
		return nil, nil, true, false
	}
	var decoded struct {
		Tools []struct{ Name string }
		Shown []string `json:"already_shown"`
		SDK   json.RawMessage
		Count int
	}
	if err := json.Unmarshal([]byte(capabilityJSON(t, result)), &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded.Count != len(decoded.Tools)+len(decoded.Shown) {
		t.Fatalf("count does not match the query hits: %+v", decoded)
	}
	for _, tool := range decoded.Tools {
		names = append(names, tool.Name)
	}
	return names, decoded.Shown, len(decoded.SDK) > 0, true
}

func TestUnseenSearchResult(t *testing.T) {
	first := searchPayload(t, "guide", [2]string{"shell", "run"}, [2]string{"find", "look"})
	second := searchPayload(t, "guide", [2]string{"shell", "run"}, [2]string{"tree", "draw"})
	var empty chatstore.CapabilityRegistry
	if _, _, _, changed := unseenNames(t, empty, first, nil); changed {
		t.Fatal("first search must stay complete")
	}
	legacy := []chatstore.Message{{Role: "user", Content: "tool_result(" + first + ")"}}
	restored := []chatstore.Message{{Role: "user", ContextKind: "capabilities", Content: "[Restored capabilities]\n" + `{"discovered_tools":{"shell":{"sdk_call":"shell(<x>)","name":"shell","description":"run"}},"sdk":{"contract":"guide"}}`}}
	pinned := chatstore.CapabilityRegistry{}
	pinned.Capture("searchTools", first)
	if _, _, _, changed := unseenNames(t, pinned, second, nil); changed {
		t.Fatal("a discovered tool that is not in context was hidden")
	}
	pinned.PinTools()
	for name, input := range map[string]struct {
		registry chatstore.CapabilityRegistry
		messages []chatstore.Message
	}{
		"native result":        {empty, searchMessages("a", first)},
		"legacy result":        {empty, legacy},
		"old restored message": {empty, restored},
		"system prompt":        {pinned, nil},
	} {
		names, repeated, sdk, changed := unseenNames(t, input.registry, second, input.messages)
		if !changed || sdk || strings.Join(names, ",") != "tree" || strings.Join(repeated, ",") != "shell" {
			t.Errorf("%s: names=%v repeated=%v sdk=%v changed=%v", name, names, repeated, sdk, changed)
		}
	}
	changedCard := searchPayload(t, "new guide", [2]string{"shell", "run elsewhere"}, [2]string{"find", "look"})
	names, repeated, sdk, _ := unseenNames(t, empty, changedCard, searchMessages("a", first))
	if !sdk || strings.Join(names, ",") != "shell" || strings.Join(repeated, ",") != "find" {
		t.Fatalf("changed card or guide hidden: %v %v %v", names, repeated, sdk)
	}
	history := append(searchMessages("a", first), searchMessages("b", changedCard)...)
	if names, _, _, _ := unseenNames(t, empty, first, history); strings.Join(names, ",") != "shell" {
		t.Fatalf("a card that changed back must be shown again: %v", names)
	}
}

func TestDiscoveredToolDump(t *testing.T) {
	var registry chatstore.CapabilityRegistry
	registry.Capture("searchTools", searchPayload(t, "guide <T>", [2]string{"shell", "run. Effective chat permissions: Files=old"}, [2]string{"find", "look"}))
	if tools.BuildDiscoveredToolDump(registry) != "" {
		t.Fatal("tools reached the prompt before compaction")
	}
	registry.PinTools()
	dump := tools.BuildDiscoveredToolDump(registry)
	if !strings.Contains(dump, "sdk_call: shell(<x>)") || !strings.Contains(dump, "guide <T>") || strings.Index(dump, "name: find") > strings.Index(dump, "name: shell") {
		t.Fatalf("incomplete or unstable dump: %s", dump)
	}
	if strings.Contains(dump, "Files=old") {
		t.Fatal("permissions frozen in the prompt")
	}
	registry.Capture("searchTools", searchPayload(t, "other", [2]string{"tree", "draw"}))
	if tools.BuildDiscoveredToolDump(registry) != dump {
		t.Fatal("a later search changed the prompt")
	}
}

func TestRepeatedSearchReachesModelOnce(t *testing.T) {
	call := func(id string) llm.AssistantToolCall {
		return llm.AssistantToolCall{ID: id, Name: "searchTools", Arguments: searchToolsArgs()}
	}
	backend := &turnScriptBackend{protocol: llm.ProtocolOpenAI, turns: []llm.AssistantTurnResult{
		{ToolCalls: []llm.AssistantToolCall{call("a"), call("b")}}, {ToolCalls: []llm.AssistantToolCall{call("c")}}, {Content: "done"},
	}}
	rt := newTurnLoopRuntime(t, backend, nil, nil)
	if err := rt.RunAgentTurnsForTest(context.Background()); err != nil {
		t.Fatal(err)
	}
	sizes := []int{}
	for _, message := range backend.requests[2].Messages {
		if message.Role != "tool" {
			continue
		}
		if !strings.Contains(message.Content, "Shell(") {
			t.Fatal("visible result lost its cards")
		}
		sizes = append(sizes, len(chatstore.ModelToolText(message)))
	}
	if len(sizes) != 3 || sizes[1]*4 > sizes[0] || sizes[2] != sizes[1] {
		t.Fatalf("repeated cards sent again: %v", sizes)
	}
	if backend.requests[0].System != backend.requests[2].System {
		t.Fatal("a search changed the system prompt")
	}
}

func TestCompactionMovesToolsToSystemPrompt(t *testing.T) {
	session := &chatstore.Session{ID: "pinned-tools", Messages: append([]chatstore.Message{{Role: "user", Content: "hello"}}, searchMessages("a", searchPayload(t, "pinned guide", [2]string{"pinnedTool", "run"}))...)}
	session.Messages = append(session.Messages, chatstore.Message{Role: "assistant", Content: "ready", PromptTokens: 5000}, chatstore.Message{Role: "user", Content: "continue"})
	backend := &turnScriptBackend{protocol: llm.ProtocolOpenAI, texts: []string{"summary"}, turns: []llm.AssistantTurnResult{{Content: "done"}}}
	rt := newTurnLoopRuntime(t, backend, session, func(rt *agentruntime.Runtime) { rt.CompactionThresholdTokens = 1000 })
	if err := rt.RunAgentTurnsForTest(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(rt.Session.UncompactedRaw) != 1 || len(backend.requests) != 1 {
		t.Fatalf("no compaction: %d archives, %d requests", len(rt.Session.UncompactedRaw), len(backend.requests))
	}
	system := backend.requests[0].System
	if !strings.Contains(system, "pinnedTool(<x>)") || !strings.Contains(system, "pinned guide") {
		t.Fatal("the request after compaction misses the found tools")
	}
	for _, message := range backend.requests[0].Messages {
		if strings.Contains(message.Content, "pinnedTool") {
			t.Fatalf("tools duplicated in the messages: %s", message.Content)
		}
	}
	before := system
	chatstore.ApplyCompaction(rt.Session, "summary", time.Now())
	if after, err := rt.SystemPromptForTest(false); err != nil || !strings.Contains(after, "pinnedTool(<x>)") || len(after) != len(before) {
		t.Fatalf("tools lost on the second compaction: %v", err)
	}
}
