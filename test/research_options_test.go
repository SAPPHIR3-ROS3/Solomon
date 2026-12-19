package test

import (
	"context"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/search"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/webfetch"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/research"
)

func TestResearchTracksUninvestigatedOptions(t *testing.T) {
	findings := []research.Finding{
		{
			URL:     "https://huggingface.co/blog/new-model",
			Claims:  []research.Claim{{Subject: "Qwen4-35B-A3B", Attribute: "context", Value: "1M"}, {Subject: "GLM-5.1", Attribute: "license", Value: "MIT"}},
			Options: []string{"Qwen4-35B-A3B", "Qwen3.8-Flash-Next", "Inkling2 Mini", "GLM-5"},
		},
		{
			URL:     "https://example.com/roundup",
			Claims:  []research.Claim{{Subject: "BrowseComp leaderboard", Attribute: "Unheard Model X score", Value: "84.5%"}},
			Options: []string{"qwen 3.8 flash next", "Kimi K3", "Unheard Model X"},
		},
	}
	got := research.UninvestigatedOptionsForTest(findings, []string{"Kimi K3 model card"})
	want := []string{"Unheard Model X (in 1 data point)", "Qwen3.8-Flash-Next (mentioned by 2 sources)", "Inkling2 Mini", "GLM-5"}
	if !slices.Equal(got, want) {
		t.Fatalf("options = %q, want %q", got, want)
	}
}

type optionSearch struct {
	mu      sync.Mutex
	queries []string
}

func (s *optionSearch) Search(ctx context.Context, req search.Request) (search.Response, error) {
	s.mu.Lock()
	s.queries = append(s.queries, req.Query)
	s.mu.Unlock()
	return perQuerySearch{}.Search(ctx, req)
}

func TestResearchSearchesStrongestUninvestigatedOptions(t *testing.T) {
	searcher := &optionSearch{}
	engine := research.NewEngine(research.EngineConfig{
		Cfg:      &config.Root{WebSearchEngine: search.InternalEngineName, ResearchMaxRounds: 2, ResearchMaxURLsPerRound: 1},
		Question: "which option is best",
		Category: "general",
		Search:   searcher,
		LLM: limitsLLM(func(_ context.Context, prompt string) (string, error) {
			switch {
			case strings.Contains(prompt, "planning web searches") && strings.Contains(prompt, "**Round:** 1"):
				return `["option overview roundup"]`, nil
			case strings.Contains(prompt, "planning web searches"):
				return `["unrelated runtime guide"]`, nil
			case strings.Contains(prompt, "extracting research evidence"):
				return `{"relevant":true,"summary":"A roundup of options with scores.","evidence":"Strong Option 4 scores 84.5%.","claims":[{"subject":"Leaderboard","attribute":"Strong Option 4 score","value":"84.5%"}],"options":["Weak Option","Strong Option 4"]}`, nil
			}
			return "NO", nil
		}),
		Fetch: limitsFetch(func(context.Context, webfetch.Request) (webfetch.Result, error) {
			return webfetch.Result{Markdown: "Evidence"}, nil
		}),
	})
	if _, _, _, _, err := engine.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	strong, weak := slices.Index(searcher.queries, "Strong Option 4"), slices.Index(searcher.queries, "Weak Option")
	if strong < 0 || weak < 0 || strong > weak {
		t.Fatalf("queries = %q", searcher.queries)
	}
}
