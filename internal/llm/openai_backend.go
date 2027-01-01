package llm

import (
	"context"
	"io"
	"strings"

	"github.com/openai/openai-go/v3"
	"github.com/openai/openai-go/v3/packages/param"
	"github.com/openai/openai-go/v3/shared"
	"solomon/internal/llm/stream"
	"solomon/internal/llm/transport"
	"solomon/internal/tooling"
)

type OpenAIBackend struct {
	Client                   openai.Client
	ReplayEncryptedReasoning bool
	VideoInput               func(ctx context.Context, model string) (VideoInput, bool)
	VideoKey                 string
	Sessions                 SessionStore
	EndTurn                  func(conversation, reason string)
	Suggestion               func(ctx context.Context, conversation string) (string, error)
	temporary                temporarySessions
}

func (b *OpenAIBackend) Protocol() Protocol { return ProtocolOpenAI }

func (b *OpenAIBackend) buildParams(req TurnRequest, videos *VideoInput) openai.ChatCompletionNewParams {
	tools := openaiToolsFromDefs(req.Tools)
	p := openai.ChatCompletionNewParams{
		Model:             shared.ChatModel(req.Model),
		Messages:          messageParams(req.System, req.Messages, req.ImageFiles, b.ReplayEncryptedReasoning, videos),
		Tools:             tools,
		ParallelToolCalls: param.NewOpt(req.ParallelToolCalls),
	}
	ApplyProviderTurnParamsWithEffort(ProtocolOpenAI, req.Cfg, &p, req.ForceDisableReasoning, req.ReasoningEffort)
	ApplyPromptCache(&p, req.CacheKey)
	return p
}

func (b *OpenAIBackend) StreamTurn(ctx context.Context, req TurnRequest, contentOut io.Writer, opts StreamOpts) (AssistantTurnResult, error) {
	if b.Sessions != nil && strings.TrimSpace(req.CacheKey) != "" {
		return b.streamWithSession(ctx, req, contentOut, opts)
	}
	videos := b.videoInput(ctx, req)
	result, err := StreamAssistantTurn(ctx, b.Client, b.buildParams(req, videos), contentOut, opts)
	if videos == nil || !videos.sent || !videoRefused(err) {
		return result, err
	}
	retried, retryErr := StreamAssistantTurn(ctx, b.Client, b.buildParams(req, nil), contentOut, opts)
	if retryErr != nil {
		return result, err
	}
	b.rejectVideo(req.Model)
	return retried, nil
}

func (b *OpenAIBackend) StreamText(ctx context.Context, req SimpleCompletionRequest, contentOut io.Writer, opts StreamOpts) (string, UsageStats, error) {
	p := openai.ChatCompletionNewParams{
		Model: shared.ChatModel(req.Model),
		Messages: []openai.ChatCompletionMessageParamUnion{
			openai.SystemMessage(req.System),
			openai.UserMessage(req.User),
		},
	}
	ApplyProviderSimpleParams(ProtocolOpenAI, req.Cfg, &p, req.ForceDisableReasoning)
	if req.MaxOutputTokens > 0 {
		p.MaxCompletionTokens = param.NewOpt(int64(req.MaxOutputTokens))
	}
	ApplyPromptCache(&p, req.CacheKey)
	return StreamText(ctx, b.Client, p, contentOut, opts)
}

func (b *OpenAIBackend) CompleteText(ctx context.Context, req SimpleCompletionRequest) (string, error) {
	p := openai.ChatCompletionNewParams{
		Model: shared.ChatModel(req.Model),
		Messages: []openai.ChatCompletionMessageParamUnion{
			openai.SystemMessage(req.System),
			openai.UserMessage(req.User),
		},
	}
	ApplyProviderSimpleParams(ProtocolOpenAI, req.Cfg, &p, req.ForceDisableReasoning)
	if req.MaxOutputTokens > 0 {
		p.MaxCompletionTokens = param.NewOpt(int64(req.MaxOutputTokens))
	}
	ApplyPromptCache(&p, req.CacheKey)
	resp, err := b.Client.Chat.Completions.New(ctx, p)
	if err != nil {
		return "", transport.DescribeOpenAIError(err)
	}
	if req.OnUsage != nil && resp.JSON.Usage.Valid() {
		req.OnUsage(stream.OpenAIUsage(resp.Usage))
	}
	if len(resp.Choices) == 0 {
		return "", nil
	}
	return resp.Choices[0].Message.Content, nil
}

func (b *OpenAIBackend) ListModels(ctx context.Context) ([]string, error) {
	return nil, nil
}

func openaiToolsFromDefs(defs []ToolDef) []openai.ChatCompletionToolUnionParam {
	var out []openai.ChatCompletionToolUnionParam
	for _, d := range defs {
		props := tooling.SchemaWithRequiredToolIntent(d.Parameters)
		out = append(out, openai.ChatCompletionToolUnionParam{
			OfFunction: &openai.ChatCompletionFunctionToolParam{
				Function: shared.FunctionDefinitionParam{
					Name:        d.Name,
					Description: openai.String(d.Description),
					Parameters:  openai.FunctionParameters(props),
				},
			},
		})
	}
	return out
}
