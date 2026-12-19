package research

import (
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/llm"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/llm/apitype"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/logging"
)

type backendLLM struct {
	backend llm.CompletionBackend
	cfg     *config.Root
	model   string
	record  func(apitype.UsageStats)
}

func NewBackendLLM(backend llm.CompletionBackend, cfg *config.Root, model string, record func(apitype.UsageStats)) LLMCaller {
	return &backendLLM{backend: backend, cfg: cfg, model: model, record: record}
}

func (b *backendLLM) Complete(ctx context.Context, userPrompt string, maxTokens int) (string, apitype.UsageStats, error) {
	if err := ctx.Err(); err != nil {
		return "", apitype.UsageStats{}, err
	}
	if b.backend == nil {
		return "", apitype.UsageStats{}, fmt.Errorf("llm backend unavailable")
	}
	if b.cfg != nil && b.cfg.MaxResponseTokens > 0 {
		maxTokens = min(maxTokens, b.cfg.MaxResponseTokens)
	}
	// Streaming keeps response headers flowing during long generations; non-streaming requests
	// hit the transport's response-header timeout on slow models and long reports.
	text, usage, err := b.backend.StreamText(ctx, llm.SimpleCompletionRequest{
		Cfg:                   b.cfg,
		Model:                 b.model,
		System:                "You are a research assistant. Follow instructions precisely.",
		User:                  userPrompt,
		ForceDisableReasoning: true,
		MaxOutputTokens:       maxTokens,
	}, io.Discard, llm.StreamOpts{})
	if b.record != nil {
		b.record(usage)
	}
	if err != nil {
		logging.Log(logging.WARNING_LOG_LEVEL, "research LLM completion failed", logging.LogOptions{Params: map[string]any{"err": err.Error()}})
		return "", apitype.UsageStats{}, err
	}
	text = strings.TrimSpace(text)
	return text, usage, nil
}
