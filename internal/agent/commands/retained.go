package commands

import (
	"fmt"
	"strings"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/chatstore"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/tooling"
)

const maxRetainedMessages = 8

func RetainedMessages(msgs []chatstore.Message) []chatstore.Message {
	var out []chatstore.Message
	final := -1
	flush := func() {
		if final >= 0 && !hasLegacyToolCall(msgs[final].Content) {
			out = append(out, msgs[final])
		}
		final = -1
	}
	for i, m := range msgs {
		switch {
		case m.Role == "tool", isToolFeedback(m), len(m.ToolCalls) > 0:
			final = -1
		case m.GUIHidden, m.ContextKind != "", chatstore.IsCompactionSummary(m):
			continue
		case m.Role == "user":
			flush()
			out = append(out, m)
		case m.Role == "assistant":
			if _, visible := chatstore.AssistantDisplayParts(m); visible != "" {
				final = i
			}
		}
	}
	flush()
	if len(out) > maxRetainedMessages {
		out = out[len(out)-maxRetainedMessages:]
	}
	return out
}

func FormatRetainedMessages(msgs []chatstore.Message) string {
	var b strings.Builder
	for _, m := range RetainedMessages(msgs) {
		label, content := "User", m.Content
		if m.Role == "assistant" {
			label = "Assistant"
			_, content = chatstore.AssistantDisplayParts(m)
		}
		if content = strings.TrimSpace(content); content != "" {
			fmt.Fprintf(&b, "%s:\n%s\n\n", label, content)
		}
	}
	return strings.TrimRight(b.String(), "\n")
}

func hasLegacyToolCall(content string) bool {
	invocations, err := tooling.ExtractToolInvocations(content)
	return err != nil || len(invocations) > 0
}

func isToolFeedback(m chatstore.Message) bool {
	return m.Role == "user" && (strings.HasPrefix(strings.TrimSpace(m.Content), "tool_result(") || tooling.IsInternalCorrection(m.Content))
}
