package research

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"sync/atomic"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/llm/apitype"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/logging"
)

const (
	minTokenBudget = 50_000
	maxTokenBudget = 10_000_000
)

var budgetLineRe = regexp.MustCompile(`(?i)budget\W*([\d][\d,._ ]*)\s*(k|m)?\b`)

// countingLLM counts the tokens of every call, estimating them when the provider reports none,
// so the model-chosen budget works on every backend.
type countingLLM struct {
	inner LLMCaller
	used  *atomic.Int64
}

func (c countingLLM) Complete(ctx context.Context, prompt string, maxTokens int) (string, apitype.UsageStats, error) {
	text, usage, err := c.inner.Complete(ctx, prompt, maxTokens)
	n := usage.TotalTokens
	if !usage.Reported || n <= 0 {
		n = int64(len(prompt)+len(text)) / 4
	}
	c.used.Add(n)
	return text, usage, err
}

func parseTokenBudget(v any) int64 {
	var n int64
	switch x := v.(type) {
	case float64:
		n = int64(x)
	case string:
		n = budgetNumber(x, "")
	}
	return clampBudget(n)
}

func budgetFromReview(raw string) int64 {
	matches := budgetLineRe.FindAllStringSubmatch(raw, -1)
	if len(matches) == 0 {
		return 0
	}
	m := matches[len(matches)-1]
	return clampBudget(budgetNumber(m[1], m[2]))
}

func budgetNumber(digits, unit string) int64 {
	digits = strings.NewReplacer(",", "", "_", "", " ", "").Replace(strings.TrimSpace(digits))
	f, err := strconv.ParseFloat(strings.TrimSuffix(digits, "."), 64)
	if err != nil {
		return 0
	}
	switch strings.ToLower(unit) {
	case "k":
		f *= 1_000
	case "m":
		f *= 1_000_000
	}
	return int64(f)
}

func clampBudget(n int64) int64 {
	if n <= 0 {
		return 0
	}
	return min(max(n, minTokenBudget), maxTokenBudget)
}

func (e *Engine) setTokenBudget(n int64, reason string) {
	if n <= 0 || n == e.tokenBudget {
		return
	}
	logging.Log(logging.INFO_LOG_LEVEL, "research token budget set", logging.LogOptions{Params: map[string]any{"budget": n, "used": e.tokensUsed.Load(), "reason": reason}})
	e.tokenBudget = n
}

func (e *Engine) budgetSpent() bool {
	return e.tokenBudget > 0 && e.tokensUsed.Load() >= e.tokenBudget
}

func (e *Engine) budgetStatus() string {
	used := e.tokensUsed.Load()
	if e.tokenBudget <= 0 {
		return fmt.Sprintf("%d tokens used, no budget set yet", used)
	}
	return fmt.Sprintf("%d of %d tokens used", used, e.tokenBudget)
}

func formatTokenCount(n int64) string {
	switch {
	case n >= 1_000_000:
		return strconv.FormatFloat(float64(n)/1_000_000, 'f', 1, 64) + "M"
	case n >= 1_000:
		return strconv.FormatInt(n/1_000, 10) + "k"
	}
	return strconv.FormatInt(n, 10)
}

func formatBudget(used, budget int64) string {
	if budget <= 0 {
		return ""
	}
	return formatTokenCount(used) + "/" + formatTokenCount(budget) + " token budget"
}
