package test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/commands"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/chatstore"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/llm"
)

func toolHistory(apiContent string) []chatstore.Message {
	return []chatstore.Message{
		{Role: "user", Content: "go"},
		{Role: "assistant", ToolCalls: []chatstore.ToolCall{{ID: "call", Name: "orchestrate", Arguments: "{}"}}},
		{Role: "tool", ToolCallID: "call", Content: `{"output":"original","sdk_tool_calls":["hidden"]}`, APIContent: apiContent},
		{Role: "assistant", Content: "done"},
		{Role: "user", Content: "follow up"},
	}
}

func providerToolPayloads(t *testing.T, messages []chatstore.Message) map[string]string {
	t.Helper()
	openai, err := json.Marshal(llm.MessageParams("system", messages, nil))
	if err != nil {
		t.Fatal(err)
	}
	cursor, err := llm.CursorAgentHistoryForTest(messages, nil)
	if err != nil {
		t.Fatal(err)
	}
	var anthropic []byte
	server := newAnthropicMockServer(t, "/v1/messages", func(r *http.Request) {
		anthropic, _ = io.ReadAll(r.Body)
	}, anthropicSSEBody(), 0)
	defer server.Close()
	_, _ = llm.NewAnthropicBackend(server.URL, llm.AnthropicAuthFromAPIKey("test-key")).StreamTurn(context.Background(), llm.TurnRequest{Model: "claude-test", Messages: messages}, io.Discard, llm.StreamOpts{})
	return map[string]string{
		"openai":     string(openai),
		"anthropic":  string(anthropic),
		"cursor":     string(bytes.Join(cursor, nil)),
		"transcript": commands.FormatChatTranscript(messages),
	}
}

func TestToolAPIContentReplacesContentForModels(t *testing.T) {
	for name, payload := range providerToolPayloads(t, toolHistory("compressed")) {
		if !strings.Contains(payload, "compressed") || strings.Contains(payload, "original") || strings.Contains(payload, "hidden") {
			t.Errorf("%s ignored tool API content: %s", name, payload)
		}
	}
}

func TestToolContentWithoutAPIContentHidesSDKCalls(t *testing.T) {
	for name, payload := range providerToolPayloads(t, toolHistory("")) {
		if !strings.Contains(payload, "original") || strings.Contains(payload, "hidden") {
			t.Errorf("%s sent the wrong tool content: %s", name, payload)
		}
	}
}

func TestToolAPIContentDrivesTokenEstimate(t *testing.T) {
	long := toolHistory("")
	long[2].Content = `{"output":"` + strings.Repeat("word ", 500) + `"}`
	full := chatstore.EstimatePromptContext(long)
	long[2].APIContent = "short"
	if compressed := chatstore.EstimatePromptContext(long); compressed >= full {
		t.Fatalf("estimate ignored tool API content: %d >= %d", compressed, full)
	}
}
