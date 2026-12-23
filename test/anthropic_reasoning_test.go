package test

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/llm"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/modelreasoning"
)

func anthropicReasoningServer(t *testing.T) (*httptest.Server, func() (thinking, effort string, limit float64)) {
	t.Helper()
	var body map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body = nil
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, anthropicSSEBody(
			map[string]any{"type": "content_block_delta", "index": 0, "delta": map[string]any{"type": "text_delta", "text": "ok"}},
			map[string]any{"type": "message_delta", "usage": map[string]any{"output_tokens": 1}, "delta": map[string]any{"stop_reason": "end_turn"}},
		))
	}))
	t.Cleanup(server.Close)
	return server, func() (string, string, float64) {
		thinking, _ := body["thinking"].(map[string]any)
		output, _ := body["output_config"].(map[string]any)
		kind, _ := thinking["type"].(string)
		if display, _ := thinking["display"].(string); display != "" {
			kind += "/" + display
		}
		effort, _ := output["effort"].(string)
		limit, _ := body["max_tokens"].(float64)
		return kind, effort, limit
	}
}

func TestAnthropicAPIKeySendsReasoningLevel(t *testing.T) {
	server, sent := anthropicReasoningServer(t)
	backend := llm.NewAnthropicBackend(server.URL, llm.AnthropicAuthFromAPIKey("key"))
	const on = "adaptive/summarized"
	for _, tc := range []struct {
		model, level, override string
		force                  bool
		thinking, effort       string
		limit                  float64
	}{
		{model: "claude-opus-5-6", level: "high", thinking: on, effort: "high", limit: 64000},
		{model: "claude-opus-5-6", level: "high", override: "max", thinking: on, effort: "max", limit: 64000},
		{model: "claude-opus-5-6", level: "none", effort: "low", limit: 8192},
		{model: "claude-opus-5-6", limit: 8192},
		{model: "claude-fable-5-2", level: "minimal", thinking: on, effort: "low", limit: 64000},
		{model: "claude-sonnet-5-5", level: "high", force: true, effort: "low", limit: 8192},
		{model: "claude-opus-5", level: "xhigh", force: true, thinking: "disabled", limit: 8192},
		{model: "claude-haiku-5-5", level: "none", thinking: "disabled", limit: 8192},
		{model: "claude-opus-4-8", level: "xhigh", thinking: on, effort: "xhigh", limit: 64000},
		{model: "anthropic/claude-sonnet-4.6", level: "xhigh", thinking: on, effort: "max", limit: 64000},
		{model: "claude-opus-4-5-20251101", level: "max", effort: "high", limit: 8192},
		{model: "claude-haiku-4-5-20251001", level: "high", limit: 8192},
		{model: "claude-sonnet-4-20250514", level: "high", limit: 8192},
		{model: "other-model", level: "high", limit: 8192},
	} {
		t.Run(fmt.Sprintf("%s/%s%s/%t", tc.model, tc.level, tc.override, tc.force), func(t *testing.T) {
			cfg := config.EmptyRoot()
			cfg.ReasoningEffort = tc.level
			req := llm.TurnRequest{Cfg: cfg, Model: tc.model, ReasoningEffort: tc.override, ForceDisableReasoning: tc.force}
			if _, err := backend.StreamTurn(t.Context(), req, io.Discard, llm.StreamOpts{}); err != nil {
				t.Fatal(err)
			}
			if thinking, effort, limit := sent(); thinking != tc.thinking || effort != tc.effort || limit != tc.limit {
				t.Fatalf("thinking=%q effort=%q limit=%v, want %q %q %v", thinking, effort, limit, tc.thinking, tc.effort, tc.limit)
			}
		})
	}
}

func TestAnthropicReasoningUsesReportedLevelsAndKeepsUserLimit(t *testing.T) {
	server, sent := anthropicReasoningServer(t)
	backend := llm.NewAnthropicBackend(server.URL, llm.AnthropicAuthFromAPIKey("key"))
	modelreasoning.Store(server.URL, "claude-opus-5-6", modelreasoning.Capability{Known: true, Levels: []string{"low", "medium", "high"}})
	cfg := config.EmptyRoot()
	cfg.ReasoningEffort = "max"
	cfg.MaxResponseTokens = 2000
	if _, _, err := backend.StreamText(t.Context(), llm.SimpleCompletionRequest{Cfg: cfg, Model: "claude-opus-5-6", User: "hi"}, io.Discard, llm.StreamOpts{}); err != nil {
		t.Fatal(err)
	}
	if thinking, effort, limit := sent(); thinking != "adaptive/summarized" || effort != "medium" || limit != 2000 {
		t.Fatalf("thinking=%q effort=%q limit=%v", thinking, effort, limit)
	}
}
