package chatstore

import (
	"slices"
	"strings"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/memory"
)

const memoriesPerMessage = 5

func ModelUserText(message Message) string {
	content := message.APIContent
	if strings.TrimSpace(content) == "" {
		content = message.Content
	}
	return content + memory.RecalledSection(message.Memories)
}

func (s *Session) UnseenMemories(candidates []memory.Note) []memory.Note {
	unseen := slices.DeleteFunc(slices.Clone(candidates), func(note memory.Note) bool {
		return slices.ContainsFunc(s.PinnedMemories, func(pinned memory.Note) bool { return pinned.Text == note.Text })
	})
	for _, message := range s.Messages {
		if len(unseen) == 0 {
			break
		}
		text := ModelUserText(message)
		if message.Role == "tool" {
			text = ModelToolText(message)
		}
		unseen = slices.DeleteFunc(unseen, func(note memory.Note) bool {
			return strings.Contains(text, note.Text) || slices.ContainsFunc(message.ToolCalls, func(call ToolCall) bool {
				return strings.Contains(call.Arguments, note.Text)
			})
		})
	}
	return unseen[:min(len(unseen), memoriesPerMessage)]
}
