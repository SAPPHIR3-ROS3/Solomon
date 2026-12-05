package chatstore

import (
	"fmt"
	"strings"
	"time"
)

// Keep the original user message so expanded mentions, image references and
// checkpoint metadata remain identical on the new attempt.
func (s *Session) TruncateForRegeneration() error {
	i := s.regenerationUserIndex()
	if i < 0 {
		return fmt.Errorf("no user message to regenerate")
	}
	provider, model := s.RegenerationTarget()
	s.Messages = s.Messages[:i+1]
	s.Messages[i].Provider = provider
	s.Messages[i].Model = model
	sentAt := time.Now().UTC()
	s.Messages[i].CreatedAt = sentAt
	s.LastUserMessageAt = sentAt
	s.LastMessageAt = sentAt
	return nil
}

func (s *Session) RegenerationTarget() (provider, model string) {
	userIndex := s.regenerationUserIndex()
	if userIndex < 0 {
		return "", ""
	}
	for i := len(s.Messages) - 1; i > userIndex; i-- {
		m := s.Messages[i]
		if m.Role == "assistant" && !m.GUIHidden && m.Provider != "" && m.Model != "" {
			return m.Provider, m.Model
		}
	}
	user := s.Messages[userIndex]
	return user.Provider, user.Model
}

func (s *Session) regenerationUserIndex() int {
	if s != nil {
		for i := len(s.Messages) - 1; i >= 0; i-- {
			m := s.Messages[i]
			if m.Role == "user" && !m.GUIHidden && !strings.HasPrefix(strings.TrimSpace(m.Content), "tool_result(") {
				return i
			}
		}
	}
	return -1
}
