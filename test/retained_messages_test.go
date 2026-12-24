package test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/commands"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/chatstore"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/tooling"
)

func toolTurn(turn int) []chatstore.Message {
	id := fmt.Sprintf("call-%d", turn)
	return []chatstore.Message{
		{Role: "user", Content: fmt.Sprintf("Prompt %d", turn)},
		{Role: "assistant", Content: "Let me look", ToolCalls: []chatstore.ToolCall{{ID: id, Name: "readFile"}}},
		{Role: "tool", ToolCallID: id, Content: "tool output"},
		{Role: "assistant", Content: fmt.Sprintf("Final %d", turn)},
	}
}

func retainedContents(msgs []chatstore.Message) string {
	var out []string
	for _, m := range commands.RetainedMessages(msgs) {
		out = append(out, m.Role+":"+m.Content)
	}
	return strings.Join(out, "|")
}

func TestRetainedMessagesCountPromptsAndFinalReplies(t *testing.T) {
	var msgs []chatstore.Message
	for turn := 1; turn <= 6; turn++ {
		msgs = append(msgs, toolTurn(turn)...)
	}
	want := "user:Prompt 3|assistant:Final 3|user:Prompt 4|assistant:Final 4|user:Prompt 5|assistant:Final 5|user:Prompt 6|assistant:Final 6"
	if got := retainedContents(msgs); got != want {
		t.Fatalf("retained = %s", got)
	}
	text := commands.FormatRetainedMessages(msgs)
	if strings.Contains(text, "Let me look") || strings.Contains(text, "Tool objective") || strings.Contains(text, "tool output") {
		t.Fatalf("retained text keeps tool steps:\n%s", text)
	}
}

func TestRetainedMessagesSkipUnfinishedTurnsAndInternalMessages(t *testing.T) {
	msgs := []chatstore.Message{
		{Role: "user", Content: "Legacy prompt"},
		{Role: "assistant", Content: "Trying a tool"},
		{Role: "user", Content: tooling.MissingIntentCorrection},
		{Role: "assistant", Content: "Legacy final"},
		{Role: "user", GUIHidden: true, Content: "/compact"},
		{Role: "assistant", GUIHidden: true, Content: "command output"},
	}
	msgs = append(msgs, toolTurn(1)[:3]...)
	if got := retainedContents(msgs); got != "user:Legacy prompt|assistant:Legacy final|user:Prompt 1" {
		t.Fatalf("retained = %s", got)
	}
}
