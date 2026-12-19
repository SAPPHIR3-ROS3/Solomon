package test

import (
	"context"
	"strings"
	"sync"
	"testing"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/llm/apitype"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/research"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/search"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/webfetch"
)

func TestResearchParsesReviewBudget(t *testing.T) {
	for raw, want := range map[string]int64{
		"NO — more sources needed\nBUDGET: 600,000":           600_000,
		"YES, done\nBUDGET: 1.2M":                             1_200_000,
		"NO, the budget allows more\n**BUDGET:** 450k tokens": 450_000,
		"NO\nBUDGET: 10":                                      50_000,
		"YES — complete":                                      0,
		"NO, budget: 200k so far is fine\nBUDGET: 900000":     900_000,
		"NO, need more\nBUDGET: 999,999,999,999":              10_000_000,
	} {
		if got := research.BudgetFromReviewForTest(raw); got != want {
			t.Errorf("budget(%q) = %d, want %d", raw, got, want)
		}
	}
}

type budgetLLM struct {
	review string
	mu     sync.Mutex
	rounds []string
}

func (b *budgetLLM) Complete(_ context.Context, prompt string, _ int) (string, apitype.UsageStats, error) {
	usage := apitype.UsageStats{Reported: true, TotalTokens: 40_000}
	switch {
	case strings.Contains(prompt, "research strategist"):
		return `{"sub_questions":["a"],"token_budget":100000}`, usage, nil
	case strings.Contains(prompt, "planning web searches"):
		b.mu.Lock()
		b.rounds = append(b.rounds, prompt)
		b.mu.Unlock()
		return `["query ` + string(rune('a'+len(b.rounds))) + `"]`, usage, nil
	case strings.Contains(prompt, "comprehensive enough"):
		return b.review, usage, nil
	case strings.Contains(prompt, "extracting research evidence"):
		return `{"relevant":true,"summary":"A useful source with evidence.","evidence":"Verified finding."}`, usage, nil
	}
	return "Research report", usage, nil
}

func runBudgetResearch(t *testing.T, review string) (*budgetLLM, research.JobStats) {
	t.Helper()
	llm := &budgetLLM{review: review}
	engine := research.NewEngine(research.EngineConfig{
		Cfg:      &config.Root{WebSearchEngine: search.InternalEngineName, ResearchMaxRounds: 3, ResearchMaxURLsPerRound: 1},
		Question: "which option is best",
		Category: "general",
		Search:   perQuerySearch{},
		LLM:      llm,
		Fetch: limitsFetch(func(context.Context, webfetch.Request) (webfetch.Result, error) {
			return webfetch.Result{Markdown: "Evidence"}, nil
		}),
	})
	_, _, stats, _, err := engine.Run(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return llm, stats
}

func TestResearchStopsGatheringWhenModelBudgetIsSpent(t *testing.T) {
	llm, stats := runBudgetResearch(t, "NO — more sources needed\nBUDGET: 100000")
	if len(llm.rounds) != 1 || stats.TokenBudget != 100_000 || stats.BudgetTokens < 100_000 {
		t.Fatalf("rounds = %d, stats = %+v", len(llm.rounds), stats)
	}
}

func TestResearchModelCanRaiseBudgetEachRound(t *testing.T) {
	llm, stats := runBudgetResearch(t, "NO — more sources needed\nBUDGET: 5M")
	if len(llm.rounds) != 3 || stats.TokenBudget != 5_000_000 {
		t.Fatalf("rounds = %d, stats = %+v", len(llm.rounds), stats)
	}
}
