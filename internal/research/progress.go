package research

import (
	"fmt"
	"strings"
)

func FormatProgressLine(rec JobRecord, ev ProgressEvent) string {
	if ev.URL != "" || ev.Message == URLAttemptSearchFailed {
		return FormatURLAttemptLine(rec, ev)
	}
	title := strings.TrimSpace(rec.Title)
	if title == "" {
		title = rec.Slug
	}
	switch ev.Phase {
	case PhasePlanning:
		return fmt.Sprintf("research %s — planning", title)
	case PhaseSearching:
		if ev.Round > 0 {
			line := fmt.Sprintf("research %s — round %d/%d — searching", title, ev.Round, rec.MaxRounds)
			if ev.QueryPreview != "" {
				line += " — " + ev.QueryPreview
			}
			return line
		}
		return fmt.Sprintf("research %s — searching", title)
	case PhaseReading:
		return fmt.Sprintf("research %s — round %d/%d — reading (%d sources)", title, ev.Round, rec.MaxRounds, ev.TotalSources)
	case PhaseAnalyzing:
		line := fmt.Sprintf("research %s — round %d/%d — analyzing (%d findings)", title, ev.Round, rec.MaxRounds, ev.TotalFindings)
		if budget := formatBudget(ev.BudgetTokens, ev.TokenBudget); budget != "" {
			line += " — " + budget
		}
		return line
	case PhaseWriting:
		return fmt.Sprintf("research %s — writing report", title)
	default:
		return fmt.Sprintf("research %s — %s", title, ev.Phase)
	}
}

func FormatJobStatsLine(rec JobRecord) string {
	q, u, f := rec.Stats.Queries, rec.Stats.URLs, rec.Stats.Findings
	if f == 0 && len(rec.Findings) > 0 {
		f = len(rec.Findings)
	}
	if rec.Status != StatusRunning && rec.Status != StatusPaused && q == 0 && u == 0 && f == 0 && rec.Stats.UsageCalls == 0 && FormatURLFailureSummary(rec.Stats) == "" {
		return ""
	}
	line := fmt.Sprintf("%d queries · %d urls · %d findings", q, u, f)
	if summary := FormatURLFailureSummary(rec.Stats); summary != "" {
		line += " · " + summary
	}
	if rec.Stats.UsageCalls > 0 {
		line += " · " + rec.Stats.formatUsage()
	}
	if budget := formatBudget(rec.Stats.BudgetTokens, rec.Stats.TokenBudget); budget != "" {
		line += " · " + budget
	}
	return line
}

func FormatPausedMessage(rec JobRecord) string {
	title := strings.TrimSpace(rec.Title)
	if title == "" {
		title = rec.Slug
	}
	msg := fmt.Sprintf("research %s paused (LLM unavailable)", title)
	if rec.Error != "" {
		msg += "\n\t" + FormatResearchError(rec.Error)
	}
	msg += "\n\tresume with /research resume " + rec.ID
	return msg
}

func pauseDetail(err error) string {
	if err == nil {
		return ""
	}
	msg := err.Error()
	prefix := ErrPausedLLM.Error()
	if strings.HasPrefix(msg, prefix) {
		msg = strings.TrimSpace(strings.TrimPrefix(msg, prefix))
		msg = strings.TrimPrefix(msg, ":")
		return strings.TrimSpace(msg)
	}
	return msg
}

func FormatDoneMessage(rec JobRecord) string {
	title := strings.TrimSpace(rec.Title)
	if title == "" {
		title = rec.Slug
	}
	msg := fmt.Sprintf("research %s done\n\t%s", title, rec.HTMLPath)
	if rec.Stats.DurationSecs > 0 {
		msg += fmt.Sprintf("\n\t%.1fs · %d rounds · %d urls", rec.Stats.DurationSecs, rec.Stats.Rounds, rec.Stats.URLs)
	}
	msg += "\n\t" + rec.Stats.formatUsage()
	return msg
}
