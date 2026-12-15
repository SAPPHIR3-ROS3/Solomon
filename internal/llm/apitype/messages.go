package apitype

import "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/chatstore"

func LastAssistantIndex(msgs []chatstore.Message) int {
	for i := len(msgs) - 1; i >= 0; i-- {
		if msgs[i].Role == "assistant" {
			return i
		}
	}
	return -1
}

func MessageForAPI(m chatstore.Message, includeReasoning bool) chatstore.Message {
	if includeReasoning {
		return m
	}
	cp := m
	cp.ReasoningText = ""
	cp.ReasoningEncrypted = ""
	return cp
}

func MessagesForAPI(msgs []chatstore.Message) []chatstore.Message {
	out := make([]chatstore.Message, 0, len(msgs))
	for _, m := range msgs {
		if m.ContextKind != chatstore.RateLimitContextKind {
			out = append(out, MessageForAPI(m, true))
		}
	}
	return out
}
