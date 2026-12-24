package chatstore

import "strings"

const legacyResultPrefix = "tool_result("

func ToolResultMessage(toolCallID, content, apiContent string) Message {
	if toolCallID != "" {
		return Message{Role: "tool", ToolCallID: toolCallID, Content: content, APIContent: apiContent}
	}
	message := Message{Role: "user", Content: legacyResultPrefix + content + ")"}
	if apiContent != "" {
		message.APIContent = legacyResultPrefix + apiContent + ")"
	}
	return message
}

func ToolResultPayload(message Message) (string, bool) {
	if message.Role == "tool" {
		return message.Content, true
	}
	if message.Role != "user" || message.GUIHidden || !strings.HasSuffix(message.Content, ")") {
		return "", false
	}
	return strings.CutPrefix(strings.TrimSuffix(message.Content, ")"), legacyResultPrefix)
}

func LastRequest(messages []Message) string {
	for i := len(messages) - 1; i >= 0; i-- {
		message := messages[i]
		if message.Role != "user" || message.GUIHidden || message.ContextKind != "" || IsCompactionSummary(message) || strings.HasPrefix(message.Content, legacyResultPrefix) {
			continue
		}
		return message.Content
	}
	return ""
}
