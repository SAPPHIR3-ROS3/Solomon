package agentruntime

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/cievents"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/runtime/toolbatch"
	agenttools "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/tools"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/chatstore"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/checkpoint"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/llm"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/llm/images"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/logging"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/mediaartifact"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/termcolor"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/tooling"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/tooloutput"
)

func (r *Runtime) beginNestedRun(ctx context.Context, cfg NestedRunConfig) (NestedRunConfig, *chatstore.SubSession, string, error) {
	if err := r.resolveSubagentRole(&cfg); err != nil {
		return cfg, nil, "", err
	}
	sess, id, err := r.prepareSubSession(ctx, cfg)
	if err != nil {
		return cfg, nil, "", err
	}
	if strings.TrimSpace(cfg.RoleModel) == "" && sess != nil {
		cfg.RoleProvider, cfg.RoleModel = subagentRoleFromSession(sess)
	}
	if strings.TrimSpace(cfg.RoleProvider) != "" && strings.TrimSpace(cfg.RoleModel) != "" {
		if err := r.resolveSubagentRole(&cfg); err != nil {
			return cfg, nil, "", err
		}
	}
	return cfg, sess, id, nil
}

func (r *Runtime) runNestedWithConfig(ctx context.Context, cfg NestedRunConfig) (result NestedRunResult, err error) {
	cfg, sess, id, err := r.beginNestedRun(ctx, cfg)
	if err != nil {
		return NestedRunResult{}, err
	}
	defer func(turn context.Context) { r.endNestedTurn(turn, cfg, id, err) }(ctx)
	if !cfg.RunInBackground {
		runCtx, cancel := context.WithCancel(ctx)
		defer cancel()
		if err := subagentRuns.RegisterRun(runCtx, sess, cancel); err != nil {
			return NestedRunResult{}, err
		}
		defer subagentRuns.FinishRun(id)
		ctx = runCtx
	}
	defer func() {
		if chatstore.SubSessionRunning(sess.Status) {
			sess.Status = chatstore.SubStatusPaused
			_ = r.persistSubSession(sess)
		}
	}()
	ctx = context.WithValue(ctx, subagentDepthKey{}, subagentSessionDepth(sess))
	if _, spawned := ctx.Value(editCheckpointKey{}).(int); cfg.RunInBackground || !spawned {
		ctx = context.WithValue(ctx, editCheckpointKey{}, currentCheckpoint)
	}
	ctx, releaseLocks := r.withSubagentIdentity(ctx, sess)
	defer releaseLocks()
	ctx, stopRuns := r.withOwnRuns(ctx, sess)
	defer stopRuns()
	system := cfg.SysPrompt
	if system == "" {
		system = sess.SysPrompt
	}
	if system == "" {
		p := cfg.SysPromptPath
		if p == "" && sess != nil {
			p = sess.SysPromptPath
		}
		if p != "" {
			p = agenttools.ResolveSysPromptPath(r.ProjRoot, p)
			b, err := os.ReadFile(p)
			if err != nil {
				return NestedRunResult{}, err
			}
			system = string(b)
			if r.Instructions != nil {
				if merged, err := r.mergeSystemWithInstructions(system); err == nil {
					system = merged
				}
			}
		}
	}
	system, err = r.AugmentNestedCustomSystem(system)
	if err != nil {
		return NestedRunResult{}, err
	}
	if !r.EphemeralSession {
		if err := r.persistSubSession(sess); err != nil {
			return NestedRunResult{}, err
		}
		if !cfg.RunInBackground && r.machineMode() && id != "" && strings.TrimSpace(cfg.ParentToolCallID) != "" {
			r.ciEmit(cievents.SubagentStart(cfg.ParentToolCallID, id, sess.Status))
		}
		if cfg.RunInBackground {
			_ = subagentRuns.UpsertActiveEntry(r.activeEntryFor(sess))
			defer func() { _ = subagentRuns.RemoveActiveEntry(id) }()
		}
	}
	ctx = context.WithValue(ctx, subagentCallerKey{}, activeNestedState{
		subchatID:    id,
		origin:       sess.Origin,
		parentChatID: sess.ParentChatID,
		projectHex:   sess.ProjectHex,
	})

	quiet := cfg.RunInBackground
	streamOut := r.Out
	if quiet {
		streamOut = io.Discard
	}

	msgs := append([]chatstore.Message(nil), sess.Messages...)
	nestedCheckpointSeq := nestedCheckpointLast(msgs)
	var transcript strings.Builder
	var usageTurns []llm.UsageStats
	var usageSys string
	var usageMsgs []chatstore.Message
	flushUsageStats := func() {
		if !r.Cfg.UsageStatsEnabled() || len(usageTurns) == 0 {
			usageTurns = nil
			return
		}
		agg := llm.AggregateConsecutiveTurnUsage(usageTurns)
		ctxTok, usrTok, ctxEst, reasonTok, respTok, totalTok := llm.UsageTokensDisplayParts(usageSys, usageMsgs, agg)
		fmt.Fprintln(streamOut, termcolor.UsageTokensLine(ctxTok, usrTok, reasonTok, respTok, totalTok, agg.CachedPromptTokens, agg.CacheCreationPromptTokens, agg.OutputTPS, agg.TTFTSecs, agg.PromptTPS, ctxEst, agg.TurnWallSecs))
		if !r.EphemeralSession {
			chatstore.ApplyTurnUsageDisplayToLastSubAssistant(sess, ctxTok, usrTok, ctxEst, reasonTok, respTok, totalTok, agg.CachedPromptTokens, agg.CacheCreationPromptTokens, agg.OutputTPS, agg.TTFTSecs, agg.PromptTPS, agg.TurnWallSecs)
			_ = r.persistSubSession(sess)
		}
		usageTurns = nil
	}
	effort, forceDisable := r.Cfg.EffectiveSubagentReasoningEffort(cfg.ReasoningEffort)
	if strings.TrimSpace(cfg.ReasoningEffort) == "" && sess.ReasoningEffort != "" {
		effort, forceDisable = r.Cfg.EffectiveSubagentReasoningEffort(sess.ReasoningEffort)
	}
	for iteration := 0; iteration < 512; iteration++ {
		if err := ctx.Err(); err != nil {
			return NestedRunResult{Output: transcript.String(), SubchatID: id, Status: chatstore.SubStatusPaused}, err
		}
		if _, err := r.deliverNestedCompletions(ctx, sess, &msgs, &nestedCheckpointSeq, false); err != nil {
			return NestedRunResult{Output: transcript.String(), SubchatID: id, Status: chatstore.SubStatusPaused}, err
		}
		dur := time.Duration(config.SubagentTimeout(r.Cfg)) * time.Minute
		roundCtx, cancel := context.WithDeadline(ctx, time.Now().Add(dur))
		provider, model := r.Cfg.Current.Provider, r.Model
		if r.Prov != nil && r.Prov.Name != "" {
			provider = r.Prov.Name
		}
		if cfg.RoleModel != "" {
			provider, model = cfg.RoleProvider, cfg.RoleModel
		}
		fastMode := r.Cfg.FastModeEnabledForProvider(config.ProviderByName(r.Cfg, provider))
		if cfg.ResumeID != "" && sess.FastMode != nil {
			fastMode = *sess.FastMode
		}
		turn, legacySW, err := r.streamNestedAssistant(roundCtx, streamOut, system, msgs, r.subSessionImageFiles(sess), forceDisable, effort, cfg, id, fastMode)
		cancel()
		if ctx.Err() != nil {
			err = ctx.Err()
		}
		if errors.Is(err, context.DeadlineExceeded) {
			flushUsageStats()
			logging.Log(logging.WARNING_LOG_LEVEL, "subagent round deadline exceeded", logging.LogOptions{Params: map[string]any{"timeout_min": config.SubagentTimeout(r.Cfg)}})
			if r.machineMode() {
				r.ciEmit(cievents.ErrorEvent(cievents.ExitTimeout, "subagent timeout"))
				sess.Status = chatstore.SubStatusPaused
				_ = r.persistSubSession(sess)
				return NestedRunResult{Output: transcript.String(), SubchatID: id, Status: sess.Status}, cievents.TimeoutError(err)
			}
			if quiet {
				sess.Status = chatstore.SubStatusPaused
				sess.Messages = msgs
				_ = r.persistSubSession(sess)
				return NestedRunResult{Output: transcript.String(), SubchatID: id, Status: sess.Status}, nil
			}
			sum, _ := r.summarizeNested(ctx, msgs)
			termcolor.WriteSystem(r.Out, sum+"\nSubagent paused (timeout).")
			line, _ := config.ReadPromptLine(r.promptIO(), "Continue? [y/N]: ")
			if strings.TrimSpace(strings.ToLower(line)) != "y" {
				sess.Status = chatstore.SubStatusPaused
				sess.Messages = msgs
				_ = r.persistSubSession(sess)
				return NestedRunResult{Output: transcript.String(), SubchatID: id, Status: sess.Status}, nil
			}
			continue
		}
		if err != nil {
			flushUsageStats()
			if isMalformedLegacyToolErr(err) {
				if !r.machineMode() && !quiet {
					termcolor.WriteSystem(r.Out, legacyToolScreenMessage(err))
					fmt.Fprintln(r.Out)
				}
				msgs = append(msgs, chatstore.Message{Role: "user", Content: r.toolInvocationCorrectionForError(err)})
				continue
			}
			if !errors.Is(err, context.Canceled) {
				logging.Log(logging.ERROR_LOG_LEVEL, "subagent assistant stream failed", logging.LogOptions{Params: map[string]any{"err": err.Error()}})
			}
			sess.Status = chatstore.SubStatusPaused
			sess.Messages = msgs
			if notice, reset, limited := llm.RateLimitDetails(err, time.Now()); limited {
				sess.RateLimitNotice, sess.RateLimitResetAt = notice, reset
			}
			_ = r.persistSubSession(sess)
			return NestedRunResult{Output: transcript.String(), SubchatID: id, Status: sess.Status}, err
		}
		if r.Cfg.UsageStatsEnabled() {
			usageTurns = append(usageTurns, turn.Usage)
			usageSys, usageMsgs = system, msgs
		}
		if rt := strings.TrimSpace(turn.ReasoningText); rt != "" {
			transcript.WriteString(rt)
			transcript.WriteByte('\n')
		}
		transcript.WriteString(turn.Content)
		transcript.WriteByte('\n')
		nestedCheckpointSeq++
		ast := chatstore.Message{Provider: provider, Model: model, ReasoningEffort: effort, FastMode: &fastMode, CreatedAt: time.Now(), Role: "assistant", Content: turn.Content, ReasoningText: tooling.StripLegacyToolBlocks(strings.TrimSpace(turn.ReasoningText)), ReasoningEncrypted: strings.TrimSpace(turn.ReasoningEncrypted), ReasoningItem: strings.TrimSpace(turn.ReasoningItem)}
		ast.MediaPreviews = mediaartifact.CaptureReferences(tooling.LegacyProseOutsideToolCalls(turn.Content), r.ProjRoot)
		if len(ast.MediaPreviews) > 0 {
			ast.MediaRoot = r.ProjRoot
		}
		stampNestedMessageCheckpoint(&ast, nestedCheckpointSeq)
		ast.AnthropicThinking = turn.AnthropicThinking
		for _, tc := range turn.ToolCalls {
			ast.ToolCalls = append(ast.ToolCalls, chatstore.ToolCall{ID: tc.ID, Name: tc.Name, Arguments: tc.Arguments})
		}
		msgs = append(msgs, ast)
		sess.Messages = msgs
		sess.LastMessageAt = time.Now().UTC()
		if !r.EphemeralSession {
			_ = r.persistSubSession(sess)
		}
		invs, toolIDs, rejectNative, malformed := r.ResolveTurnInvocations(turn, legacySW)
		if rejectNative {
			appendNestedRejectedToolResults(&msgs, &nestedCheckpointSeq, turn.ToolCalls, "native API tool_calls are disabled because legacy tools force is ON")
			if !r.machineMode() && !quiet {
				termcolor.WriteSystem(r.Out, "Legacy tools force: native API tool_calls were ignored. Use <tool_calls> XML in assistant text.")
				fmt.Fprintln(r.Out)
			}
			nestedCheckpointSeq++
			correction := chatstore.Message{Role: "user", Content: tooling.LegacyOnlyCorrection}
			stampNestedMessageCheckpoint(&correction, nestedCheckpointSeq)
			msgs = append(msgs, correction)
			sess.Messages = msgs
			sess.LastMessageAt = time.Now().UTC()
			if !r.EphemeralSession {
				_ = r.persistSubSession(sess)
			}
			continue
		}
		if malformed != nil {
			appendNestedRejectedToolResults(&msgs, &nestedCheckpointSeq, turn.ToolCalls, malformed.Error())
			if !r.machineMode() && !quiet {
				termcolor.WriteSystem(r.Out, legacyToolScreenMessage(malformed))
				fmt.Fprintln(r.Out)
			}
			nestedCheckpointSeq++
			correction := chatstore.Message{Role: "user", Content: r.toolInvocationCorrectionForError(malformed)}
			stampNestedMessageCheckpoint(&correction, nestedCheckpointSeq)
			msgs = append(msgs, correction)
			sess.Messages = msgs
			sess.LastMessageAt = time.Now().UTC()
			if !r.EphemeralSession {
				_ = r.persistSubSession(sess)
			}
			continue
		}
		if len(invs) == 0 {
			if delivered, err := r.deliverNestedCompletions(ctx, sess, &msgs, &nestedCheckpointSeq, true); err != nil {
				return NestedRunResult{Output: transcript.String(), SubchatID: id, Status: chatstore.SubStatusPaused}, err
			} else if delivered {
				continue
			}
			flushUsageStats()
			sess.RateLimitNotice, sess.RateLimitResetAt = "", time.Time{}
			sess.Status = chatstore.SubStatusDone
			level, cut := r.planHistoryCut(msgs, 0)
			tooloutput.ApplyCut(msgs, msgs, cut, level)
			sess.Messages = msgs
			if err := r.persistSubSession(sess); err != nil {
				return NestedRunResult{Output: transcript.String(), SubchatID: id, Status: sess.Status}, err
			}
			if cfg.RunInBackground {
				_ = subagentRuns.RemoveActiveEntry(id)
			}
			return NestedRunResult{Output: transcript.String(), SubchatID: id, Status: sess.Status}, nil
		}
		type preparedToolCall struct {
			inv           tooling.Invocation
			toolID        string
			checkpointSeq int
		}
		prepared := make([]preparedToolCall, len(invs))
		for i := range invs {
			inv := invs[i]
			nestedCheckpointSeq++
			stampNestedToolCallCheckpoint(msgs, i, nestedCheckpointSeq)
			toolID := ""
			if i < len(toolIDs) {
				toolID = toolIDs[i]
			}
			inv.ToolCallID = toolID
			inv.CheckpointSeq = nestedCheckpointSeq
			if !quiet {
				r.printToolLine(nestedCheckpointSeq, "", inv.Name, inv.Args)
			}
			for _, line := range formatToolPlainLines(inv.Name, inv.Args) {
				transcript.WriteString(line + "\n")
			}
			prepared[i] = preparedToolCall{inv: inv, toolID: toolID, checkpointSeq: nestedCheckpointSeq}
			if inv.Name == "subagent" && toolID != "" {
				r.ciEmit(cievents.ToolStart(0, toolID, inv.Name, inv.Args, nestedCheckpointSeq, ""))
			}
		}

		execInvs := make([]tooling.Invocation, len(prepared))
		for i := range prepared {
			execInvs[i] = prepared[i].inv
		}
		toolStartedAt := time.Now()
		results := toolbatch.RunNested(ctx, execInvs, len(turn.ToolCalls) > 1, r.execToolNestedAware)

		for i := len(msgs) - 1; i >= 0; i-- {
			if msgs[i].Role == "assistant" {
				msgs[i].ToolWallSecs += time.Since(toolStartedAt).Seconds()
				break
			}
		}
		sess.Messages = msgs
		if !r.EphemeralSession {
			_ = r.persistSubSession(sess)
		}

		for i := range prepared {
			inv := prepared[i].inv
			toolID := prepared[i].toolID
			toolResultSeq := prepared[i].checkpointSeq
			res, err := results[i].Value, results[i].Err
			if err != nil {
				logging.Log(logging.WARNING_LOG_LEVEL, "nested tool execution failed", logging.LogOptions{Params: map[string]any{"tool": inv.Name, "err": err.Error()}})
				res = map[string]any{"error": err.Error()}
			}
			if err == nil && chatstore.IsCapabilityTool(inv.Name) {
				if payload, marshalErr := json.Marshal(res); marshalErr == nil {
					sess.Capabilities.Capture(inv.Name, string(payload))
				}
			}
			res, toolImages := images.TakeToolAttachments(res)
			toolImages = mediaartifact.Capture(res, r.ProjRoot, toolImages)
			res, apiContent := r.applyToolOutput(res, inv, msgs, sess.Capabilities)
			b, err := json.Marshal(res)
			if err != nil {
				b = []byte(`{"error":"marshal"}`)
			}
			payload := string(b)
			if inv.Name == "subagent" && toolID != "" {
				r.ciEmit(cievents.ToolResult(0, toolID, inv.Name, b, ""))
			}
			toolResult := chatstore.ToolResultMessage(toolID, payload, apiContent)
			toolResult.ToolImages, toolResult.MediaRoot = toolImages, r.ProjRoot
			stampNestedMessageCheckpoint(&toolResult, toolResultSeq)
			msgs = append(msgs, toolResult)
		}
		sess.Messages = msgs
		if !r.EphemeralSession {
			_ = r.persistSubSession(sess)
		}
	}
	flushUsageStats()
	sess.Status = chatstore.SubStatusDone
	if err := r.persistSubSession(sess); err != nil {
		return NestedRunResult{Output: transcript.String(), SubchatID: id, Status: sess.Status}, err
	}
	return NestedRunResult{Output: transcript.String(), SubchatID: id, Status: sess.Status}, nil
}

func nestedCheckpointLast(messages []chatstore.Message) int {
	last := -1
	for _, message := range messages {
		if message.CpSeqSet || message.CheckpointSeq > 0 {
			last = maxCheckpointSequence(last, message.CheckpointSeq)
		}
		for _, tool := range message.ToolCalls {
			if tool.CpSeqSet || tool.CheckpointSeq > 0 {
				last = maxCheckpointSequence(last, tool.CheckpointSeq)
			}
		}
	}
	return last
}

func stampNestedMessageCheckpoint(message *chatstore.Message, sequence int) {
	message.CheckpointSeq = sequence
	message.CpSeqSet = true
}

func stampNestedToolCallCheckpoint(messages []chatstore.Message, toolIndex, sequence int) {
	for index := len(messages) - 1; index >= 0; index-- {
		if messages[index].Role != "assistant" || toolIndex >= len(messages[index].ToolCalls) {
			continue
		}
		checkpoint.StampToolCall(&messages[index].ToolCalls[toolIndex], sequence, "")
		return
	}
}

func maxCheckpointSequence(current, candidate int) int {
	if candidate > current {
		return candidate
	}
	return current
}
