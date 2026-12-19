package research

import (
	"fmt"
	"strings"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/llm/apitype"
)

func (s *JobStats) recordUsage(u apitype.UsageStats) {
	s.UsageCalls++
	if u.Reported {
		s.TokenUsageCalls++
		s.PromptTokens += u.PromptTokens
		s.ResponseTokens += u.ResponseTokens
		s.TotalTokens += u.TotalTokens
		s.CachedPromptTokens += max(0, u.CachedPromptTokens)
		s.CacheWriteTokens += max(0, u.CacheCreationPromptTokens)
		s.ReasoningTokens += u.ReasoningTokens
	}
	if u.CostUSD != nil && *u.CostUSD >= 0 {
		s.CostUsageCalls++
		s.CostUSD += *u.CostUSD
	}
	if u.ReferenceCostUSD != nil && *u.ReferenceCostUSD >= 0 {
		s.ReferenceCostCalls++
		s.ReferenceCostUSD += *u.ReferenceCostUSD
	}
}

func (s *JobStats) copyUsage(from JobStats) {
	s.UsageCalls = from.UsageCalls
	s.TokenUsageCalls = from.TokenUsageCalls
	s.CostUsageCalls = from.CostUsageCalls
	s.ReferenceCostCalls = from.ReferenceCostCalls
	s.PromptTokens, s.ResponseTokens, s.TotalTokens = from.PromptTokens, from.ResponseTokens, from.TotalTokens
	s.CachedPromptTokens, s.CacheWriteTokens, s.ReasoningTokens = from.CachedPromptTokens, from.CacheWriteTokens, from.ReasoningTokens
	s.CostUSD, s.ReferenceCostUSD = from.CostUSD, from.ReferenceCostUSD
}

func (s JobStats) formatUsage() string {
	parts := []string{"Token usage unavailable"}
	if s.TokenUsageCalls > 0 {
		parts[0] = fmt.Sprintf("%d tokens (%d input, %d output)", s.TotalTokens, s.PromptTokens, s.ResponseTokens+s.ReasoningTokens)
		if s.TokenUsageCalls < s.UsageCalls {
			parts[0] += fmt.Sprintf(" from %d/%d calls", s.TokenUsageCalls, s.UsageCalls)
		}
	}
	if s.CostUsageCalls == 0 {
		parts = append(parts, "Billed cost unavailable")
	} else {
		parts = append(parts, formatResearchCost("Provider-reported cost", s.CostUSD, s.CostUsageCalls, s.UsageCalls))
	}
	if s.ReferenceCostCalls > 0 {
		parts = append(parts, formatResearchCost("Claude SDK API-equivalent cost", s.ReferenceCostUSD, s.ReferenceCostCalls, s.UsageCalls))
	}
	return strings.Join(parts, " · ")
}

func formatResearchCost(label string, value float64, reported, calls int) string {
	cost := fmt.Sprintf("%s $%.6f USD", label, value)
	if reported < calls {
		cost += fmt.Sprintf(" from %d/%d calls", reported, calls)
	}
	return cost
}
