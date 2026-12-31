package capture

import (
	"strings"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/chatstore"
)

const (
	transcriptLimit = 80000
	messageLimit    = 6000
)

type line struct {
	user bool
	text string
	at   time.Time
}

func unread(session *chatstore.Session, since time.Time) []line {
	at := session.CreatedAt
	seen := map[line]bool{}
	var lines []line
	collect := func(messages []chatstore.Message) {
		for _, message := range messages {
			if message.CreatedAt.After(at) {
				at = message.CreatedAt
			}
			next := line{user: message.Role == "user", text: visibleText(message), at: at}
			if next.text == "" || !at.After(since) || seen[next] {
				continue
			}
			seen[next] = true
			lines = append(lines, next)
		}
	}
	for _, archived := range session.UncompactedRaw {
		collect(archived.Messages)
	}
	collect(session.Messages)
	return lines
}

func visibleText(message chatstore.Message) string {
	if message.GUIHidden || message.ContextKind != "" || chatstore.IsCompactionSummary(message) {
		return ""
	}
	text := ""
	switch message.Role {
	case "user":
		text = chatstore.StripUnresolvedImgPlaceholders(message.Content, nil)
		if strings.HasPrefix(text, "tool_result(") {
			return ""
		}
	case "assistant":
		_, text = chatstore.AssistantDisplayParts(message)
	}
	return strings.TrimSpace(text)
}

func firstPart(lines []line) (part []line, more bool) {
	size := 0
	for index, line := range lines {
		size += len(clip(line.text))
		if size > transcriptLimit && index > 0 && line.at.After(lines[index-1].at) {
			return lines[:index], true
		}
	}
	return lines, false
}

func clip(text string) string {
	runes := []rune(text)
	if len(runes) <= messageLimit {
		return text
	}
	half := messageLimit / 2
	return string(runes[:half]) + "\n[...]\n" + string(runes[len(runes)-half:])
}

func format(lines []line) string {
	var text strings.Builder
	for _, line := range lines {
		speaker := "Assistant"
		if line.user {
			speaker = "User"
		}
		text.WriteString(speaker + ", " + line.at.Format(time.DateOnly) + ":\n" + clip(line.text) + "\n\n")
	}
	return text.String()
}
