package test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/cloak"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/llm"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/research"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/search"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/webfetch"
	"github.com/openai/openai-go/v2"
	"github.com/openai/openai-go/v2/option"
)

const researchPage = `<!doctype html><html><head><title>Results</title></head><body>
<header>Site header</header><nav>Navigation-only text</nav><div id="cookie_banner">Cookie-only text</div>
<main><article><header><h1>Research record %s</h1></header>
<p>The study describes privacy settings and measured changes. Its full dataset is publicly available.</p>
<p>Read <a href="/dataset">the dataset</a>.</p>
<table><thead><tr><th>Metric</th><th>Value</th></tr></thead><tbody><tr><td>Coverage</td><td>42%%</td></tr></tbody></table>
<pre><code>result = 42</code></pre><div hidden>Hidden text</div></article></main>
<aside>Sidebar-only text</aside><footer>Footer-only text</footer></body></html>`

func TestResearchHTMLExtractionPreservesContentAndStructure(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/markdown":
			w.Header().Set("Content-Type", "text/markdown")
			fmt.Fprint(w, "# Markdown source\n\nExample: `<body>`")
		case "/index":
			w.Header().Set("Content-Type", "text/html")
			fmt.Fprint(w, "<html><body><nav>Menu</nav><article><h2>First article</h2><p>First entry.</p></article><article><h2>Second article</h2><p>Second entry.</p></article></body></html>")
		default:
			w.Header().Set("Content-Type", "text/html")
			fmt.Fprintf(w, researchPage, "one")
		}
	}))
	defer server.Close()

	for _, tc := range []struct {
		path string
		want []string
		omit []string
	}{
		{"/", []string{"# Research record one", server.URL + "/dataset", "| Coverage | 42% |", "result = 42"}, []string{"Navigation-only", "Cookie-only", "Sidebar-only", "Footer-only", "Hidden text"}},
		{"/index", []string{"First entry.", "Second entry."}, []string{"Menu"}},
		{"/markdown", []string{"# Markdown source", "`<body>`"}, nil},
	} {
		result, err := webfetch.FetchMainContentOnce(context.Background(), server.URL+tc.path, 5, nil)
		if err != nil {
			t.Fatal(err)
		}
		text := strings.Join(strings.Fields(result.Markdown), " ")
		for _, want := range tc.want {
			if !strings.Contains(text, want) {
				t.Errorf("%s missing %q in %q", tc.path, want, result.Markdown)
			}
		}
		for _, unwanted := range tc.omit {
			if strings.Contains(result.Markdown, unwanted) {
				t.Errorf("%s retained %q", tc.path, unwanted)
			}
		}
	}
}

func TestResearchCloakExtractsMainContent(t *testing.T) {
	const pageURL = "https://example.test/article"
	browser := &cloakBrowserTestDouble{
		navigation: cloak.Navigation{URL: pageURL, Status: http.StatusOK, ContentType: "text/html"},
		snapshot:   cloak.Snapshot{URL: pageURL, Status: http.StatusOK, ContentType: "text/html", HTML: fmt.Sprintf(researchPage, "cloak")},
	}
	fetcher, err := webfetch.NewNativeCloakFetcher(browser)
	if err != nil {
		t.Fatal(err)
	}
	result, err := fetcher.Fetch(context.Background(), webfetch.Request{URL: pageURL, MainContent: true})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(result.Markdown, "Research record cloak") || strings.Contains(result.Markdown, "Cookie-only") {
		t.Fatalf("unexpected research content: %q", result.Markdown)
	}
}

type extractionSearch struct{ baseURL string }

func (s extractionSearch) Search(_ context.Context, req search.Request) (search.Response, error) {
	return search.Response{Hits: []search.Hit{{URL: s.baseURL + "/article/" + req.Query}}}, nil
}

func TestResearchExtractsEvidenceAcrossFourRounds(t *testing.T) {
	setSolomonHome(t, t.TempDir())
	var rounds, repairs atomic.Int32
	var evidenceReachesSynthesis atomic.Bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if page, ok := strings.CutPrefix(r.URL.Path, "/article/"); ok {
			w.Header().Set("Content-Type", "text/html")
			fmt.Fprintf(w, researchPage, page)
			return
		}
		var payload struct {
			Messages []struct {
				Content string `json:"content"`
			} `json:"messages"`
		}
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil || len(payload.Messages) == 0 {
			t.Errorf("invalid model request: %v", err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		prompt := payload.Messages[len(payload.Messages)-1].Content
		var text string
		switch {
		case strings.Contains(prompt, "research strategist"):
			text = `{"success_criteria":"Check coverage and privacy settings."}`
		case strings.Contains(prompt, "planning web searches"):
			text = fmt.Sprintf(`["%d"]`, rounds.Add(1))
		case strings.Contains(prompt, "extracting research evidence"):
			if strings.Contains(prompt, "Cookie-only") || !strings.Contains(prompt, "42%") {
				t.Errorf("model did not receive cleaned page content")
			}
			switch {
			case strings.Contains(prompt, "Research record 1"):
				text = `{"summary":"The documentation does not contain a cookie banner in the default deployment.","evidence":"Coverage was 42%."}`
			case strings.Contains(prompt, "Research record 2"):
				text = "Measured evidence two: the dataset is public."
			case strings.Contains(prompt, "Research record 3"):
				text = `{"relevant":false,"summary":"","evidence":""}`
			case strings.Contains(prompt, "Research record 4"):
				text = "<think>{\"summary\":\"Discarded private draft\"}</think>\n```json\n{\"relevant\":true,\"evidence\":[\"Privacy settings are documented.\",\"Coverage was 42%.\"]}\n```"
			default:
				t.Error("unexpected extraction source")
			}
		case strings.HasPrefix(prompt, "Reformat this research extraction response"):
			repairs.Add(1)
			text = `{"relevant":true,"summary":"The dataset is public.","evidence":"Measured evidence two: the dataset is public."}`
		case strings.Contains(prompt, "comprehensive enough"):
			text = "NO"
		case strings.HasPrefix(prompt, "Write a **long"):
			if strings.Contains(prompt, "Measured evidence two") && strings.Contains(prompt, "Privacy settings are documented.") {
				evidenceReachesSynthesis.Store(true)
			}
			text = "# Findings\n\nThe dataset is public and the measured coverage was 42%."
		case strings.Contains(prompt, "executive TL;DR"):
			text = "Coverage was 42%."
		default:
			t.Error("unexpected model prompt")
		}
		chunk, _ := json.Marshal(map[string]any{"id": "id", "choices": []any{map[string]any{"index": 0, "delta": map[string]string{"content": text}}}})
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprintf(w, "data: %s\n\ndata: [DONE]\n\n", chunk)
	}))
	defer server.Close()
	manager := research.GlobalManager()
	completed := make(chan research.JobRecord, 1)
	cfg := &config.Root{WebSearchEngine: search.InternalEngineName, ResearchMaxRounds: 4, ResearchMaxURLsPerRound: 2}
	job, err := manager.Start(context.Background(), research.StartRequest{
		ProjectHex: testProjectHex,
		Question:   "Review the privacy settings and coverage results",
		Category:   "general",
		Model:      "local-fixture",
		Cfg:        cfg,
		Backend:    &llm.OpenAIBackend{Client: openai.NewClient(option.WithBaseURL(server.URL+"/v1/"), option.WithAPIKey("test"))},
		Search:     extractionSearch{baseURL: server.URL},
		Fetch: limitsFetch(func(ctx context.Context, req webfetch.Request) (webfetch.Result, error) {
			if !req.MainContent {
				t.Error("research did not request main content")
			}
			return webfetch.FetchMainContentOnce(ctx, req.URL, req.TimeoutSeconds, cfg)
		}),
		OnDone: func(rec research.JobRecord) { completed <- rec },
	})
	if err != nil {
		t.Fatal(err)
	}
	defer manager.Delete(testProjectHex, job.ID)

	done := waitResearchResult(t, completed)
	if done.Status != research.StatusDone || len(done.Findings) != 3 || done.Stats.URLLowQuality != 1 || done.Stats.Rounds != 4 || repairs.Load() != 1 || !evidenceReachesSynthesis.Load() {
		t.Fatalf("status=%s stats=%+v repairs=%d evidence in synthesis=%t error=%s", done.Status, done.Stats, repairs.Load(), evidenceReachesSynthesis.Load(), done.Error)
	}
	html, err := os.ReadFile(done.HTMLPath)
	if err != nil {
		t.Fatal(err)
	}
	body := string(html)
	if !strings.Contains(body, "Sources (3)") || !strings.Contains(body, "42%") || strings.Contains(body, server.URL+"/article/3") {
		t.Fatal("report missing relevant evidence or includes the irrelevant source")
	}
}
