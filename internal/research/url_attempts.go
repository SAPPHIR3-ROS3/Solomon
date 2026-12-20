package research

import (
	"fmt"
	"strings"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/logging"
)

const (
	URLAttemptOK           = "ok"
	URLAttemptFetchFailed  = "fetch_failed"
	URLEmptyContent        = "empty_content"
	URLAttemptLLMFailed    = "llm_failed"
	URLAttemptLowQuality   = "low_quality"
	URLAttemptParseFailed  = "parse_failed"
	URLAttemptSearchFailed = "search_failed"

	URLAttemptRobotsBlocked = "robots_blocked"
)

type URLAttempt struct {
	URL    string    `json:"url"`
	Status string    `json:"status"`
	Detail string    `json:"detail,omitempty"`
	At     time.Time `json:"at,omitempty"`
}

func (e *Engine) recordURLAttempt(pageURL, status, detail string) {
	detail = compactResearchError(detail)
	if len(e.urlAttempts) < 300 {
		e.urlAttempts = append(e.urlAttempts, URLAttempt{
			URL:    pageURL,
			Status: status,
			Detail: detail,
			At:     time.Now().UTC(),
		})
	}
	previous := e.urlStatus[pageURL]
	e.urlStatus[pageURL] = status
	adjustURLStat(&e.urlStats, previous, -1)
	adjustURLStat(&e.urlStats, status, 1)
	logging.Log(logging.WARNING_LOG_LEVEL, "research url "+status, logging.LogOptions{Params: map[string]any{
		"url":    pageURL,
		"detail": detail,
		"round":  e.roundCount,
	}})
	if e.cfg.OnProgress != nil {
		e.cfg.OnProgress(ProgressEvent{
			Phase:     PhaseReading,
			Round:     e.roundCount,
			MaxRounds: e.maxRounds,
			URL:       pageURL,
			Message:   status,
			Title:     detail,
			Previous:  previous,
		})
	}
}

func (e *Engine) recordSearchFailure(query string, err error) {
	detail := ""
	if err != nil {
		detail = err.Error()
	}
	e.urlStats.SearchFailures++
	logging.Log(logging.WARNING_LOG_LEVEL, "research search failed", logging.LogOptions{Params: map[string]any{
		"query": query,
		"err":   detail,
		"round": e.roundCount,
	}})
	if e.cfg.OnProgress != nil {
		e.cfg.OnProgress(ProgressEvent{
			Phase:        PhaseSearching,
			Round:        e.roundCount,
			MaxRounds:    e.maxRounds,
			QueryPreview: query,
			Message:      URLAttemptSearchFailed,
			Title:        compactResearchError(detail),
		})
	}
}

func applyURLAttempt(rec *JobRecord, ev ProgressEvent) {
	if ev.URL == "" && ev.Message != URLAttemptSearchFailed {
		return
	}
	if ev.URL != "" {
		if len(rec.URLAttempts) < 300 {
			rec.URLAttempts = append(rec.URLAttempts, URLAttempt{
				URL:    ev.URL,
				Status: ev.Message,
				Detail: ev.Title,
				At:     time.Now().UTC(),
			})
		}
	}
	adjustURLStat(&rec.Stats, ev.Previous, -1)
	adjustURLStat(&rec.Stats, ev.Message, 1)
}

// restoreURLAttempts rebuilds per-URL outcomes so retried URLs count once, by their latest status.
func (e *Engine) restoreURLAttempts(stats JobStats, attempts []URLAttempt) {
	e.urlAttempts = append([]URLAttempt(nil), attempts...)
	e.urlStats.SearchFailures = stats.SearchFailures
	for _, attempt := range attempts {
		e.urlStatus[attempt.URL] = attempt.Status
	}
	if len(attempts) < 300 {
		for _, status := range e.urlStatus {
			adjustURLStat(&e.urlStats, status, 1)
		}
		return
	}
	copyURLStats(&e.urlStats, stats)
}

func copyURLStats(dst *JobStats, src JobStats) {
	dst.URLReadOK = src.URLReadOK
	dst.URLFetchFailed = src.URLFetchFailed
	dst.URLEmptyContent = src.URLEmptyContent
	dst.URLLLMFailed = src.URLLLMFailed
	dst.URLLowQuality = src.URLLowQuality
	dst.URLParseFailed = src.URLParseFailed
	dst.URLRobotsBlocked = src.URLRobotsBlocked
	dst.SearchFailures = src.SearchFailures
}

func adjustURLStat(st *JobStats, status string, delta int) {
	switch status {
	case URLAttemptOK:
		st.URLReadOK += delta
	case URLAttemptFetchFailed:
		st.URLFetchFailed += delta
	case URLEmptyContent:
		st.URLEmptyContent += delta
	case URLAttemptLLMFailed:
		st.URLLLMFailed += delta
	case URLAttemptLowQuality:
		st.URLLowQuality += delta
	case URLAttemptParseFailed:
		st.URLParseFailed += delta
	case URLAttemptSearchFailed:
		st.SearchFailures += delta
	case URLAttemptRobotsBlocked:
		st.URLRobotsBlocked += delta
	}
}

func FormatURLAttemptLine(rec JobRecord, ev ProgressEvent) string {
	title := strings.TrimSpace(rec.Title)
	if title == "" {
		title = rec.Slug
	}
	if ev.Message == URLAttemptSearchFailed {
		q := strings.TrimSpace(ev.QueryPreview)
		if q == "" {
			q = "query"
		}
		line := fmt.Sprintf("research %s — search failed — %s", title, q)
		if d := strings.TrimSpace(ev.Title); d != "" {
			line += " — " + d
		}
		return line
	}
	line := fmt.Sprintf("research %s — %s — %s", title, urlAttemptLabel(ev.Message), ev.URL)
	if d := strings.TrimSpace(ev.Title); d != "" {
		line += " — " + d
	}
	return line
}

func urlAttemptLabel(status string) string {
	switch status {
	case URLAttemptFetchFailed:
		return "fetch failed"
	case URLEmptyContent:
		return "empty page"
	case URLAttemptLLMFailed:
		return "LLM extract failed"
	case URLAttemptLowQuality:
		return "low quality"
	case URLAttemptParseFailed:
		return "parse failed"
	case URLAttemptRobotsBlocked:
		return "blocked by robots.txt"
	case URLAttemptOK:
		return "read ok"
	default:
		return status
	}
}

func FormatURLFailureSummary(st JobStats) string {
	var parts []string
	if st.URLFetchFailed > 0 {
		parts = append(parts, fmt.Sprintf("%d fetch", st.URLFetchFailed))
	}
	if st.URLEmptyContent > 0 {
		parts = append(parts, fmt.Sprintf("%d empty", st.URLEmptyContent))
	}
	if st.URLLLMFailed > 0 {
		parts = append(parts, fmt.Sprintf("%d llm", st.URLLLMFailed))
	}
	if st.URLLowQuality > 0 {
		parts = append(parts, fmt.Sprintf("%d low quality", st.URLLowQuality))
	}
	if st.URLParseFailed > 0 {
		parts = append(parts, fmt.Sprintf("%d parse", st.URLParseFailed))
	}
	if st.SearchFailures > 0 {
		parts = append(parts, fmt.Sprintf("%d search", st.SearchFailures))
	}
	summary := ""
	if len(parts) > 0 {
		summary = strings.Join(parts, ", ") + " failed"
	}
	if st.URLRobotsBlocked > 0 {
		if summary != "" {
			summary += ", "
		}
		summary += fmt.Sprintf("%d blocked by robots.txt", st.URLRobotsBlocked)
	}
	return summary
}

func isURLFailureEvent(ev ProgressEvent) bool {
	switch ev.Message {
	case URLAttemptFetchFailed, URLEmptyContent, URLAttemptLLMFailed, URLAttemptLowQuality, URLAttemptParseFailed, URLAttemptSearchFailed:
		return true
	default:
		return false
	}
}
