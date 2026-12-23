package quota

import (
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
)

func quotaBarsFromPayload(payload any, kind string) []apiQuotaBar {
	switch kind {
	case "chatgpt":
		return quotaBarsFromChatGPTPayload(payload)
	case "chatgpt-resets":
		return quotaBarsFromChatGPTResetCredits(payload)
	case "claude":
		return quotaBarsFromClaudePayload(payload)
	case "cursor":
		return quotaBarsFromCursorPayload(payload)
	case "openrouter":
		return quotaBarsFromOpenRouterPayload(payload)
	default:
		return quotaBarsFromGenericPayload(payload)
	}
}

func quotaBarsFromChatGPTPayload(payload any) []apiQuotaBar {
	rateLimit := mapChild(payload, "rate_limit")
	var bars []apiQuotaBar
	if rateLimit == nil {
		return uniqueQuotaBars(quotaBarsFromChatGPTResetCredits(payload))
	}
	for _, window := range []struct {
		key      string
		fallback string
	}{
		{key: "primary_window", fallback: "Primary limit"},
		{key: "secondary_window", fallback: "Secondary limit"},
	} {
		if value := mapChild(rateLimit, window.key); value != nil {
			if bar, ok := quotaBarFromWindow(value, window.fallback); ok {
				bars = append(bars, bar)
			}
		}
	}
	if spend := mapPath(payload, "spend_control", "individual_limit"); spend != nil {
		if bar, ok := quotaBarFromUsage(spend, "Spend control"); ok {
			bars = append(bars, bar)
		} else if bar, ok := quotaBarFromWindow(spend, "Spend control"); ok {
			bar.Label = "Spend control"
			bars = append(bars, bar)
		}
	}
	bars = append(bars, quotaBarsFromChatGPTResetCredits(payload)...)
	return uniqueQuotaBars(bars)
}

func quotaBarsFromClaudePayload(payload any) []apiQuotaBar {
	var bars []apiQuotaBar
	for _, window := range []struct {
		key     string
		label   string
		seconds int64
	}{
		{key: "five_hour", label: "5-hour limit", seconds: 18000},
		{key: "seven_day", label: "Weekly limit", seconds: 604800},
		{key: "seven_day_sonnet", label: "Weekly Sonnet limit", seconds: 604800},
		{key: "seven_day_opus", label: "Weekly Opus limit", seconds: 604800},
		{key: "seven_day_oauth_apps", label: "Weekly OAuth apps limit", seconds: 604800},
	} {
		value := mapChild(payload, window.key)
		if value == nil {
			continue
		}
		if bar, ok := quotaBarFromWindow(value, window.label); ok {
			bar.Label = window.label
			bar.WindowSeconds = window.seconds
			if precise, ok := numberField(asMap(value), "utilization_precise"); ok {
				bar.Percent = clampPercent(precise)
			}
			bars = append(bars, bar)
		}
	}
	if extra := mapChild(payload, "extra_usage"); extra != nil {
		if bar, ok := quotaBarFromUsage(extra, "Extra usage"); ok {
			bars = append(bars, bar)
		}
	}
	bars = append(bars, quotaBarsFromClaudeResets(payload)...)
	return uniqueQuotaBars(bars)
}

func quotaBarsFromCursorPayload(payload any) []apiQuotaBar {
	plan := mapChild(payload, "planUsage")
	if plan == nil {
		plan = mapPath(payload, "individualUsage", "plan")
	}
	if plan == nil && asMap(payload) == nil {
		return nil
	}
	m := asMap(plan)
	if m == nil {
		m = asMap(payload)
	}
	cursorPct, hasCursor := numberField(m, "autoPercentUsed", "totalPercentUsed")
	otherPct, hasOther := numberField(m, "apiPercentUsed")
	if plan == nil && !hasCursor && !hasOther {
		return nil
	}
	if !hasCursor {
		cursorPct = 0
	}
	if !hasOther {
		otherPct = 0
	}
	reset := cursorResetDetail(payload, m)
	cursorDetail := "Includes Cursor Grok and Composer"
	if reset != "" {
		cursorDetail += " · " + reset
	}
	resetsAt, seconds := cursorCycle(payload, m)
	return uniqueQuotaBars([]apiQuotaBar{
		{Label: "Cursor Models", Percent: clampPercent(cursorPct), Detail: cursorDetail, ResetsAt: resetsAt, WindowSeconds: seconds},
		{Label: "Other Models", Percent: clampPercent(otherPct), Detail: reset, ResetsAt: resetsAt, WindowSeconds: seconds},
	})
}

func cursorCycle(payload any, plan map[string]any) (resetsAt, seconds int64) {
	for _, source := range []map[string]any{plan, asMap(payload)} {
		start := parseQuotaTime(source, "billingCycleStart", "billing_cycle_start", "billingCycleStartMs", "cycleStart")
		end := parseQuotaTime(source, "billingCycleEnd", "billing_cycle_end", "billingCycleEndMs", "cycleEnd")
		if !start.IsZero() && end.After(start) {
			return end.UnixMilli(), int64(end.Sub(start).Seconds())
		}
	}
	return 0, 0
}

func cursorResetDetail(payload any, plan map[string]any) string {
	for _, source := range []map[string]any{plan, asMap(payload)} {
		if source == nil {
			continue
		}
		if detail := resetDetail(source); detail != "" {
			return detail
		}
		when := parseQuotaTime(source, "billingCycleEnd", "billing_cycle_end", "billingCycleEndMs", "cycleEnd")
		if when.IsZero() {
			continue
		}
		return resetDetail(map[string]any{"resets_at": when.Format(time.RFC3339Nano)})
	}
	return ""
}

func quotaBarsFromOpenRouterPayload(payload any) []apiQuotaBar {
	data := mapChild(payload, "data")
	if data == nil {
		return nil
	}
	used, hasUsed := numberField(asMap(data), "total_usage")
	credits, hasCredits := numberField(asMap(data), "total_credits")
	if !hasUsed || !hasCredits || credits <= 0 {
		return nil
	}
	return []apiQuotaBar{{
		Label:   "Credits usage",
		Percent: clampPercent(used / credits * 100),
		Detail:  fmt.Sprintf("$%.2f / $%.2f", used, credits),
	}}
}

func quotaBarsFromGenericPayload(payload any) []apiQuotaBar {
	if rateLimit := mapChild(payload, "rate_limit"); rateLimit != nil {
		var bars []apiQuotaBar
		for _, key := range []string{"primary_window", "secondary_window"} {
			if value := mapChild(rateLimit, key); value != nil {
				if bar, ok := quotaBarFromWindow(value, "Plan usage"); ok {
					bars = append(bars, bar)
				}
			}
		}
		if len(bars) > 0 {
			return uniqueQuotaBars(bars)
		}
	}
	if bar, ok := quotaBarFromUsage(asMap(payload), "Plan usage"); ok {
		return []apiQuotaBar{bar}
	}
	return nil
}

func quotaBarFromWindow(window any, fallback string) (apiQuotaBar, bool) {
	m, ok := window.(map[string]any)
	if !ok {
		return apiQuotaBar{}, false
	}
	percent := numberFieldValue(m, "used_percent", "usedPercentage", "utilization", "percent", "percentage", "pct", "usage_percent")
	if percent < 0 {
		used, hasUsed := numberField(m, "used", "used_usd", "requests_used", "tokens_used", "tokensUsed", "consumed")
		limit, hasLimit := numberField(m, "limit", "limit_usd", "requests_limit", "tokens_limit", "tokensLimit", "allotment", "cap")
		if hasUsed && hasLimit && limit > 0 {
			percent = used / limit * 100
		}
	}
	if percent < 0 {
		return apiQuotaBar{}, false
	}
	seconds, _ := numberField(m, "limit_window_seconds", "window_seconds", "duration_seconds")
	return apiQuotaBar{
		Label:         windowLabel(m, fallback),
		Percent:       clampPercent(percent),
		Detail:        resetDetail(m),
		ResetsAt:      windowResetsAt(m),
		WindowSeconds: int64(seconds),
	}, true
}

func windowResetsAt(m map[string]any) int64 {
	if at := parseQuotaTime(m, "resets_at", "reset_at", "resetsAt", "resetAt"); !at.IsZero() {
		return at.UnixMilli()
	}
	if seconds, ok := numberField(m, "reset_after_seconds", "resetAfterSeconds", "resets_in_seconds", "resetsInSeconds"); ok && seconds > 0 {
		return time.Now().Add(time.Duration(seconds * float64(time.Second))).UnixMilli()
	}
	return 0
}

func quotaBarFromUsage(value any, label string) (apiQuotaBar, bool) {
	m, ok := value.(map[string]any)
	if !ok {
		return apiQuotaBar{}, false
	}
	percent := numberFieldValue(m, "totalPercentUsed", "total_percent_used", "percentUsed", "usedPercent", "percent_used", "used_percentage", "utilization", "percent", "percentage", "pct")
	if percent >= 0 {
		return apiQuotaBar{Label: label, Percent: clampPercent(percent), Detail: resetDetail(m)}, true
	}
	used, hasUsed := numberField(m, "used", "totalSpend", "includedSpend", "consumed", "numRequests", "requests_used", "tokens_used")
	limit, hasLimit := numberField(m, "limit", "individualLimit", "pooledLimit", "maxRequestUsage", "requests_limit", "tokens_limit", "allotment", "cap")
	if hasUsed && hasLimit && limit > 0 {
		return apiQuotaBar{Label: label, Percent: clampPercent(used / limit * 100), Detail: resetDetail(m)}, true
	}
	remaining, hasRemaining := numberField(m, "remaining", "individualRemaining", "pooledRemaining", "left")
	if hasRemaining && hasLimit && limit > 0 {
		return apiQuotaBar{Label: label, Percent: clampPercent((limit - remaining) / limit * 100), Detail: resetDetail(m)}, true
	}
	return apiQuotaBar{}, false
}

func mapChild(value any, key string) any {
	m, ok := value.(map[string]any)
	if !ok {
		return nil
	}
	for name, child := range m {
		if strings.EqualFold(name, key) {
			return child
		}
	}
	return nil
}

func mapPath(value any, keys ...string) any {
	for _, key := range keys {
		value = mapChild(value, key)
		if value == nil {
			return nil
		}
	}
	return value
}

func asMap(value any) map[string]any {
	m, _ := value.(map[string]any)
	return m
}

func numberFieldValue(m map[string]any, names ...string) float64 {
	for _, name := range names {
		if value, ok := numberField(m, name); ok {
			return value
		}
	}
	return -1
}

func numberField(m map[string]any, names ...string) (float64, bool) {
	if m == nil {
		return 0, false
	}
	for key, value := range m {
		for _, name := range names {
			if strings.EqualFold(key, name) {
				return numericValue(value)
			}
		}
	}
	return 0, false
}

func numericValue(value any) (float64, bool) {
	switch number := value.(type) {
	case float64:
		return number, true
	case float32:
		return float64(number), true
	case int:
		return float64(number), true
	case int64:
		return float64(number), true
	case json.Number:
		parsed, err := number.Float64()
		return parsed, err == nil
	case string:
		parsed, err := strconv.ParseFloat(strings.TrimSpace(strings.TrimPrefix(number, "$")), 64)
		return parsed, err == nil
	default:
		return 0, false
	}
}

func windowLabel(m map[string]any, fallback string) string {
	seconds, ok := numberField(m, "limit_window_seconds", "window_seconds", "duration_seconds")
	if ok {
		switch int64(seconds) {
		case 18000:
			return "5-hour limit"
		case 604800:
			return "Weekly limit"
		}
	}
	if label := quotaStringField(m, "label", "title", "name"); label != "" {
		return label
	}
	return fallback
}

func resetDetail(m map[string]any) string {
	seconds, hasSeconds := numberField(m, "reset_after_seconds", "resetAfterSeconds", "resets_in_seconds", "resetsInSeconds")
	resetAt := parseQuotaTime(m, "resets_at", "reset_at", "resetsAt", "resetAt")
	if !hasSeconds && !resetAt.IsZero() {
		seconds = time.Until(resetAt).Seconds()
		hasSeconds = seconds > 0
	}
	if !resetAt.IsZero() {
		detail := "reset " + resetAt.Local().Format("2006-01-02 15:04")
		if hasSeconds && seconds > 0 {
			return detail + " (" + formatDuration(int64(seconds)) + ")"
		}
		return detail
	}
	if hasSeconds && seconds > 0 {
		return "reset " + formatDuration(int64(seconds))
	}
	return ""
}

func quotaTimestamp(timestamp float64) time.Time {
	if timestamp > 1e12 {
		timestamp /= 1000
	}
	if timestamp <= 0 {
		return time.Time{}
	}
	return time.Unix(int64(timestamp), 0)
}

func quotaStringField(m map[string]any, names ...string) string {
	for key, value := range m {
		for _, name := range names {
			if strings.EqualFold(key, name) {
				result, ok := value.(string)
				if ok {
					return strings.TrimSpace(result)
				}
			}
		}
	}
	return ""
}

func uniqueQuotaBars(bars []apiQuotaBar) []apiQuotaBar {
	seen := make(map[string]bool, len(bars))
	out := make([]apiQuotaBar, 0, len(bars))
	for _, bar := range bars {
		key := bar.Label + ":" + fmt.Sprintf("%.4f", bar.Percent)
		if bar.Label == "" || seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, bar)
	}
	return out
}

func formatDuration(seconds int64) string {
	if seconds < 60 {
		return fmt.Sprintf("in %ds", seconds)
	}
	minutes := seconds / 60
	if minutes < 60 {
		return fmt.Sprintf("in %dm", minutes)
	}
	hours := minutes / 60
	minutes %= 60
	if hours >= 24 {
		days := hours / 24
		hours %= 24
		if hours == 0 {
			return fmt.Sprintf("in %dd", days)
		}
		return fmt.Sprintf("in %dd %dh", days, hours)
	}
	if minutes == 0 {
		return fmt.Sprintf("in %dh", hours)
	}
	return fmt.Sprintf("in %dh %dm", hours, minutes)
}

func clampPercent(value float64) float64 {
	if math.IsNaN(value) || math.IsInf(value, 0) || value < 0 {
		return 0
	}
	if value > 100 {
		return 100
	}
	return value
}

// QuotaBarForTest is a narrow test view of a provider quota bar.
type QuotaBarForTest struct {
	AvailableResets int
	Label           string
	Percent         float64
	Detail          string
	ResetsAt        int64
	ExpiresAt       int64
	WindowSeconds   int64
}

// QuotaBarsForTest exposes the pure parser to external package tests.
func QuotaBarsForTest(payload any, kind string) []QuotaBarForTest {
	return quotaBarsForTest(quotaBarsFromPayload(payload, kind))
}

func quotaBarsForTest(bars []apiQuotaBar) []QuotaBarForTest {
	out := make([]QuotaBarForTest, len(bars))
	for i, bar := range bars {
		out[i] = QuotaBarForTest{Label: bar.Label, Percent: bar.Percent, Detail: bar.Detail, AvailableResets: bar.AvailableResets, ResetsAt: bar.ResetsAt, ExpiresAt: bar.ExpiresAt, WindowSeconds: bar.WindowSeconds}
	}
	return out
}

func QuotaErrorFromBodyForTest(status string, body []byte) string {
	return quotaErrorFromBody(status, body)
}
