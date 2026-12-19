package test

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/llm/apitype"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/llm/transport"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/research"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/search"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/webfetch"
)

type limitsSearch struct{}

func (limitsSearch) Search(_ context.Context, req search.Request) (search.Response, error) {
	return search.Response{Hits: []search.Hit{{URL: "https://example.test/" + req.Query}}}, nil
}

type limitsFetch func(context.Context, webfetch.Request) (webfetch.Result, error)

func (f limitsFetch) Fetch(ctx context.Context, req webfetch.Request) (webfetch.Result, error) {
	return f(ctx, req)
}

type limitsLLM func(context.Context, string) (string, error)

func (f limitsLLM) Complete(ctx context.Context, prompt string, _ int) (string, apitype.UsageStats, error) {
	text, err := f(ctx, prompt)
	return text, apitype.UsageStats{}, err
}

func limitsCompletion(_ context.Context, prompt string) (string, error) {
	switch {
	case strings.Contains(prompt, "focused search queries"):
		return `["one","two","three"]`, nil
	case strings.Contains(prompt, "extracting research evidence"):
		return `{"summary":"A useful source provides evidence relevant to the research question.","evidence":"Verified finding."}`, nil
	default:
		return "Research report", nil
	}
}

func TestResearchURLLimitAppliesAcrossQueries(t *testing.T) {
	fetches := 0
	engine := research.NewEngine(research.EngineConfig{
		Cfg:      &config.Root{WebSearchEngine: search.InternalEngineName, ResearchMaxRounds: 1, ResearchMaxURLsPerRound: 1},
		Question: "research question",
		Category: "general",
		Search:   limitsSearch{},
		LLM:      limitsLLM(limitsCompletion),
		Fetch: limitsFetch(func(context.Context, webfetch.Request) (webfetch.Result, error) {
			fetches++
			return webfetch.Result{Markdown: "Evidence"}, nil
		}),
	})
	_, findings, stats, _, err := engine.Run(context.Background())
	if err != nil || len(findings) != 2 || stats.URLs != 2 || fetches != 2 {
		t.Fatalf("findings=%d, URLs=%d, fetches=%d, error=%v", len(findings), stats.URLs, fetches, err)
	}
}

func TestResearchTimeoutStopsGatheringAndStillWritesReport(t *testing.T) {
	var completionErr error
	engine := research.NewEngine(research.EngineConfig{
		Cfg:      &config.Root{WebSearchEngine: search.InternalEngineName, ResearchTimeoutSeconds: 1, ResearchMaxRounds: 1, ResearchMaxURLsPerRound: 2},
		Question: "research question",
		Category: "general",
		Search:   limitsSearch{},
		LLM: limitsLLM(func(ctx context.Context, prompt string) (string, error) {
			if strings.Contains(prompt, "extracting research evidence") && strings.Contains(prompt, "Evidence two") {
				select {
				case <-ctx.Done():
					completionErr = ctx.Err()
					return "", completionErr
				case <-time.After(3 * time.Second):
					return "", errors.New("completion did not receive the job deadline")
				}
			}
			return limitsCompletion(ctx, prompt)
		}),
		Fetch: limitsFetch(func(_ context.Context, req webfetch.Request) (webfetch.Result, error) {
			_, tail, _ := strings.Cut(req.URL, "https://example.test/")
			return webfetch.Result{Markdown: "Evidence " + tail}, nil
		}),
	})
	markdown, findings, _, _, err := engine.Run(context.Background())
	if err != nil || !errors.Is(completionErr, context.DeadlineExceeded) || len(findings) != 1 || !strings.Contains(markdown, "Research time limit reached") || !strings.Contains(markdown, "Research report") || findings[0].Evidence != "Verified finding." {
		t.Fatalf("findings=%d, report=%q, error=%v, completion error=%v", len(findings), markdown, err, completionErr)
	}
}

func TestResearchRetrySharesTheRoundBudget(t *testing.T) {
	for _, tc := range []struct {
		name     string
		status   int
		limit    int
		failing  string
		recover  bool
		want     []string
		findings int
	}{
		{"transient recovers within budget", http.StatusServiceUnavailable, 1, "one", true, []string{"one", "one"}, 1},
		{"persistent failure retries once", http.StatusServiceUnavailable, 2, "one", false, []string{"one", "one", "two", "three"}, 2},
		{"permanent failure skips the retry", http.StatusNotFound, 1, "one", false, []string{"one", "two"}, 1},
		{"last slot permits no retry", http.StatusServiceUnavailable, 1, "two", false, []string{"one", "two"}, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var attempts []string
			engine := research.NewEngine(research.EngineConfig{
				Cfg:      &config.Root{WebSearchEngine: search.InternalEngineName, ResearchMaxRounds: 1, ResearchMaxURLsPerRound: tc.limit},
				Question: "research question",
				Category: "general",
				Search:   limitsSearch{},
				LLM:      limitsLLM(limitsCompletion),
				Fetch: limitsFetch(func(_ context.Context, req webfetch.Request) (webfetch.Result, error) {
					page := strings.TrimPrefix(req.URL, "https://example.test/")
					attempts = append(attempts, page)
					if page == tc.failing && (!tc.recover || len(attempts) == 1) {
						return webfetch.Result{}, transport.NewProviderHTTPError(tc.status, "", time.Millisecond)
					}
					return webfetch.Result{Markdown: "Evidence"}, nil
				}),
			})
			_, findings, stats, _, err := engine.Run(context.Background())
			if !slices.Equal(attempts, tc.want) {
				t.Fatalf("fetch attempts = %v, want %v", attempts, tc.want)
			}
			if err != nil || len(findings) != tc.findings || stats.Findings != tc.findings {
				t.Fatalf("findings = %d, stats = %+v, error = %v", len(findings), stats, err)
			}
		})
	}
}
