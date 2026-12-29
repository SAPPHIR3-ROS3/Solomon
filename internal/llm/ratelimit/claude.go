package ratelimit

import (
	"regexp"
	"strings"
	"time"
	_ "time/tzdata"
)

var claudeResetClock = regexp.MustCompile(`(?i)^you['’]ve hit your (?:(?:\d+-hour|weekly)(?: [\w-]+)? )?limit\s*·\s*resets\s+(\d{1,2}(?::\d{2})?)\s*(am|pm)\s*\(([a-z0-9_+/-]+)\)$`)

func ClaudeClockResetTime(message string, observed time.Time) time.Time {
	match := claudeResetClock.FindStringSubmatch(strings.TrimSpace(message))
	if match == nil || observed.IsZero() {
		return time.Time{}
	}
	location, err := time.LoadLocation(match[3])
	if err != nil {
		return time.Time{}
	}
	clock := match[1]
	if !strings.Contains(clock, ":") {
		clock += ":00"
	}
	parsed, err := time.Parse("3:04pm", clock+strings.ToLower(match[2]))
	if err != nil {
		return time.Time{}
	}
	local := observed.In(location)
	reset := time.Date(local.Year(), local.Month(), local.Day(), parsed.Hour(), parsed.Minute(), 0, 0, location)
	if reset.Before(local.Truncate(time.Minute)) {
		reset = reset.AddDate(0, 0, 1)
	}
	return reset
}
