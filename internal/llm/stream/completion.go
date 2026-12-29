package stream

import (
	"context"
	"encoding/json"
	"io"
	"strings"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/chatstore"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/llm/apitype"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/llm/promptparts"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/llm/streamio"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/tooling"
	"github.com/openai/openai-go/v2"
)

func StreamText(ctx context.Context, client openai.Client, params openai.ChatCompletionNewParams, contentOut io.Writer, opts apitype.StreamOpts) (string, apitype.UsageStats, error) {
	params.StreamOptions = openai.ChatCompletionStreamOptionsParam{IncludeUsage: openai.Bool(true)}
	reasonSink := opts.ReasoningSink
	if reasonSink == nil {
		reasonSink = io.Discard
	}
	tStart := time.Now()
	var observer responseObserver
	stream := client.Chat.Completions.NewStreaming(ctx, params, observer.option())
	var acc openai.ChatCompletionAccumulator
	var chunks int
	var full string
	skipLeadingNL := true
	var leadBuf string
	var reasoningFromUsage int64
	var usageRaw string
	var tTTFT time.Time
	var tFirstVisible time.Time
	var sawReasoning bool
	var printedThought bool
	var legacyStopped bool
	for stream.Next() {
		if legacyStopped {
			break
		}
		ch := stream.Current()
		chunks++
		if ch.JSON.Usage.Valid() {
			usageRaw = ch.Usage.RawJSON()
			rt := ch.Usage.CompletionTokensDetails.ReasoningTokens
			if rt == 0 {
				rt = parseLooseReasoningTokensFromUsageRawJSON(ch.Usage.RawJSON())
			}
			reasoningFromUsage = rt
		}
		if !acc.AddChunk(ch) {
			flushStreamOut(contentOut)
			return "", apitype.UsageStats{}, streamAccumulatorRejectErr(stream)
		}
		if len(ch.Choices) == 0 {
			continue
		}
		delta := ch.Choices[0].Delta
		rs := deltaReasoningText(delta.RawJSON())
		if rs != "" {
			sawReasoning = true
			if opts.ShowThinking {
				writeReasoningDelta(reasonSink, rs)
			}
		}
		if tTTFT.IsZero() && firstAssistDelta(delta, opts) {
			tTTFT = time.Now()
		}
		if tFirstVisible.IsZero() && firstVisibleAssistDelta(delta) {
			tFirstVisible = time.Now()
			if sawReasoning && !printedThought {
				writeThoughtForLine(reasonSink, time.Since(tStart).Seconds())
				printedThought = true
			}
		}
		d := delta.Content
		if d == "" {
			continue
		}
		if skipLeadingNL {
			leadBuf += d
			t := strings.TrimLeft(leadBuf, "\n\r")
			if t == "" {
				continue
			}
			skipLeadingNL = false
			full = t
			if stopped, err := writeStreamContentLegacy(contentOut, t); err != nil {
				flushStreamOut(contentOut)
				return full, apitype.UsageStats{}, err
			} else if stopped {
				legacyStopped = true
				full = streamTruncatedContent(contentOut, full)
				break
			}
			continue
		}
		full += d
		if stopped, err := writeStreamContentLegacy(contentOut, d); err != nil {
			flushStreamOut(contentOut)
			return full, apitype.UsageStats{}, err
		} else if stopped {
			legacyStopped = true
			full = streamTruncatedContent(contentOut, full)
			break
		}
	}
	if legacyStopped {
		closeCompletionStream(stream)
	}
	err := stream.Err()
	if !legacyStopped {
		err = observer.verdict(err, chunks, usageRaw != "" || finished(acc))
	}
	if err != nil && !(legacyStopped && legacyStreamStopErrOK(err)) {
		if f, ok := contentOut.(interface{ Flush() error }); ok {
			_ = f.Flush()
		}
		return full, apitype.UsageStats{}, err
	}
	if !legacyStopped {
		if err := flushStreamOutErr(contentOut); err != nil {
			return full, apitype.UsageStats{}, err
		}
	}
	tEnd := time.Now()
	u := buildUsageStats(acc, reasoningFromUsage, tStart, tTTFT, tFirstVisible, tEnd, usageRaw)
	if sawReasoning && !printedThought && u.ThoughtSecs > 0 {
		writeThoughtForLine(reasonSink, u.ThoughtSecs)
	}
	return full, u, nil
}

func StreamAssistantTurn(ctx context.Context, client openai.Client, params openai.ChatCompletionNewParams, contentOut io.Writer, opts apitype.StreamOpts) (apitype.AssistantTurnResult, error) {
	params.StreamOptions = openai.ChatCompletionStreamOptionsParam{IncludeUsage: openai.Bool(true)}
	reasonSink := opts.ReasoningSink
	if reasonSink == nil {
		reasonSink = io.Discard
	}
	tStart := time.Now()
	var observer responseObserver
	stream := client.Chat.Completions.NewStreaming(ctx, params, observer.option())
	var acc openai.ChatCompletionAccumulator
	var chunks int
	skipLeadingNL := true
	var leadBuf string
	var reasoningFromUsage int64
	var usageRaw string
	var reasoningBuf strings.Builder
	var reasoningEncrypted string
	var reasoningItem string
	var tTTFT time.Time
	var tFirstVisible time.Time
	var printedThought bool
	var legacyStopped bool
	var proxyToolCorrection string
	for stream.Next() {
		if legacyStopped {
			break
		}
		ch := stream.Current()
		chunks++
		if corr := parseProxyCorrectionFromChunkRawJSON(ch.RawJSON()); corr != "" {
			proxyToolCorrection = corr
		}
		reportSidecar(ch.RawJSON(), opts)
		if ev := parseCursorToolEventFromChunkRawJSON(ch.RawJSON()); ev != "" && opts.OnDelta != nil {
			opts.OnDelta("cursor_tool", ev)
		}
		if ch.JSON.Usage.Valid() {
			usageRaw = ch.Usage.RawJSON()
			rt := ch.Usage.CompletionTokensDetails.ReasoningTokens
			if rt == 0 {
				rt = parseLooseReasoningTokensFromUsageRawJSON(ch.Usage.RawJSON())
			}
			reasoningFromUsage = rt
		}
		if !acc.AddChunk(ch) {
			flushStreamOut(contentOut)
			return apitype.AssistantTurnResult{}, streamAccumulatorRejectErr(stream)
		}
		if len(ch.Choices) == 0 {
			continue
		}
		delta := ch.Choices[0].Delta
		if enc := strings.TrimSpace(deltaStringField(delta.RawJSON(), "reasoning_encrypted_content")); enc != "" {
			reasoningEncrypted = enc
		}
		if item := strings.TrimSpace(deltaStringField(delta.RawJSON(), "reasoning_item")); item != "" {
			reasoningItem = item
		}
		rs := deltaReasoningText(delta.RawJSON())
		if rs != "" {
			reasoningBuf.WriteString(rs)
			if opts.OnDelta != nil {
				opts.OnDelta("reasoning", rs)
			}
			if opts.ShowThinking {
				writeReasoningDelta(reasonSink, rs)
			}
		}
		if tTTFT.IsZero() && firstAssistDelta(delta, opts) {
			tTTFT = time.Now()
		}
		if tFirstVisible.IsZero() && firstVisibleAssistDelta(delta) {
			tFirstVisible = time.Now()
			if reasoningBuf.Len() > 0 && !printedThought {
				writeThoughtForLine(reasonSink, time.Since(tStart).Seconds())
				printedThought = true
			}
		}
		d := delta.Content
		if d == "" {
			continue
		}
		if skipLeadingNL {
			leadBuf += d
			t := strings.TrimLeft(leadBuf, "\n\r")
			if t == "" {
				continue
			}
			skipLeadingNL = false
			if opts.OnDelta != nil {
				opts.OnDelta("content", t)
			}
			if stopped, err := writeStreamContentLegacy(contentOut, t); err != nil {
				flushStreamOut(contentOut)
				return apitype.AssistantTurnResult{}, err
			} else if stopped {
				legacyStopped = true
				break
			}
			continue
		}
		if opts.OnDelta != nil {
			opts.OnDelta("content", d)
		}
		if stopped, err := writeStreamContentLegacy(contentOut, d); err != nil {
			flushStreamOut(contentOut)
			return apitype.AssistantTurnResult{}, err
		} else if stopped {
			legacyStopped = true
			break
		}
	}
	if legacyStopped {
		closeCompletionStream(stream)
	}
	err := stream.Err()
	if !legacyStopped {
		err = observer.verdict(err, chunks, usageRaw != "" || finished(acc))
	}
	if err != nil && !(legacyStopped && legacyStreamStopErrOK(err)) {
		if f, ok := contentOut.(interface{ Flush() error }); ok {
			_ = f.Flush()
		}
		return apitype.AssistantTurnResult{}, err
	}
	if !legacyStopped {
		if err := flushStreamOutErr(contentOut); err != nil {
			return apitype.AssistantTurnResult{}, err
		}
	}
	tEnd := time.Now()
	var out apitype.AssistantTurnResult
	out.ReasoningText = tooling.StripLegacyToolBlocks(strings.TrimSpace(streamio.NormalizeReasoningWhitespace(reasoningBuf.String())))
	out.ReasoningEncrypted = reasoningEncrypted
	out.ReasoningItem = reasoningItem
	if legacyStopped {
		out.Content = streamTruncatedContent(contentOut, "")
	} else if len(acc.Choices) > 0 {
		choice := acc.Choices[0]
		out.FinishReason = strings.TrimSpace(choice.FinishReason)
		msg := choice.Message
		out.Content = msg.Content
		for _, tc := range msg.ToolCalls {
			if tc.Function.Name == "" {
				continue
			}
			out.ToolCalls = append(out.ToolCalls, apitype.AssistantToolCall{
				ID:        tc.ID,
				Name:      tc.Function.Name,
				Arguments: tc.Function.Arguments,
			})
		}
	}
	if out.FinishReason == "" && len(out.ToolCalls) > 0 {
		// Some OpenAI-compatible gateways omit the final reason while still
		// returning a complete tool-call message.
		out.FinishReason = apitype.FinishReasonToolCalls
	}
	out.ProxyToolCorrection = proxyToolCorrection
	out.Usage = buildUsageStats(acc, reasoningFromUsage, tStart, tTTFT, tFirstVisible, tEnd, usageRaw)
	if !printedThought && strings.TrimSpace(out.ReasoningText) != "" {
		writeThoughtForLine(reasonSink, out.Usage.ThoughtSecs)
	}
	return out, nil
}

func finished(acc openai.ChatCompletionAccumulator) bool {
	return len(acc.Choices) > 0 && strings.TrimSpace(acc.Choices[0].FinishReason) != ""
}

func AggregateConsecutiveTurnUsage(usages []apitype.UsageStats) apitype.UsageStats {
	if len(usages) == 0 {
		return apitype.UsageStats{}
	}
	if len(usages) == 1 {
		return usages[0]
	}
	out := usages[len(usages)-1]
	out.PromptTokens = 0
	out.CachedPromptTokens = 0
	out.CacheCreationPromptTokens = 0
	out.ReasoningTokens = 0
	out.ResponseTokens = 0
	out.TotalTokens = 0
	out.OutputTPS = 0
	out.PromptTPS = 0
	out.TurnWallSecs = 0
	var outputSeconds, promptSeconds, outputTokens, promptTokens float64
	for _, u := range usages {
		out.PromptTokens += u.PromptTokens
		out.CachedPromptTokens = chatstore.SumCacheTokens(out.CachedPromptTokens, u.CachedPromptTokens)
		out.CacheCreationPromptTokens = chatstore.SumCacheTokens(out.CacheCreationPromptTokens, u.CacheCreationPromptTokens)
		out.ReasoningTokens += u.ReasoningTokens
		out.ResponseTokens += u.ResponseTokens
		if u.TotalTokens > 0 {
			out.TotalTokens += u.TotalTokens
		} else {
			out.TotalTokens += u.PromptTokens + u.ReasoningTokens + u.ResponseTokens
		}
		out.TurnWallSecs += u.TurnWallSecs
		if u.OutputTPS > 0 {
			tokens := float64(u.ReasoningTokens + u.ResponseTokens)
			outputTokens += tokens
			outputSeconds += tokens / u.OutputTPS
		}
		if u.PromptTPS > 0 {
			promptTokens += float64(u.PromptTokens)
			promptSeconds += float64(u.PromptTokens) / u.PromptTPS
		}
	}
	if outputSeconds > 0 {
		out.OutputTPS = outputTokens / outputSeconds
	}
	if promptSeconds > 0 {
		out.PromptTPS = promptTokens / promptSeconds
	}
	out.TTFTSecs = usages[0].TTFTSecs
	if out.TotalTokens <= 0 {
		out.TotalTokens = out.PromptTokens + out.ReasoningTokens + out.ResponseTokens
	}
	return out
}

func UsageTokensDisplayParts(system string, msgs []chatstore.Message, u apitype.UsageStats) (contextTok, lastUserTok int64, contextEstimated bool, reasoningTok, responseTok, totalTok int64) {
	reasoningTok = u.ReasoningTokens
	responseTok = u.ResponseTokens
	contextTok, lastUserTok, contextEstimated = promptparts.UsagePromptParts(system, msgs, u.PromptTokens, u.CachedPromptTokens)
	totalTok = u.TotalTokens
	if totalTok <= 0 {
		totalTok = contextTok + lastUserTok + reasoningTok + responseTok
	}
	return
}

func OpenAIUsage(usage openai.CompletionUsage) apitype.UsageStats {
	reasoning := usage.CompletionTokensDetails.ReasoningTokens
	if reasoning == 0 {
		reasoning = parseLooseReasoningTokensFromUsageRawJSON(usage.RawJSON())
	}
	var flags struct {
		ReasoningEstimated bool `json:"reasoning_tokens_estimated"`
	}
	_ = json.Unmarshal([]byte(usage.RawJSON()), &flags)
	if flags.ReasoningEstimated {
		reasoning = 0
	}
	return openAIUsage(usage, reasoning, usage.RawJSON())
}

func openAIUsage(usage openai.CompletionUsage, reasoning int64, raw string) apitype.UsageStats {
	var costs struct {
		Estimated        bool     `json:"estimated"`
		PromptTokens     *int64   `json:"prompt_tokens"`
		CompletionTokens *int64   `json:"completion_tokens"`
		Cost             *float64 `json:"cost"`
		CostUSD          *float64 `json:"cost_usd"`
		ReferenceCost    *float64 `json:"reference_cost_usd"`
	}
	_ = json.Unmarshal([]byte(raw), &costs)
	cost := costs.CostUSD
	if cost == nil {
		cost = costs.Cost
	}
	total := usage.TotalTokens
	if total == 0 {
		total = usage.PromptTokens + usage.CompletionTokens
	}
	return apitype.UsageStats{
		Reported:                  !costs.Estimated && costs.PromptTokens != nil && costs.CompletionTokens != nil,
		CostUSD:                   cost,
		ReferenceCostUSD:          costs.ReferenceCost,
		PromptTokens:              usage.PromptTokens,
		CachedPromptTokens:        parseCacheCounter(raw, "cached_tokens", "cache_read_input_tokens", "cache_read_tokens", "prompt_cache_hit_tokens"),
		CacheCreationPromptTokens: parseLooseCacheWriteTokensFromUsageRawJSON(raw),
		ReasoningTokens:           reasoning,
		ResponseTokens:            max(0, usage.CompletionTokens-reasoning),
		TotalTokens:               total,
	}
}

func buildUsageStats(acc openai.ChatCompletionAccumulator, reasoningTok int64, tStart, tTTFT, tFirstVisible, tEnd time.Time, usageRaw string) apitype.UsageStats {
	u := openAIUsage(acc.Usage, reasoningTok, usageRaw)
	u.TurnWallSecs = tEnd.Sub(tStart).Seconds()
	if !tFirstVisible.IsZero() {
		u.ThoughtSecs = tFirstVisible.Sub(tStart).Seconds()
	} else if reasoningTok > 0 {
		u.ThoughtSecs = u.TurnWallSecs
	}
	if tTTFT.IsZero() {
		if reasoningTok > 0 {
			u.TTFTSecs = u.TurnWallSecs
			genDur := u.TurnWallSecs
			outToks := u.ResponseTokens + u.ReasoningTokens
			if genDur > 0 && outToks > 0 {
				u.OutputTPS = float64(outToks) / genDur
			}
			if u.TTFTSecs > 0 && u.PromptTokens > 0 {
				u.PromptTPS = float64(u.PromptTokens) / u.TTFTSecs
			}
		}
		return u
	}
	u.TTFTSecs = tTTFT.Sub(tStart).Seconds()
	genDur := tEnd.Sub(tTTFT).Seconds()
	outToks := u.ResponseTokens + u.ReasoningTokens
	if genDur > 0 && outToks > 0 {
		u.OutputTPS = float64(outToks) / genDur
	}
	if u.TTFTSecs > 0 && u.PromptTokens > 0 {
		u.PromptTPS = float64(u.PromptTokens) / u.TTFTSecs
	}
	return u
}
