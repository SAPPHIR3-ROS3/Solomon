package research

import (
	"context"
	"errors"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/webfetch"
)

func ParseJSONArrayForTest(s string) []string { return parseJSONArray(s) }

func IsLowQualityForTest(s string) bool { return isLowQuality(s) }

func ShouldStopFromLLMForTest(s string) bool { return shouldStopFromLLM(s) }

func FallbackQueriesForTest(question, plan string, round int) []string {
	return fallbackQueries(question, plan, round)
}

func DescribeURLForTest(raw string) (fetch, key, group string) {
	info := describeURL(raw)
	return info.fetch, info.key, info.group
}

func PauseLLMErrorForTest(detail string) error { return pauseLLMError(detail) }

func IsPausedLLMForTest(err error) bool { return errors.Is(err, ErrPausedLLM) }

func FormatResearchErrorForTest(msg string) string { return FormatResearchError(msg) }

func ApplyURLAttemptForTest(rec *JobRecord, ev ProgressEvent) { applyURLAttempt(rec, ev) }

func UninvestigatedOptionsForTest(findings []Finding, queries []string) []string {
	used := make(map[string]struct{}, len(queries))
	for _, q := range queries {
		used[q] = struct{}{}
	}
	return uninvestigatedOptions(findings, used)
}

func BudgetFromReviewForTest(raw string) int64 { return budgetFromReview(raw) }

func PoliteFetchForTest(ctx context.Context, robots string, pageURLs []string) []bool {
	e := NewEngine(EngineConfig{})
	e.hosts.fetch = func(context.Context, string, *config.Root) (*webfetch.RobotsRules, error) {
		return webfetch.ParseRobots(robots), nil
	}
	out := make([]bool, 0, len(pageURLs))
	for _, u := range pageURLs {
		out = append(out, e.politeFetch(ctx, u))
	}
	return out
}
