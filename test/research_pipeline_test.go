package test

import (
	"context"
	"strings"
	"sync"
	"testing"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/research"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/search"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/webfetch"
)

func TestResearchURLIdentityMergesVariantsAndMirrors(t *testing.T) {
	t.Parallel()
	same := func(a, b string) {
		t.Helper()
		_, keyA, _ := research.DescribeURLForTest(a)
		_, keyB, _ := research.DescribeURLForTest(b)
		if keyA != keyB {
			t.Fatalf("%s and %s should share identity, got %q and %q", a, b, keyA, keyB)
		}
	}
	same("https://huggingface.co/Qwen/Qwen4-35B-A3B", "https://huggingface.co/Qwen/Qwen4-35B-A3B?local-app=sglang")
	same("https://huggingface.co/osunlp/QUEST-35B-RL", "https://huggingface.co/osunlp/QUEST-35B-RL/tree/main")
	same("https://huggingface.co/osunlp/QUEST-35B-RL", "https://modelscope.cn/models/osunlp/Quest-35B-RL")
	same("https://huggingface.co/blog/qwen4", "https://github.com/huggingface/blog/blob/main/qwen4.md")
	same("https://arxiv.org/html/2605.24218v1", "https://arxiv.org/abs/2605.24218")
	same("https://example.com/post?utm_source=x", "https://www.example.com/post")
	same("https://raw.githubusercontent.com/MoonshotAI/Kimi-K3/7c5be95/k3_tech_report.pdf", "https://raw.githubusercontent.com/MoonshotAI/Kimi-K3/main/k3_tech_report.pdf")
	same("https://github.com/MoonshotAI/Kimi-K3/blob/main/k3_tech_report.pdf", "https://raw.githubusercontent.com/MoonshotAI/Kimi-K3/0797dec/k3_tech_report.pdf")
	same("https://huggingface.co/XYZAILab/Aquila/blob/5dd6cb9/README.md", "https://huggingface.co/XYZAILab/Aquila")
	same("https://huggingface.co/papers/2609.04304", "https://arxiv.org/abs/2609.04304")

	fetch, _, _ := research.DescribeURLForTest("https://huggingface.co/osunlp/QUEST-35B-RL/commits/main")
	if fetch != "https://huggingface.co/osunlp/QUEST-35B-RL" {
		t.Fatalf("repository subpage should be fetched as the repository root, got %s", fetch)
	}
	_, keyConfig, _ := research.DescribeURLForTest("https://huggingface.co/osunlp/QUEST-35B-RL/blob/main/config.json")
	_, keyRoot, _ := research.DescribeURLForTest("https://huggingface.co/osunlp/QUEST-35B-RL")
	if keyConfig == keyRoot {
		t.Fatal("a repository file must stay distinct from the repository page")
	}
}

func TestResearchLedgerCrossChecksSources(t *testing.T) {
	t.Parallel()
	findings := []research.Finding{
		{URL: "https://vendor.example/model", Primary: true, Claims: []research.Claim{{Subject: "Model A", Attribute: "context", Value: "262,144 tokens"}}},
		{URL: "https://blog.one/review", Claims: []research.Claim{
			{Subject: "Model A", Attribute: "license", Value: "Apache 2.0"},
			{Subject: "model a", Attribute: "Context", Value: "262144 tokens"},
			{Subject: "Model B", Attribute: "size", Value: "40 GB"},
			{Subject: "Model C", Attribute: "speed", Value: "20 t/s"},
		}},
		{URL: "https://blog.two/post", Claims: []research.Claim{{Subject: "Model A", Attribute: "license", Value: "apache 2.0"}, {Subject: "Model B", Attribute: "size", Value: "48 GB"}}},
		{URL: "https://blog.one/other", Claims: []research.Claim{{Subject: "Model C", Attribute: "speed", Value: "20 t/s"}}},
		{URL: "https://vendor.example/card", Primary: true, Claims: []research.Claim{{Subject: "Model D", Attribute: "active parameters", Value: "104B"}}},
		{URL: "https://paper.example/report", Primary: true, Claims: []research.Claim{{Subject: "Model D", Attribute: "active parameters", Value: "104 billion (MoE)"}}},
	}
	status := map[string]string{}
	for _, entry := range research.BuildLedger(findings) {
		status[entry.Subject+"/"+entry.Attribute] = entry.Status
	}
	want := map[string]string{
		"Model A/context":           research.ClaimVerified,
		"Model A/license":           research.ClaimVerified,
		"Model B/size":              research.ClaimDisputed,
		"Model C/speed":             research.ClaimSingle,
		"Model D/active parameters": research.ClaimVerified,
	}
	for key, expected := range want {
		if status[key] != expected {
			t.Fatalf("%s = %q, want %q (all: %v)", key, status[key], expected, status)
		}
	}
	ledger := research.FormatLedger(research.BuildLedger(findings), 0)
	if !strings.Contains(ledger, "DISPUTED") || !strings.Contains(ledger, "[primary]") || !strings.Contains(ledger, "https://blog.two/post") {
		t.Fatalf("ledger missing status or sources:\n%s", ledger)
	}
}

type diverseSearch struct{}

func (diverseSearch) Search(context.Context, search.Request) (search.Response, error) {
	return search.Response{Hits: []search.Hit{
		{URL: "https://huggingface.co/osunlp/QUEST-35B-RL"},
		{URL: "https://huggingface.co/osunlp/QUEST-35B-RL?local-app=vllm"},
		{URL: "https://huggingface.co/osunlp/QUEST-4B"},
		{URL: "https://huggingface.co/osunlp/QUEST-35B-SFT"},
		{URL: "https://modelscope.cn/models/osunlp/Quest-35B-RL"},
		{URL: "https://news.example/one"},
		{URL: "https://docs.example/guide"},
	}}, nil
}

type pipelineLLM struct {
	mu      sync.Mutex
	prompts []string
}

func (l *pipelineLLM) complete(_ context.Context, prompt string) (string, error) {
	l.mu.Lock()
	l.prompts = append(l.prompts, prompt)
	l.mu.Unlock()
	switch {
	case strings.Contains(prompt, "research strategist"):
		return `{"sub_questions":["Which option is fastest?"],"perspectives":["quality","speed","hallucination rate"],"success_criteria":"Compare options from several perspectives."}`, nil
	case strings.Contains(prompt, "planning web searches"):
		return `["landscape overview"]`, nil
	case strings.Contains(prompt, "extracting research evidence"):
		return `{"relevant":true,"summary":"A source with measurable facts.","evidence":"Context is 262,144 tokens.","source_type":"primary","claims":[{"subject":"Option A","attribute":"context","value":"262,144 tokens"}]}`, nil
	case strings.HasPrefix(prompt, "Write a **long"):
		return "# Report\n\nOption A has a 262,144 token context.\n\n## TL;DR\n\nOption A.", nil
	default:
		return "NO", nil
	}
}

func (l *pipelineLLM) count(fragment string) int {
	l.mu.Lock()
	defer l.mu.Unlock()
	n := 0
	for _, p := range l.prompts {
		if strings.Contains(p, fragment) {
			n++
		}
	}
	return n
}

func (l *pipelineLLM) find(prefix string) string {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, p := range l.prompts {
		if strings.HasPrefix(p, prefix) {
			return p
		}
	}
	return ""
}

func TestResearchPipelineDiversifiesSourcesAndWritesFromLedger(t *testing.T) {
	model := &pipelineLLM{}
	var mu sync.Mutex
	var fetched []string
	engine := research.NewEngine(research.EngineConfig{
		Cfg:      &config.Root{WebSearchEngine: search.InternalEngineName, ResearchMaxRounds: 1, ResearchMaxURLsPerRound: 6},
		Question: "which option is best",
		Category: "general",
		Search:   diverseSearch{},
		LLM:      limitsLLM(model.complete),
		Fetch: limitsFetch(func(_ context.Context, req webfetch.Request) (webfetch.Result, error) {
			mu.Lock()
			fetched = append(fetched, req.URL)
			mu.Unlock()
			return webfetch.Result{Markdown: "Facts about " + req.URL}, nil
		}),
	})
	markdown, findings, _, _, err := engine.Run(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	hub := 0
	for _, u := range fetched {
		if strings.Contains(u, "osunlp") || strings.Contains(u, "Quest") {
			hub++
		}
		if strings.Contains(u, "?local-app") {
			t.Fatalf("query variant fetched: %s", u)
		}
	}
	if hub != 2 || len(fetched) != 4 || len(findings) != 4 {
		t.Fatalf("fetched %v (hub pages %d), findings %d", fetched, hub, len(findings))
	}
	final := model.find("Write a **long")
	if model.count("Write a **long") != 1 || model.count("evolving research report") != 0 {
		t.Fatal("report must be written once at the end, without per-round rewrites")
	}
	if !strings.Contains(final, "Option A") || !strings.Contains(final, "[primary]") || !strings.Contains(final, "Perspectives: quality; speed; hallucination rate") {
		t.Fatalf("final prompt missing ledger or perspectives:\n%s", final)
	}
	if !strings.Contains(markdown, "## TL;DR") || model.count("executive TL;DR") != 0 {
		t.Fatalf("final report should carry its own TL;DR: %q", markdown)
	}
}

type recordingSearch struct {
	mu      sync.Mutex
	queries []string
}

func (s *recordingSearch) Search(_ context.Context, req search.Request) (search.Response, error) {
	s.mu.Lock()
	s.queries = append(s.queries, req.Query)
	s.mu.Unlock()
	return search.Response{}, nil
}

func TestResearchSkipsRepeatedAndOverlongQueries(t *testing.T) {
	searcher := &recordingSearch{}
	engine := research.NewEngine(research.EngineConfig{
		Cfg:      &config.Root{WebSearchEngine: search.InternalEngineName, ResearchMaxRounds: 1, ResearchMaxURLsPerRound: 3},
		Question: "which option is best",
		Category: "general",
		Search:   searcher,
		LLM: limitsLLM(func(_ context.Context, prompt string) (string, error) {
			if strings.Contains(prompt, "planning web searches") {
				return `["Kimi K3 model card license", "license model card Kimi K3", "Kimi K3 official model card license", "local GPU offload guide one two three four five six seven eight nine ten eleven twelve"]`, nil
			}
			return "NO", nil
		}),
		Fetch: limitsFetch(func(context.Context, webfetch.Request) (webfetch.Result, error) { return webfetch.Result{}, nil }),
	})
	_, _, _, _, _ = engine.Run(context.Background())
	if len(searcher.queries) != 2 || len(strings.Fields(searcher.queries[1])) > 14 {
		t.Fatalf("queries = %q", searcher.queries)
	}
}

type perQuerySearch struct{}

func (perQuerySearch) Search(_ context.Context, req search.Request) (search.Response, error) {
	var hits []search.Hit
	for i := 1; i <= 3; i++ {
		hits = append(hits, search.Hit{URL: "https://" + strings.ReplaceAll(req.Query, " ", "-") + ".example/page" + string(rune('0'+i))})
	}
	return search.Response{Hits: hits}, nil
}

func TestResearchSharesRoundBudgetAcrossQueries(t *testing.T) {
	var mu sync.Mutex
	var fetched []string
	engine := research.NewEngine(research.EngineConfig{
		Cfg:      &config.Root{WebSearchEngine: search.InternalEngineName, ResearchMaxRounds: 1, ResearchMaxURLsPerRound: 2},
		Question: "which option is best",
		Category: "general",
		Search:   perQuerySearch{},
		LLM: limitsLLM(func(ctx context.Context, prompt string) (string, error) {
			if strings.Contains(prompt, "planning web searches") {
				return `["first subject", "second subject"]`, nil
			}
			return limitsCompletion(ctx, prompt)
		}),
		Fetch: limitsFetch(func(_ context.Context, req webfetch.Request) (webfetch.Result, error) {
			mu.Lock()
			fetched = append(fetched, req.URL)
			mu.Unlock()
			return webfetch.Result{Markdown: "Evidence"}, nil
		}),
	})
	if _, _, _, _, err := engine.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	first := 0
	for _, u := range fetched {
		if strings.Contains(u, "first-subject") {
			first++
		}
	}
	if len(fetched) != 4 || first != 2 {
		t.Fatalf("fetched = %v", fetched)
	}
}
