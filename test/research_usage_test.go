package test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/llm"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/llm/apitype"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/research"
	"github.com/openai/openai-go/v2"
	"github.com/openai/openai-go/v2/option"
)

func TestResearchUsesReportedCompletionUsage(t *testing.T) {
	const usageJSON = `{"prompt_tokens":42,"completion_tokens":8,"total_tokens":50,"prompt_tokens_details":{"cached_tokens":30,"cache_write_tokens":4},"reference_cost_usd":0.0125}`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			MaxOutput int  `json:"max_completion_tokens"`
			Stream    bool `json:"stream"`
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Error(err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if request.MaxOutput != 128 {
			t.Errorf("output token limit = %d, want 128", request.MaxOutput)
		}
		if request.Stream {
			w.Header().Set("Content-Type", "text/event-stream")
			fmt.Fprintf(w, "data: {\"id\":\"id\",\"choices\":[{\"index\":0,\"delta\":{\"content\":\"answer\"}}]}\n\ndata: {\"id\":\"id\",\"choices\":[],\"usage\":%s}\n\ndata: [DONE]\n\n", usageJSON)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"choices":[{"message":{"content":"answer"}}],"usage":%s}`, usageJSON)
	}))
	defer server.Close()

	backend := &llm.OpenAIBackend{Client: openai.NewClient(option.WithBaseURL(server.URL+"/"), option.WithAPIKey("test"))}
	var recorded apitype.UsageStats
	model := research.NewBackendLLM(backend, nil, "model", func(usage apitype.UsageStats) { recorded = usage })
	answer, usage, err := model.Complete(context.Background(), "question", 128)
	if err != nil || answer != "answer" || !recorded.Reported || recorded.TotalTokens != usage.TotalTokens {
		t.Fatalf("completion = %q, usage %+v, recorded %+v, error %v", answer, usage, recorded, err)
	}

	_, streamed, err := backend.StreamText(context.Background(), llm.SimpleCompletionRequest{Model: "model", User: "question", MaxOutputTokens: 128}, io.Discard, llm.StreamOpts{})
	if err != nil {
		t.Fatal(err)
	}
	for name, stats := range map[string]apitype.UsageStats{"nonstreaming": usage, "streaming": streamed} {
		if !stats.Reported || stats.TotalTokens != 50 || stats.PromptTokens != 42 || stats.ResponseTokens != 8 || stats.CachedPromptTokens != 30 || stats.CacheCreationPromptTokens != 4 || stats.ReferenceCostUSD == nil || *stats.ReferenceCostUSD != 0.0125 {
			t.Errorf("%s usage: %+v", name, stats)
		}
	}
}
