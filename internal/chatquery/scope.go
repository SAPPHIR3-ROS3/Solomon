package chatquery

import (
	"fmt"
	"strings"
	"time"
)

type Scope struct {
	Project     string
	AllProjects bool
}

type Filter struct {
	ChatID string
	Since  string
	Until  string
}

const timeFormat = "2006-01-02T15:04:05Z"

func (f Filter) conditions(column string) (string, map[string]any, error) {
	var conditions strings.Builder
	arguments := map[string]any{}
	if id := strings.TrimSpace(f.ChatID); id != "" {
		conditions.WriteString(" AND chat_id = :chat")
		arguments["chat"] = id
	}
	for _, bound := range []struct{ name, value, comparison string }{{"since", f.Since, ">="}, {"until", f.Until, "<"}} {
		if strings.TrimSpace(bound.value) == "" {
			continue
		}
		moment, err := parseTime(bound.value, bound.name == "until")
		if err != nil {
			return "", nil, fmt.Errorf("%s: %w", bound.name, err)
		}
		fmt.Fprintf(&conditions, " AND %s %s :%s", column, bound.comparison, bound.name)
		arguments[bound.name] = moment.UTC().Format(timeFormat)
	}
	return conditions.String(), arguments, nil
}

func parseTime(value string, end bool) (time.Time, error) {
	value = strings.TrimSpace(value)
	if day, err := time.ParseInLocation(time.DateOnly, value, time.Local); err == nil {
		if end {
			day = day.AddDate(0, 0, 1)
		}
		return day, nil
	}
	moment, err := time.Parse(time.RFC3339, value)
	if err != nil {
		return time.Time{}, fmt.Errorf("%q is not a date (YYYY-MM-DD) or an RFC 3339 time", value)
	}
	return moment, nil
}

func clamp(value, fallback, maximum int) int {
	if value <= 0 {
		return fallback
	}
	return min(value, maximum)
}
