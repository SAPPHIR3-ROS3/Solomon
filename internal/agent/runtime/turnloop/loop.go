package turnloop

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/cievents"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/commands"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/runtime/btw"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/runtime/toolbatch"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/chatstore"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/checkpoint"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/llm"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/llm/images"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/logging"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/mediaartifact"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/termcolor"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/terminalmedia"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/tooling"
)

const maxConsecutiveProxyCorrections = 3

const proxyCorrectionLoopBailoutMsg = "Cursor proxy correction loop (%d attempts). Cursor built-ins are disabled — use native tool_calls only: searchTools (discover deferred SDK), orchestrate (run workspace scripts), searchSkill and loadSkill (skills). Reply in plain text or emit a corrected native invocation."

func Run(ctx context.Context, h Host) error {
	if err := h.WaitProviderReady(ctx); err != nil {
		return err
	}
	if err := h.EnsureCursorSidecar(ctx); err != nil {
		return err
	}
	stopErr := h.UserStopGeneration()
	runCtx, stopRun := context.WithCancelCause(ctx)
	defer stopRun(nil)
	defer bindGenerationStop(runCtx, stopRun, stopErr)()
	out := h.Out()
	mediaRoot := h.SlashDeps(runCtx).ProjRoot
	var mux *btw.OutputMux
	var btwSvc *btw.Service
	var restoreOut func()
	if !h.MachineMode() {
		mux = btw.NewOutputMux(out)
		out = mux
		restoreOut = h.BindTurnOut(mux)
		btwSvc = btw.NewService(h, mux, runCtx, stopRun, stopErr)
		btwSvc.Start()
		defer btwSvc.Stop()
	}
	if restoreOut != nil {
		defer restoreOut()
	}
	defer func() {
		if !h.MachineMode() {
			FlushPendingSystem(out)
		}
	}()
	var usageTurns []llm.UsageStats
	var usageContextEstimate int64
	var usageSys string
	var usageMsgs []chatstore.Message
	flushUsageStats := func() {
		if h.MachineMode() || !h.Config().UsageStatsEnabled() || len(usageTurns) == 0 {
			usageTurns = nil
			return
		}
		printTurnUsage(h, out, usageSys, usageMsgs, usageTurns, usageContextEstimate)
		usageTurns = nil
	}
	turnSeparatorPending := !h.MachineMode()
	consecutiveProxyCorrections := 0
	compileRetryState := CompileRetryState{}
	var budget toolBudget
	var sys string
	var toolDefs []llm.ToolDef
	var legacyTools bool
	var cursorOverhead int64
	cursorSub := h.Provider().IsCursorSub()
	refreshInstructions := true
	for runCtx.Err() == nil {
		if refreshInstructions {
			var err error
			sys, toolDefs, legacyTools, err = loadTurnInstructions(h)
			if err != nil {
				return err
			}
			if cursorSub {
				cursorOverhead = cursorPromptOverhead(sys, toolDefs)
			}
			refreshInstructions = false
		}
		if _, err := deliverSubagentCompletions(runCtx, h, false); err != nil {
			return err
		}
		if budget.exhausted() {
			flushUsageStats()
			if !h.MachineMode() {
				commands.PrintSystemf(out, "stopped after %d tool calls. Send another message to continue", budget.executions)
			}
			return nil
		}
		msgs, imageFiles := h.SessionMessagesSnapshot()
		var contextEstimate int64
		if cursorSub {
			contextEstimate = cursorOverhead + chatstore.EstimatePromptContext(msgs)
		}
		compacted, err := compactBeforeRequest(runCtx, h, msgs, contextEstimate)
		if err != nil {
			if interruptedDuringGeneration(ctx, runCtx, err, stopErr) {
				flushUsageStats()
				logging.Log(logging.INFO_LOG_LEVEL, h.GenerationStoppedMessage())
				if !h.MachineMode() {
					h.ShowGenerationStopped(out)
				}
				return nil
			}
			flushUsageStats()
			logging.Log(logging.ERROR_LOG_LEVEL, "auto-compact failed", logging.LogOptions{Params: map[string]any{"err": err.Error()}})
			if h.MachineMode() {
				return h.WrapLLMErr(err)
			}
			return err
		}
		if compacted {
			msgs, imageFiles = h.SessionMessagesSnapshot()
			if cursorSub {
				contextEstimate = cursorOverhead + chatstore.EstimatePromptContext(msgs)
			}
		}
		provider := h.Config().Current.Provider
		if p := h.Provider(); p != nil && p.Name != "" {
			provider = p.Name
		}
		reasoningEffort := h.Config().ReasoningEffortDisplayLabel()
		fastMode := h.Config().FastModeEnabledForProvider(h.Provider())
		var cacheKey string
		mutateSessionMetadata(h, func(s *chatstore.Session) {
			if s != nil {
				cacheKey = strings.TrimSpace(s.ID)
			}
		})
		turnReq := llm.TurnRequest{
			Cfg:                   h.Config(),
			Model:                 h.ModelName(),
			System:                sys,
			Messages:              msgs,
			ImageFiles:            imageFiles,
			Tools:                 toolDefs,
			ParallelToolCalls:     true,
			ForceDisableReasoning: false,
			CacheKey:              cacheKey,
		}
		if h.Config().ReasoningEffortIsNone() {
			turnReq.ForceDisableReasoning = true
		}
		var astSeq int
		var branchKey string
		mutateSessionMetadata(h, func(s *chatstore.Session) {
			astSeq = checkpoint.Bump(s)
			branchKey = s.CheckpointBranchSuffix
		})
		turnIdx := h.CITurn()
		if turnSeparatorPending {
			termcolor.PrintChatSeparator(out)
			turnSeparatorPending = false
		}
		if h.MachineMode() {
			event := cievents.AssistantStart(turnIdx, astSeq)
			if branchKey != "" {
				event["checkpoint_branch"] = branchKey
			}
			h.CIEmit(event)
		} else {
			reasoningEff := h.Config().ReasoningEffortDisplayLabel()
			fastTag := ""
			if h.Config().FastModeEnabledForProvider(h.Provider()) {
				fastTag = " " + termcolor.WrapThinking("(fast)")
			}
			fmt.Fprintf(out, "%s%s (%s)%s: ", checkpoint.FormatLinePrefix(astSeq, branchKey), termcolor.WrapAssistant(h.ModelName()), termcolor.WrapThinking(reasoningEff), fastTag)
		}
		var legacySW *tooling.LegacyStreamWriter
		legacyOut := out
		if h.MachineMode() {
			legacyOut = io.Discard
		} else {
			legacyOut = termcolor.NewErrorLineWriter(out)
		}
		var contentOut io.Writer = legacyOut
		if legacyTools {
			allowed, err := h.AllowedToolNames()
			if err != nil {
				return err
			}
			legacySW, contentOut = h.NewLegacyStreamWriter(legacyOut, true, allowed)
		}
		streamOpts := h.StreamOptsWithRetry(h.Config().ShowThinking, out)
		if h.MachineMode() && !legacyTools {
			contentOut = io.Discard
			streamOpts = h.StreamOptsCI(turnIdx)
		} else if h.MachineMode() {
			streamOpts = h.StreamOptsCI(turnIdx)
		}
		if runCtx.Err() != nil {
			return nil
		}
		if h.Backend() == nil {
			return fmt.Errorf("LLM backend not configured")
		}
		streaming := !h.MachineMode()
		if streaming {
			EnterStreaming()
		}
		turn, err := h.Backend().StreamTurn(runCtx, turnReq, contentOut, streamOpts)
		if !h.MachineMode() {
			fmt.Fprintln(out)
		}
		if streaming {
			LeaveStreaming(out)
		}
		if err == nil && strings.TrimSpace(turn.Content) == "" && len(turn.ToolCalls) == 0 && strings.TrimSpace(turn.ProxyToolCorrection) == "" {
			err = fmt.Errorf("provider %s, model %s returned an empty response (finish reason %q): no assistant text or tool calls were received", provider, turnReq.Model, turn.FinishReason)
		}
		if err != nil || runCtx.Err() != nil {
			if interruptedDuringGeneration(ctx, runCtx, err, stopErr) {
				flushUsageStats()
				logging.Log(logging.INFO_LOG_LEVEL, h.GenerationStoppedMessage())
				if !h.MachineMode() {
					h.ShowGenerationStopped(out)
				}
				return nil
			}
			if h.IsMalformedLegacyToolErr(err) {
				flushUsageStats()
				if err2 := h.HandleMalformedLegacyTool(err); err2 != nil {
					return err2
				}
				continue
			}
			flushUsageStats()
			logging.Log(logging.ERROR_LOG_LEVEL, "assistant stream failed", logging.LogOptions{Params: map[string]any{"err": err.Error()}})
			if h.MachineMode() {
				return h.WrapLLMErr(err)
			}
			return err
		}
		if h.MachineMode() {
			tcs := make([]chatstore.ToolCall, 0, len(turn.ToolCalls))
			for _, tc := range turn.ToolCalls {
				tcs = append(tcs, chatstore.ToolCall{ID: tc.ID, Name: tc.Name, Arguments: tc.Arguments})
			}
			h.CIEmit(cievents.AssistantEnd(turnIdx, turn.Content, strings.TrimSpace(turn.ReasoningText), h.ToolCallsForCI(tcs)))
			h.SetCITurn(turnIdx + 1)
		}
		if h.Config().UsageStatsEnabled() {
			usageTurns = append(usageTurns, turn.Usage)
			usageSys, usageMsgs, usageContextEstimate = sys, msgs, contextEstimate
		}
		proxyCorrection := strings.TrimSpace(turn.ProxyToolCorrection)
		turnContent := turn.Content
		if h.ExternalToolBridge() && proxyCorrection == "" {
			cleaned, fallback := h.StripCursorProxyInlineErrors(turn.Content)
			if fallback != "" {
				turnContent = cleaned
				proxyCorrection = fallback
			}
		}
		ast := chatstore.Message{Provider: provider, Model: turnReq.Model, ReasoningEffort: reasoningEffort, FastMode: &fastMode, CreatedAt: time.Now(), Role: "assistant", Content: turnContent, ReasoningText: tooling.StripLegacyToolBlocks(strings.TrimSpace(turn.ReasoningText)), ReasoningEncrypted: strings.TrimSpace(turn.ReasoningEncrypted), ReasoningItem: strings.TrimSpace(turn.ReasoningItem)}
		ast.MediaPreviews = mediaartifact.CaptureReferences(tooling.LegacyProseOutsideToolCalls(turnContent), mediaRoot)
		if len(mediaartifact.References(tooling.LegacyProseOutsideToolCalls(turnContent), mediaRoot)) > 0 {
			ast.MediaRoot = mediaRoot
		}
		if !h.MachineMode() {
			seen := terminalmedia.WriteAttachments(runCtx, out, ast.MediaPreviews)
			terminalmedia.WriteReferences(runCtx, out, tooling.LegacyProseOutsideToolCalls(turnContent), mediaRoot, seen)
		}
		ast.AnthropicThinking = turn.AnthropicThinking
		for _, tc := range turn.ToolCalls {
			ast.ToolCalls = append(ast.ToolCalls, chatstore.ToolCall{ID: tc.ID, Name: tc.Name, Arguments: tc.Arguments})
		}
		ast.PromptContextEstimate = contextEstimate
		llm.PopulateAssistantTurnUsage(&ast, sys, msgs, turn.Usage)
		chatstore.BackfillAssistantUsageFromTextIfEmpty(&ast, msgs)
		saveMainMessageChange(h, "assistantTurn", func(s *chatstore.Session) int {
			checkpoint.StampMsg(&ast, s, astSeq)
			s.Messages = append(s.Messages, ast)
			s.LastMessageAt = time.Now()
			return len(s.Messages) - 1
		})
		invs, toolIDs, rejectNative, malformed := h.ResolveTurnInvocations(turn, legacySW)
		if rejectNative {
			h.RecordRejectedToolCalls(turn, turnIdx, "native API tool_calls are disabled because legacy tools force is ON")
			if err2 := h.HandleRejectedNativeToolCall(); err2 != nil {
				return err2
			}
			continue
		}
		if malformed != nil {
			h.RecordRejectedToolCalls(turn, turnIdx, malformed.Error())
			var err2 error
			if errors.Is(malformed, tooling.ErrMalformedNativeTool) {
				err2 = h.HandleNativeToolError(malformed)
			} else {
				err2 = h.HandleMalformedLegacyTool(malformed)
			}
			if err2 != nil {
				return err2
			}
			continue
		}
		h.SyncLegacyToolCallsToLastAssistant(invs)
		h.PersistSessionOrLog("toolInvocations")
		if len(invs) == 0 {
			explicitStop := strings.EqualFold(strings.TrimSpace(turn.FinishReason), llm.FinishReasonStop)
			if !explicitStop && proxyCorrection != "" {
				consecutiveProxyCorrections++
				if consecutiveProxyCorrections > maxConsecutiveProxyCorrections {
					flushUsageStats()
					if !h.MachineMode() {
						commands.PrintSystemf(out, proxyCorrectionLoopBailoutMsg, consecutiveProxyCorrections)
					}
					return nil
				}
				if err2 := h.HandleProxyToolCorrection(proxyCorrection); err2 != nil {
					return err2
				}
				continue
			}
			consecutiveProxyCorrections = 0
			flushUsageStats()
			if h.MachineMode() {
				h.SetCIFinalContent(turn.Content)
			}
			if delivered, err := deliverSubagentCompletions(runCtx, h, true); err != nil {
				return err
			} else if delivered {
				continue
			}
			return nil
		}
		budget.note(invs)
		stopAfterToolBatch := false
		stopReason := ""
		type preparedToolCall struct {
			inv       tooling.Invocation
			toolID    string
			toolCpSeq int
		}
		prepared := make([]preparedToolCall, len(invs))
		if interruptedDuringGeneration(ctx, runCtx, nil, stopErr) {
			if err := appendSyntheticToolResults(h, astSeq, invs, toolIDs, 0); err != nil {
				return err
			}
			flushUsageStats()
			h.ShowGenerationStopped(out)
			return nil
		}
		for i := range invs {
			inv := invs[i]
			toolID := ""
			if i < len(toolIDs) {
				toolID = toolIDs[i]
			}
			var toolCpSeq int
			if h.MachineMode() {
				var toolBranch string
				mutateSessionMetadata(h, func(s *chatstore.Session) {
					toolCpSeq = checkpoint.Bump(s)
					toolBranch = s.CheckpointBranchSuffix
				})
				h.StampToolCallCheckpoint(i, toolCpSeq, toolBranch)
				h.CIEmit(cievents.ToolStart(turnIdx, toolID, inv.Name, inv.Args, toolCpSeq, toolBranch))
			} else {
				toolCpSeq = h.PrintToolInvocation(i, inv.Name, inv.Args)
			}
			h.SetCurrentToolCpSeq(toolCpSeq)
			inv.ToolCallID = toolID
			inv.CheckpointSeq = toolCpSeq
			prepared[i] = preparedToolCall{inv: inv, toolID: toolID, toolCpSeq: toolCpSeq}
		}

		execInvs := make([]tooling.Invocation, len(prepared))
		for i := range prepared {
			execInvs[i] = prepared[i].inv
		}
		toolStartedAt := time.Now()
		results := make([]toolbatch.Result, len(execInvs))
		if len(execInvs) > 1 && len(turn.ToolCalls) > 1 && toolbatch.CanRunConcurrently(execInvs) {
			// Multiple calls returned in one assistant turn are independent
			// native requests from the model. Start them together, then process
			// their results in model order so transcript/API ordering stays
			// stable. Legacy XML calls retain their historical sequential order.
			results = toolbatch.Execute(runCtx, execInvs, h.ExecTool)
		} else {
			for i := range execInvs {
				results[i].Value, results[i].Err = h.ExecTool(runCtx, execInvs[i])
			}
		}
		toolWallSecs := time.Since(toolStartedAt).Seconds()
		saveMainMessageChange(h, "toolWallTime", func(s *chatstore.Session) int {
			for i := len(s.Messages) - 1; i >= 0; i-- {
				if s.Messages[i].Role == "assistant" && s.Messages[i].CheckpointSeq == astSeq {
					s.Messages[i].ToolWallSecs += toolWallSecs
					return i
				}
			}
			return -1
		})
		if interruptedDuringGeneration(ctx, runCtx, nil, stopErr) {
			if err := appendSyntheticToolResults(h, astSeq, invs, toolIDs, 0); err != nil {
				return err
			}
			flushUsageStats()
			h.ShowGenerationStopped(out)
			return nil
		}

		for i := range prepared {
			inv := prepared[i].inv
			toolID := prepared[i].toolID
			toolCpSeq := prepared[i].toolCpSeq
			res, err := results[i].Value, results[i].Err
			if interruptedDuringGeneration(ctx, runCtx, err, stopErr) {
				if err2 := appendSyntheticToolResults(h, astSeq, invs, toolIDs, 0); err2 != nil {
					return err2
				}
				flushUsageStats()
				h.ShowGenerationStopped(out)
				return nil
			}
			if err != nil {
				logging.Log(logging.WARNING_LOG_LEVEL, "tool execution failed", logging.LogOptions{Params: map[string]any{"tool": inv.Name, "err": err.Error()}})
				res = map[string]any{"error": err.Error()}
			}
			if inv.Name == "switchMode" && err == nil {
				refreshInstructions = true
			}
			if inv.Name == "orchestrate" && !stopAfterToolBatch {
				if terminal, reason := compileRetryState.Observe(res); terminal {
					stopAfterToolBatch = true
					stopReason = reason
				} else if !hasOrchestrateCompileError(res) {
					compileRetryState.Reset()
				}
			}
			if err == nil && chatstore.IsCapabilityTool(inv.Name) {
				rawPayload := toolingResultJSON(res)
				mutateSessionMetadata(h, func(s *chatstore.Session) { s.Capabilities.Capture(inv.Name, rawPayload) })
			}
			res, toolImages := images.TakeToolAttachments(res)
			toolImages = mediaartifact.Capture(res, mediaRoot, toolImages)
			if !h.MachineMode() {
				seen := terminalmedia.WriteAttachments(runCtx, out, toolImages)
				terminalmedia.WriteResult(runCtx, out, res, mediaRoot, seen)
			}
			res = h.ApplyToolOutput(res, inv.Name, toolID)
			payload := toolingResultJSON(res)
			if h.MachineMode() {
				h.NoteCIToolResult(res)
				errMsg := ""
				if m, ok := res.(map[string]any); ok {
					if e, ok := m["error"].(string); ok {
						errMsg = e
					}
				}
				h.CIEmit(cievents.ToolResult(turnIdx, toolID, inv.Name, json.RawMessage(payload), errMsg))
			}
			var tm chatstore.Message
			if id := toolID; id != "" {
				tm = chatstore.Message{Role: "tool", ToolCallID: id, Content: payload}
			} else {
				tm = chatstore.Message{Role: "user", Content: "tool_result(" + payload + ")"}
			}
			tm.ToolImages = toolImages
			if len(toolImages) > 0 || len(mediaartifact.Find(res, mediaRoot)) > 0 {
				tm.MediaRoot = mediaRoot
			}
			saveMainMessageChange(h, "toolResult", func(s *chatstore.Session) int {
				checkpoint.StampMsg(&tm, s, toolCpSeq)
				s.Messages = append(s.Messages, tm)
				s.LastMessageAt = time.Now()
				return len(s.Messages) - 1
			})
		}
		if stopAfterToolBatch {
			flushUsageStats()
			if h.MachineMode() {
				return cievents.NewRunError(cievents.ExitTool, "tool_error", errors.New(stopReason))
			}
			commands.PrintSystemf(out, "orchestrate stopped: %s; correct the Go source and retry the request", stopReason)
			return nil
		}
	}
	return nil
}
