package research

import (
	"context"
	"strings"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/search"
)

type pageCandidate struct {
	URL   string `json:"url"`
	Title string `json:"title,omitempty"`
}

func (e *Engine) searchAndExtract(ctx context.Context, question string, queries []string, round int) ([]Finding, int, bool) {
	budget := e.roundBudget(round)
	e.queueSearchResults(ctx, queries, budget)

	candidates := len(e.pendingURLs)
	if candidates > 0 {
		e.emit(ProgressEvent{Phase: PhaseReading, Round: round, MaxRounds: e.maxRounds})
	}

	var findings []Finding
	remaining := budget
	for remaining > 0 && len(e.pendingURLs) > 0 && !e.cancelled() && ctx.Err() == nil {
		page := e.pendingURLs[0]
		e.pendingURLs = e.pendingURLs[1:]
		e.urlsFetched[page.URL] = struct{}{}
		finding, attempts, retryOnResume := e.fetchAndExtract(ctx, question, page.URL, page.Title, remaining > 1)
		remaining -= attempts
		if finding.URL != "" {
			findings = append(findings, finding)
		}
		if retryOnResume {
			e.retryURLs = append(e.retryURLs, page)
		}
		if e.urlStatus[page.URL] == URLAttemptLLMFailed {
			return findings, candidates, true
		}
	}
	return findings, candidates, false
}

// queueSearchResults runs every query, then takes hits rank by rank across queries so one query
// cannot fill the whole round with pages about the same subject.
func (e *Engine) queueSearchResults(ctx context.Context, queries []string, budget int) {
	engine := e.cfg.Cfg.EffectiveWebSearchEngine()
	e.searchEngine = engine
	roundGroups := make(map[string]int, len(e.pendingURLs))
	for _, page := range e.pendingURLs {
		roundGroups[describeURL(page.URL).group]++
	}
	var results [][]search.Hit
	for _, query := range queries {
		if len(e.pendingURLs) >= budget || e.cancelled() || ctx.Err() != nil {
			break
		}
		resp, err := runSearch(ctx, e.cfg.Cfg, engine, query, 10, e.cfg.Search)
		if err != nil {
			e.lastSearchErr = err.Error()
			e.recordSearchFailure(query, err)
			continue
		}
		results = append(results, resp.Hits)
	}
	for rank := 0; len(e.pendingURLs) < budget; rank++ {
		more := false
		for _, hits := range results {
			if rank >= len(hits) || len(e.pendingURLs) >= budget {
				continue
			}
			more = true
			e.queueHit(hits[rank], roundGroups)
		}
		if !more {
			return
		}
	}
}

func (e *Engine) queueHit(hit search.Hit, roundGroups map[string]int) {
	if strings.TrimSpace(hit.URL) == "" || e.knownURL(hit.URL) {
		return
	}
	info := describeURL(hit.URL)
	if roundGroups[info.group] >= maxURLsPerGroupPerRound || e.groupUse[info.group] >= maxURLsPerGroupPerJob {
		return
	}
	roundGroups[info.group]++
	e.rememberURL(info.fetch)
	e.pendingURLs = append(e.pendingURLs, pageCandidate{URL: info.fetch, Title: hit.Title})
}

// roundBudget doubles the discovery round so the landscape is mapped from more overview sources.
func (e *Engine) roundBudget(round int) int {
	if round == 1 {
		return e.maxURLsPerRound * 2
	}
	return e.maxURLsPerRound
}
