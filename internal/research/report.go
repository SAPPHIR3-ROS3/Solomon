package research

import (
	"context"
	"fmt"
	"strings"

	researchhtml "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/research/html"
)

const (
	finalLedgerChars   = 24000
	finalEvidenceChars = 60000
	stopLedgerChars    = 12000
	timeLimitNotice    = "> Research time limit reached during source gathering. This report covers the sources collected before the deadline.\n\n"
)

func (e *Engine) finalReport(ctx context.Context, question string) (string, error) {
	plan := e.plan
	if plan == "" {
		plan = "(No plan.)"
	}
	prior := ""
	if strings.TrimSpace(e.report) != "" {
		prior = "\n**Earlier analysis (from a previous run):**\n" + truncateContent(e.report, 12000) + "\n"
	}
	ledger := FormatLedger(BuildLedger(e.findings), finalLedgerChars)
	if options := uninvestigatedOptions(e.findings, e.queriesUsed); len(options) > 0 {
		ledger += "\n\n**Options mentioned by sources but not investigated:** " + strings.Join(truncateList(options, 20), "; ")
	}
	prompt := fmt.Sprintf(finalReportPrompt, question, plan, ledger, formatFindingsWithin(e.findings, finalEvidenceChars), prior)
	if extra, ok := categoryOverrides[e.category]; ok {
		prompt += "\n\n" + extra
	}
	text, _, err := e.cfg.LLM.Complete(ctx, prompt, 16000)
	if err != nil || strings.TrimSpace(text) == "" {
		return text, err
	}
	if !researchhtml.HasTLDRSection(text) && ctx.Err() == nil {
		tldr, _, _ := e.cfg.LLM.Complete(ctx, fmt.Sprintf(tldrPrompt, question, text), 2048)
		text = AppendTLDRSection(text, tldr)
	}
	return text, nil
}

// reviewRound asks the model whether the research is complete and lets it revise the token budget
// for gathering, based on what the rounds so far actually cost.
func (e *Engine) reviewRound(ctx context.Context, question string, round int) bool {
	if len(e.findings) == 0 {
		return false
	}
	entries := BuildLedger(e.findings)
	prompt := fmt.Sprintf(stopPrompt, question, e.plan, FormatLedger(entries, stopLedgerChars), e.evidenceGaps(12), round, e.maxRounds, e.budgetStatus())
	raw, _, _ := e.cfg.LLM.Complete(ctx, prompt, 1024)
	e.setTokenBudget(budgetFromReview(raw), fmt.Sprintf("round %d review", round))
	return shouldStopFromLLM(raw)
}

func (e *Engine) fallbackReport(question string) string {
	report := "# Research findings\n\n**Question:** " + question + "\n\n"
	if entries := BuildLedger(e.findings); len(entries) > 0 {
		report += "## Evidence ledger\n\n" + FormatLedger(entries, finalLedgerChars) + "\n\n"
	}
	return report + "## Sources\n\n" + formatFindings(e.findings)
}

// formatFindingsWithin shrinks each finding's evidence so the whole block stays near maxChars.
func formatFindingsWithin(findings []Finding, maxChars int) string {
	if len(findings) == 0 {
		return "(No source evidence.)"
	}
	per := maxChars / len(findings)
	if per > 1600 {
		per = 1600
	}
	if per < 300 {
		per = 300
	}
	return formatFindingsCapped(findings, per)
}

func truncateList(items []string, n int) []string {
	if len(items) > n {
		return items[:n]
	}
	return items
}
