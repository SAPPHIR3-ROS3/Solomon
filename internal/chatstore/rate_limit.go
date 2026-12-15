package chatstore

import (
	"strings"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/llm/ratelimit"
)

const RateLimitContextKind = "provider_rate_limit"

func recoverClaudeRateLimit(s *Session) bool {
	if s.RateLimitNotice != "" || s.RateLimitResume != nil || len(s.Messages) < 2 {
		return false
	}
	last := &s.Messages[len(s.Messages)-1]
	if last.Role != "assistant" || last.GUIHidden || last.Provider == "" ||
		!strings.HasPrefix(strings.ToLower(last.Model), "claude-") || len(last.ToolCalls) != 0 ||
		s.regenerationUserIndex() < 0 {
		return false
	}
	reset := ratelimit.ClaudeClockResetTime(last.Content, last.CreatedAt)
	if reset.IsZero() {
		return false
	}
	s.RateLimitNotice = "summary: rate limit reached\ntype: rate_limit_error\nmessage: " +
		strings.TrimSpace(last.Content) + "\nreset: " + reset.Local().Format(time.DateTime)
	s.RateLimitResume = &RateLimitResume{
		Provider: last.Provider, Model: last.Model, ReasoningEffort: last.ReasoningEffort, FastMode: last.FastMode,
		FileAccess: s.FileAccess, WebAccess: s.WebAccess, UsageAccess: s.UsageAccess,
		ResumeParent: true, ResetAt: reset,
	}
	last.GUIHidden = true
	last.ContextKind = RateLimitContextKind
	return true
}
