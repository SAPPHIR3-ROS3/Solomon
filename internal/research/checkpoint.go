package research

import (
	"slices"
)

func (e *Engine) applyResume(r *EngineResumeState) {
	e.plan = r.Plan
	if r.Category != "" {
		e.category = r.Category
	}
	e.report = r.Report
	if len(r.Findings) > 0 {
		e.findings = append([]Finding(nil), r.Findings...)
	}
	if r.Round > 0 {
		e.roundCount = r.Round
	}
	e.tokenBudget = r.TokenBudget
	e.tokensUsed.Store(r.TokensUsed)
	for _, q := range r.QueriesUsed {
		e.queriesUsed[q] = struct{}{}
	}
	e.pendingURLs = slices.Clone(r.PendingURLs)
	for _, u := range r.URLsFetched {
		e.urlsFetched[u] = struct{}{}
		e.rememberURL(u)
	}
	for _, page := range e.pendingURLs {
		e.rememberURL(page.URL)
	}
}

func (e *Engine) CheckpointState() EngineResumeState {
	queries := make([]string, 0, len(e.queriesUsed))
	for q := range e.queriesUsed {
		queries = append(queries, q)
	}
	urls := make([]string, 0, len(e.urlsFetched))
	for u := range e.urlsFetched {
		urls = append(urls, u)
	}
	pending := make([]pageCandidate, 0, len(e.retryURLs)+len(e.pendingURLs))
	pending = append(pending, e.retryURLs...)
	pending = append(pending, e.pendingURLs...)
	return EngineResumeState{
		Plan:        e.plan,
		Category:    e.category,
		Report:      e.report,
		Findings:    append([]Finding(nil), e.findings...),
		Round:       e.roundCount,
		QueriesUsed: queries,
		URLsFetched: urls,
		PendingURLs: pending,
	}
}

func applyCheckpoint(rec *JobRecord, cp EngineResumeState) {
	rec.ResearchPlan = cp.Plan
	if cp.Category != "" {
		rec.Category = cp.Category
	}
	rec.EvolvingReport = cp.Report
	rec.Findings = append([]Finding(nil), cp.Findings...)
	rec.Round = cp.Round
	rec.QueriesUsed = append([]string(nil), cp.QueriesUsed...)
	rec.URLsFetched = append([]string(nil), cp.URLsFetched...)
	rec.PendingURLs = slices.Clone(cp.PendingURLs)
}

func pendingFromRecord(rec *JobRecord) []pageCandidate {
	if rec.PendingURLs != nil {
		return rec.PendingURLs
	}
	outcomes := make(map[string]string, len(rec.URLAttempts)+len(rec.Findings))
	for _, attempt := range rec.URLAttempts {
		outcomes[attempt.URL] = attempt.Status
	}
	for _, finding := range rec.Findings {
		outcomes[finding.URL] = URLAttemptOK
	}
	var pending []pageCandidate
	for _, url := range rec.URLsFetched {
		switch outcomes[url] {
		case "", URLAttemptFetchFailed, URLAttemptLLMFailed, URLAttemptParseFailed:
			pending = append(pending, pageCandidate{URL: url})
		}
	}
	return pending
}
