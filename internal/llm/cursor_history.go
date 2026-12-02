package llm

import (
	"bytes"
	"encoding/json"
	"strings"

	cursorauth "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/auth/cursor"
)

type cursorLive struct {
	session  *cursorauth.AgentSession
	key      string
	model    string
	system   string
	sent     [][]byte
	messages int
}

func (b *cursorSubBackend) closeAgent(session *cursorauth.AgentSession) {
	if session != nil {
		session.Close()
	}
	if b.live != nil && b.live.session == session {
		b.live = nil
	}
}

func (b *cursorSubBackend) remember(session *cursorauth.AgentSession, key, model, system string, history [][]byte, messages int) {
	sent := append([][]byte(nil), history...)
	if b.live != nil && b.live.session == session {
		b.live.key, b.live.model, b.live.system, b.live.sent, b.live.messages = key, model, system, sent, messages
		return
	}
	b.live = &cursorLive{session: session, key: key, model: model, system: system, sent: sent, messages: messages}
}

func historyPrefix(prev, next [][]byte) bool {
	if len(next) < len(prev) {
		return false
	}
	for i := range prev {
		if !bytes.Equal(prev[i], next[i]) {
			return false
		}
	}
	return true
}

func packHistoryForRun(history [][]byte) [][]byte {
	if len(history) <= 1 {
		return history
	}
	var text strings.Builder
	var images [][]byte
	for _, message := range history {
		if bytes.Contains(message, []byte(`"type":"image"`)) {
			images = append(images, message)
			continue
		}
		text.Write(message)
		text.WriteByte('\n')
	}
	if text.Len() == 0 {
		return images
	}
	packed, err := json.Marshal(map[string]any{
		"role":    "user",
		"content": []any{map[string]any{"type": "text", "text": text.String()}},
	})
	if err != nil {
		return history
	}
	return append([][]byte{packed}, images...)
}
