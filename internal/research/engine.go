package research

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync/atomic"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/logging"
	researchhtml "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/research/html"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/search"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/webfetch"
)

type EngineConfig struct {
	Cfg         *config.Root
	Model       string
	Question    string
	Category    string
	LLM         LLMCaller
	Search      search.Engine
	Fetch       webfetch.Fetcher
	Sources     SourceLoader
	Resume      *EngineResumeState
	OnProgress  ProgressFn
	IsCancelled CancelFn
	OnPersist   func(*JobRecord)
}

type Engine struct {
	cfg             EngineConfig
	maxRounds       int
	minRounds       int
	maxURLsPerRound int
	maxContentChars int
	maxTime         time.Duration
	maxEmptyRounds  int

	queriesUsed   map[string]struct{}
	urlsFetched   map[string]struct{}
	pendingURLs   []pageCandidate
	retryURLs     []pageCandidate
	findings      []Finding
	plan          string
	report        string
	category      string
	roundCount    int
	startTime     time.Time
	searchEngine  string
	lastSearchErr string
	lastLLMErr    string
	urlAttempts   []URLAttempt
	urlStatus     map[string]string
	urlStats      JobStats
	urlKeys       map[string]struct{}
	groupUse      map[string]int
	tokenBudget   int64
	tokensUsed    atomic.Int64
	hosts         hostPolicy
}

func NewEngine(cfg EngineConfig) *Engine {
	root := cfg.Cfg
	maxSec := config.ResearchMaxTimeSeconds(root)
	e := &Engine{
		cfg:             cfg,
		maxRounds:       config.EffectiveResearchMaxRounds(root),
		minRounds:       config.DefaultResearchMinRounds,
		maxURLsPerRound: config.EffectiveResearchMaxURLsPerRound(root),
		maxContentChars: config.EffectiveResearchMaxContentChars(root),
		maxTime:         time.Duration(maxSec) * time.Second,
		maxEmptyRounds:  2,
		queriesUsed:     map[string]struct{}{},
		urlsFetched:     map[string]struct{}{},
		urlStatus:       map[string]string{},
		urlKeys:         map[string]struct{}{},
		groupUse:        map[string]int{},
		category:        strings.TrimSpace(cfg.Category),
	}
	if cfg.LLM != nil {
		e.cfg.LLM = countingLLM{inner: cfg.LLM, used: &e.tokensUsed}
	}
	return e
}

type RunMeta struct {
	Plan     string
	Category string
	Report   string
}

var errResearchTimeout = errors.New("research time limit reached")

func (e *Engine) Run(ctx context.Context) (markdown string, findings []Finding, stats JobStats, meta RunMeta, err error) {
	e.startTime = time.Now()
	question := strings.TrimSpace(e.cfg.Question)
	if question == "" {
		return "", nil, JobStats{}, RunMeta{}, fmt.Errorf("empty research question")
	}

	ctx, cancel := context.WithTimeoutCause(ctx, e.maxTime, errResearchTimeout)
	defer cancel()
	defer func() {
		if context.Cause(ctx) != errResearchTimeout {
			return
		}
		findings, stats = e.findings, e.buildStats()
		meta = RunMeta{Plan: e.plan, Category: e.category, Report: e.report}
		if len(findings) == 0 && strings.TrimSpace(e.report) == "" {
			err = errResearchTimeout
			return
		}
		report := e.report
		if markdown != "" {
			report = strings.TrimPrefix(markdown, timeLimitNotice)
		} else if len(findings) > 0 {
			report = e.fallbackReport(question)
		}
		markdown = "> Research time limit reached. This report contains the results collected before the deadline.\n\n" + report
		err = nil
	}()
	// Gathering stops early enough to leave a third of the budget for writing the final report.
	gctx, gcancel := context.WithTimeout(ctx, e.maxTime-e.maxTime/3)
	defer gcancel()

	startRound := 1
	if r := e.cfg.Resume; r != nil {
		e.applyResume(r)
		if r.Round > 0 {
			startRound = r.Round
		}
		if r.Writing {
			startRound = e.maxRounds + 1
		}
	} else {
		e.emit(ProgressEvent{Phase: PhasePlanning})
		planRaw, _, planErr := e.cfg.LLM.Complete(gctx, fmt.Sprintf(researchPlanPrompt, question), 4096)
		e.noteLLMErr(planErr)
		if planErr == nil {
			obj := parseJSONObject(planRaw)
			e.setTokenBudget(parseTokenBudget(obj["token_budget"]), "plan")
			e.plan = planFromJSON(obj)
			if e.plan == "" {
				e.plan = planRaw
			}
		}
	}

	if gctx.Err() == nil && e.category == "" {
		catRaw, _, catErr := e.cfg.LLM.Complete(gctx, fmt.Sprintf(classifyCategoryPrompt, question), 256)
		e.noteLLMErr(catErr)
		e.category = normalizeCategory(catRaw)
	}

	if startRound <= e.maxRounds {
		e.findings = append(e.findings, e.collectSources(gctx, question)...)
	}
	if result, done := e.gather(gctx, question, startRound); done {
		return result.markdown, result.findings, e.buildStats(), RunMeta{Plan: e.plan, Category: e.category, Report: e.report}, result.err
	}

	if ctx.Err() != nil {
		return e.report, e.findings, e.buildStats(), RunMeta{Plan: e.plan, Category: e.category, Report: e.report}, ctx.Err()
	}
	gatherTimedOut := gctx.Err() != nil
	meta = RunMeta{Plan: e.plan, Category: e.category, Report: e.report}
	if len(e.findings) == 0 && strings.TrimSpace(e.report) == "" {
		switch {
		case gatherTimedOut:
			return "", nil, e.buildStats(), meta, errResearchTimeout
		case e.lastLLMErr != "":
			return "", e.findings, e.buildStats(), meta, pauseLLMError(e.lastLLMErr)
		default:
			return "", nil, e.buildStats(), meta, fmt.Errorf("%s", e.gatherFailureMessage())
		}
	}

	e.emit(ProgressEvent{Phase: PhaseWriting})
	final, err := e.finalReport(ctx, question)
	if err != nil && ctx.Err() == nil && !e.cancelled() {
		e.roundCount = max(e.roundCount, e.maxRounds)
		return "", e.findings, e.buildStats(), meta, pauseLLMError(err.Error())
	}
	if err != nil || strings.TrimSpace(final) == "" {
		final = e.fallbackReport(question)
	}
	if gatherTimedOut {
		final = timeLimitNotice + final
	}
	markdown = final
	return markdown, e.findings, e.buildStats(), meta, nil
}

type gatherResult struct {
	markdown string
	findings []Finding
	err      error
}

// gather runs the search rounds. It returns done=true when the job must end without a final report.
func (e *Engine) gather(ctx context.Context, question string, startRound int) (gatherResult, bool) {
	consecutiveEmpty := 0
	for round := startRound; round <= e.maxRounds; round++ {
		e.roundCount = round
		if e.cancelled() {
			logging.Log(logging.INFO_LOG_LEVEL, "research engine cancelled")
			return gatherResult{markdown: e.report, findings: e.findings, err: context.Canceled}, true
		}
		if ctx.Err() != nil {
			return gatherResult{}, false
		}

		var queries []string
		if len(e.pendingURLs) == 0 || (e.cfg.Resume == nil && len(e.pendingURLs) < e.roundBudget(round)) {
			queries = e.generateQueries(ctx, question, round)
		}
		if ctx.Err() != nil {
			return gatherResult{}, false
		}
		if len(queries) == 0 && len(e.pendingURLs) == 0 {
			if e.lastLLMErr != "" {
				return gatherResult{findings: e.findings, err: pauseLLMError(e.lastLLMErr)}, true
			}
			return gatherResult{}, false
		}
		if len(queries) > 0 {
			e.emit(ProgressEvent{Phase: PhaseSearching, Round: round, MaxRounds: e.maxRounds, QueryPreview: queries[0]})
		}

		roundFindings, newURLs, llmDown := e.searchAndExtract(ctx, question, queries, round)
		e.findings = append(e.findings, roundFindings...)
		if ctx.Err() != nil {
			return gatherResult{}, false
		}
		if llmDown && len(roundFindings) == 0 {
			return gatherResult{findings: e.findings, err: pauseLLMError(e.lastLLMErr)}, true
		}
		if len(roundFindings) > 0 {
			consecutiveEmpty = 0
		} else if newURLs == 0 {
			consecutiveEmpty++
			if consecutiveEmpty >= e.maxEmptyRounds {
				if len(e.findings) == 0 {
					errMsg := "web search returned no results"
					if e.lastSearchErr != "" {
						errMsg += ": " + e.lastSearchErr
					}
					logging.Log(logging.WARNING_LOG_LEVEL, "research engine no search results", logging.LogOptions{Params: map[string]any{"err": errMsg}})
					return gatherResult{err: fmt.Errorf("%s", errMsg)}, true
				}
				return gatherResult{}, false
			}
		}
		if len(e.findings) > 0 {
			e.emit(ProgressEvent{Phase: PhaseAnalyzing, Round: round, MaxRounds: e.maxRounds})
		}
		if round < e.maxRounds {
			stop := e.reviewRound(ctx, question, round)
			if e.budgetSpent() {
				logging.Log(logging.INFO_LOG_LEVEL, "research token budget reached", logging.LogOptions{Params: map[string]any{"status": e.budgetStatus(), "round": round}})
				return gatherResult{}, false
			}
			if round >= e.minRounds && len(e.pendingURLs) == 0 && stop {
				return gatherResult{}, false
			}
		}
	}
	return gatherResult{}, false
}

func (e *Engine) RenderHTML(title, markdown string, stats JobStats) (string, error) {
	return researchhtml.Render(researchhtml.Input{
		Title:    title,
		Question: e.cfg.Question,
		Markdown: markdown,
		Findings: toHTMLFindings(e.findings),
		Stats:    toHTMLStats(stats),
	})
}

func toHTMLFindings(in []Finding) []researchhtml.Source {
	out := make([]researchhtml.Source, 0, len(in))
	seen := map[string]struct{}{}
	for _, f := range in {
		if f.URL == "" {
			continue
		}
		if _, ok := seen[f.URL]; ok {
			continue
		}
		seen[f.URL] = struct{}{}
		out = append(out, researchhtml.Source{URL: f.URL, Title: f.Title})
	}
	return out
}

func toHTMLStats(s JobStats) researchhtml.Stats {
	return researchhtml.Stats{
		DurationSecs: s.DurationSecs,
		Usage:        s.formatUsage(),
		Rounds:       s.Rounds,
		Queries:      s.Queries,
		URLs:         s.URLs,
		Findings:     s.Findings,
		SearchEngine: s.SearchEngine,
		Model:        s.Model,
	}
}

func (e *Engine) buildStats() JobStats {
	elapsed := time.Since(e.startTime).Seconds()
	stats := JobStats{
		DurationSecs: elapsed,
		Rounds:       e.roundCount,
		Queries:      len(e.queriesUsed),
		URLs:         len(e.urlsFetched),
		Findings:     len(e.findings),
		SearchEngine: e.searchEngine,
		Model:        e.cfg.Model,
		Category:     e.category,
		TokenBudget:  e.tokenBudget,
		BudgetTokens: e.tokensUsed.Load(),
	}
	copyURLStats(&stats, e.urlStats)
	return stats
}

func (e *Engine) emit(ev ProgressEvent) {
	ev.TotalQueries = len(e.queriesUsed)
	ev.TotalSources = len(e.urlsFetched)
	ev.TokenBudget, ev.BudgetTokens = e.tokenBudget, e.tokensUsed.Load()
	if ev.Phase == PhaseAnalyzing || ev.Phase == PhaseWriting {
		ev.TotalFindings = len(e.findings)
	}
	if e.cfg.OnProgress != nil {
		e.cfg.OnProgress(ev)
	}
}

func (e *Engine) cancelled() bool {
	return e.cfg.IsCancelled != nil && e.cfg.IsCancelled()
}

func (e *Engine) noteLLMErr(err error) {
	if err != nil {
		e.lastLLMErr = err.Error()
	}
}

func (e *Engine) gatherFailureMessage() string {
	if e.lastLLMErr != "" {
		return "no information gathered: LLM failed — " + e.lastLLMErr
	}
	if e.lastSearchErr != "" {
		return "no information gathered: web search failed — " + e.lastSearchErr
	}
	return "no information gathered"
}
