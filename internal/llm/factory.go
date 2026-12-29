package llm

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	cursorauth "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/auth/cursor"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/auth/openai/codex"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/chatstore"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/imagegen"
	claudeint "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/integrations/claude"
	cursorint "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/integrations/cursor"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/llm/anthropic"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/logging"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/networkhealth"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/networkhttp"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/videogen"
	"github.com/openai/openai-go/v2"
	"github.com/openai/openai-go/v2/option"
)

const imageRequestTimeout = 10 * time.Minute

// localModelSilence is long because a local model reads a prompt in silence.
const localModelSilence = 30 * time.Minute

func NewCompletionBackend(ctx context.Context, cfg *config.Root, p *config.Provider) (CompletionBackend, error) {
	if p == nil {
		logging.Log(logging.ERROR_LOG_LEVEL, "completion backend nil provider", logging.LogOptions{Params: nil})
		return nil, fmt.Errorf("nil provider")
	}
	config.EnsureClaudeSubBaseURL(p)
	config.EnsureCursorSubBaseURL(p)
	policy := config.EffectiveAPIResilience(cfg)
	if p.IsCursorSub() {
		policy.ReadTimeout = 0
	}
	hostKey := HostKeyFromBaseURL(p.BaseURL)
	if localHost(hostKey) && !p.IsClaudeSub() && (cfg == nil || cfg.APIResilience.StreamIdleSec == 0) {
		policy.StreamIdleTimeout = localModelSilence
	}
	httpClient := NewResilientHTTPClient(policy)
	var inner CompletionBackend
	switch {
	case p.IsCursorSub():
		inner = &cursorSubBackend{cfg: cfg, provider: p, httpClient: httpClient, idle: policy.StreamIdleTimeout}
	case p.IsClaudeSub():
		cwd, _ := os.Getwd()
		base, token, err := claudeint.Ensure(ctx, cwd)
		if err != nil {
			logging.Log(logging.ERROR_LOG_LEVEL, "claude sidecar ensure failed", logging.LogOptions{Params: map[string]any{"err": err.Error()}})
			return nil, err
		}
		client := openai.NewClient(option.WithAPIKey(token), option.WithBaseURL(base), option.WithHTTPClient(httpClient), option.WithMaxRetries(0), option.WithMiddleware(claudeint.Reach(cwd)))
		inner = &OpenAIBackend{Client: client, Sessions: claudeint.SessionStore{}, EndTurn: claudeint.EndTurn, Suggestion: claudeint.Suggestion}
	case p.EffectiveAPIProtocol() == config.APIProtocolAnthropic:
		bearer, err := config.ResolveProviderBearer(ctx, cfg, p)
		if err != nil {
			logging.Log(logging.ERROR_LOG_LEVEL, "provider cannot be used", logging.LogOptions{Params: map[string]any{"provider": p.Name, "err": err.Error()}})
			return nil, err
		}
		inner = anthropic.NewBackendWithClient(p.BaseURL, anthropic.AuthFromAPIKey(bearer), httpClient)
	default:
		client, err := newOpenAIClient(ctx, cfg, p, httpClient)
		if err != nil {
			logging.Log(logging.ERROR_LOG_LEVEL, "provider cannot be used", logging.LogOptions{Params: map[string]any{"provider": p.Name, "err": err.Error()}})
			return nil, err
		}
		inner = &OpenAIBackend{Client: client, ReplayEncryptedReasoning: p.IsChatGPTSub(), VideoInput: CatalogVideoInput(p.Name, p.BaseURL), VideoKey: p.BaseURL}
	}
	rb := NewResilientBackend(inner, hostKey, policy, defaultCircuits)
	if transport, ok := httpClient.Transport.(interface{ PrepareRetry() }); ok {
		rb.BeforeRetry = transport.PrepareRetry
	}
	rb.Recover = networkhealth.Default.Recover
	rb.WaitOnline = networkhealth.Default.WaitOnline
	// A streamed Cursor run can have side effects; replay only silent failures.
	rb.KeepOutput = p.IsCursorSub()
	if p.IsCursorAPI() && !p.IsCursorSub() {
		cfgCopy := cfg
		rb.SidecarRevive = func(ctx context.Context, err error) {
			cwd, _ := os.Getwd()
			cursorint.ReviveSidecarIfConfigured(ctx, cfgCopy, cwd, err)
		}
	}
	return rb, nil
}

// NewImageGenerator builds an image generator for p with a client sized for slow image requests.
func NewImageGenerator(ctx context.Context, cfg *config.Root, p *config.Provider) (imagegen.Generator, error) {
	if p == nil {
		return nil, fmt.Errorf("provider is required")
	}
	if p.IsCursorSub() {
		config.EnsureCursorSubBaseURL(p)
		return cursorImageGenerator{backend: &cursorSubBackend{cfg: cfg, provider: p}}, nil
	}
	if p.IsClaudeSub() || p.EffectiveAPIProtocol() == config.APIProtocolAnthropic {
		return nil, fmt.Errorf("provider %q does not support image generation", p.Name)
	}
	imageHTTPClient := &http.Client{Transport: networkhttp.NewDefaultTransport(), Timeout: imageRequestTimeout}
	client, err := newOpenAIClient(ctx, cfg, p, imageHTTPClient)
	if err != nil {
		return nil, err
	}
	return imagegen.NewGenerator(p, client, imageHTTPClient)
}

// NewVideoGenerator builds a video generator for p.
func NewVideoGenerator(ctx context.Context, cfg *config.Root, p *config.Provider) (*videogen.Generator, error) {
	if p == nil {
		return nil, fmt.Errorf("provider is required")
	}
	if p.IsChatGPTSub() || p.IsCursorSub() || p.IsClaudeSub() || p.EffectiveAPIProtocol() == config.APIProtocolAnthropic {
		return nil, fmt.Errorf("provider %q does not support video generation", p.Name)
	}
	client, err := newOpenAIClient(ctx, cfg, p, &http.Client{Transport: networkhttp.NewDefaultTransport(), Timeout: imageRequestTimeout})
	if err != nil {
		return nil, err
	}
	return videogen.NewGenerator(p, client)
}

func newOpenAIClient(ctx context.Context, cfg *config.Root, p *config.Provider, httpClient *http.Client) (openai.Client, error) {
	config.EnsureChatGPTSubBaseURL(p)
	if p.IsChatGPTSub() && cfg != nil {
		if ep := config.ProviderByName(cfg, p.Name); ep != nil && ep.BaseURL != p.BaseURL {
			ep.BaseURL = p.BaseURL
		}
	}
	bearer, err := config.ResolveProviderBearer(ctx, cfg, p)
	if err != nil {
		return openai.Client{}, err
	}
	opts := []option.RequestOption{
		option.WithAPIKey(bearer),
		option.WithBaseURL(p.BaseURL),
		option.WithHTTPClient(httpClient),
		option.WithMaxRetries(0),
	}
	if p.IsChatGPTSub() {
		opts = append(opts, codex.WithChatGPTSubMiddleware(p.OAuthAccountID))
	}
	return openai.NewClient(opts...), nil
}

func OpenAIClientFromBackend(b CompletionBackend) (openai.Client, bool) {
	if rb, ok := b.(*ResilientBackend); ok && rb != nil {
		return OpenAIClientFromBackend(rb.Inner)
	}
	ob, ok := b.(*OpenAIBackend)
	if !ok || ob == nil {
		return openai.Client{}, false
	}
	return ob.Client, true
}

type cursorSubBackend struct {
	cfg        *config.Root
	provider   *config.Provider
	httpClient *http.Client
	idle       time.Duration
	mu         sync.Mutex
	pending    *cursorPendingTool
	live       *cursorLive
}

func (b *cursorSubBackend) Protocol() Protocol { return ProtocolOpenAI }

func (b *cursorSubBackend) StreamTurn(ctx context.Context, req TurnRequest, contentOut io.Writer, opts StreamOpts) (AssistantTurnResult, error) {
	effort := req.ReasoningEffort
	if req.ForceDisableReasoning {
		effort = "none"
	}
	if b.cfg != nil && strings.TrimSpace(effort) == "" {
		effort = b.cfg.ReasoningEffortLabel()
	}
	result, err := b.streamAgent(ctx, req.Model, req.System, req.Messages, req.ImageFiles, req.Tools, contentOut, effort, opts, req.CacheKey)
	if err != nil {
		return AssistantTurnResult{}, err
	}
	out := AssistantTurnResult{Content: result.Content, FinishReason: result.FinishReason}
	if out.FinishReason == "" {
		out.FinishReason = FinishReasonStop
	}
	for _, call := range result.ToolCalls {
		out.ToolCalls = append(out.ToolCalls, AssistantToolCall{ID: call.ID, Name: call.Name, Arguments: call.Arguments})
	}
	out.Usage = UsageStats{
		PromptTokens:              result.Usage.PromptTokens,
		CachedPromptTokens:        result.Usage.CachedPromptTokens,
		CacheCreationPromptTokens: result.Usage.CacheWriteTokens,
		ReasoningTokens:           result.Usage.ReasoningTokens,
		ResponseTokens:            result.Usage.CompletionTokens,
		TotalTokens:               result.Usage.TotalTokens,
	}
	return out, nil
}

func (b *cursorSubBackend) StreamText(ctx context.Context, req SimpleCompletionRequest, contentOut io.Writer, opts StreamOpts) (string, UsageStats, error) {
	result, err := b.detached().streamAgent(ctx, req.Model, req.System, []chatstore.Message{{Role: "user", Content: req.User}}, nil, nil, contentOut, cursorSimpleEffort(req), opts, "")
	return result.Content, UsageStats{PromptTokens: result.Usage.PromptTokens, CachedPromptTokens: result.Usage.CachedPromptTokens, CacheCreationPromptTokens: result.Usage.CacheWriteTokens, ReasoningTokens: result.Usage.ReasoningTokens, ResponseTokens: result.Usage.CompletionTokens, TotalTokens: result.Usage.TotalTokens}, err
}

func (b *cursorSubBackend) CompleteText(ctx context.Context, req SimpleCompletionRequest) (string, error) {
	text, usage, err := b.StreamText(ctx, req, io.Discard, StreamOpts{})
	if req.OnUsage != nil && err == nil {
		usage.Reported = usage.TotalTokens > 0
		req.OnUsage(usage)
	}
	return text, err
}

func (b *cursorSubBackend) detached() *cursorSubBackend {
	if b == nil {
		return nil
	}
	return &cursorSubBackend{cfg: b.cfg, provider: b.provider, httpClient: b.httpClient, idle: b.idle}
}

func cursorSimpleEffort(req SimpleCompletionRequest) string {
	if req.ForceDisableReasoning {
		return "off"
	}
	return ""
}

func (b *cursorSubBackend) ListModels(ctx context.Context) ([]string, error) {
	if b == nil || b.provider == nil {
		return nil, fmt.Errorf("Cursor Sub backend missing provider")
	}
	session, err := config.ResolveCursorSessionBearer(ctx, b.cfg, b.provider)
	if err != nil {
		return nil, err
	}
	return cursorauth.ListAvailableModels(ctx, session)
}
