package commands

import (
	"fmt"
	"io"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/filedigest"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/chatstore"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/llm"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/logging"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/memory/capture"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/prompt"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/termcolor"
)

func Threshold(d Deps, parts []string) error {
	if len(parts) < 2 {
		PrintSystemf(d.Out, "compaction_threshold_tokens=%d (auto /summarize before the next request when the prompt token count or context estimate reaches the effective threshold, or 85%% of it when you send a new message)", d.CompactionThresholdTokens())
		return nil
	}
	n, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil {
		return err
	}
	if n < config.MinCompactionThresholdTokens {
		return fmt.Errorf("threshold must be >= %d", config.MinCompactionThresholdTokens)
	}
	d.SetCompactionThresholdTokens(n)
	PrintSystemf(d.Out, "compaction_threshold_tokens=%d", n)
	return nil
}

func FormatChatTranscript(msgs []chatstore.Message) string {
	var b strings.Builder
	for _, m := range msgs {
		switch m.Role {
		case "user":
			fmt.Fprintf(&b, "User:\n%s\n\n", m.Content)
		case "assistant":
			if chatstore.IsCompactionSummary(m) {
				if text := chatstore.ConversationSummaryText(m.Content); text != "" {
					fmt.Fprintf(&b, "Assistant:\n%s\n\n", text)
				}
				continue
			}
			_, cshow := chatstore.AssistantDisplayParts(m)
			if cshow != "" {
				fmt.Fprintf(&b, "Assistant:\n%s\n\n", cshow)
			}
			if len(m.ToolCalls) > 0 {
				for _, tc := range m.ToolCalls {
					fmt.Fprintf(&b, "  [tool_call %s] %s(%s)\n", tc.ID, tc.Name, tc.Arguments)
				}
				fmt.Fprintf(&b, "\n")
			}
		case "tool":
			fmt.Fprintf(&b, "Tool[%s]:\n%s\n\n", m.ToolCallID, summaryToolContent(m))
		default:
			fmt.Fprintf(&b, "%s:\n%s\n\n", m.Role, m.Content)
		}
	}
	return b.String()
}

// maxSummaryToolRunes bounds one tool result in the summary transcript.
const maxSummaryToolRunes = 48000

// summaryToolContent is what the model saw of a tool result, without the
// nested orchestrate records (which can reach megabytes), and with any single
// result bounded so one oversized output cannot make compaction itself fail.
func summaryToolContent(message chatstore.Message) string {
	content := chatstore.ModelToolText(message)
	runes := []rune(content)
	if len(runes) <= maxSummaryToolRunes {
		return content
	}
	half := maxSummaryToolRunes / 2
	return string(runes[:half]) + fmt.Sprintf("\n…[%d characters omitted]…\n", len(runes)-maxSummaryToolRunes) + string(runes[len(runes)-half:])
}

func summarizePromptFromTemplate(transcript string, language string, disableThinking bool) (string, string) {
	d := prompt.SummarizeData{Transcript: transcript, Language: language, DisableThinking: disableThinking}
	sys, err := prompt.RenderSummarizeSystem(d)
	if err != nil {
		sys = prompt.SystemWithNoThink(disableThinking, prompt.SummarizeSystemFallback(language))
	}
	user, err := prompt.RenderSummarize(d)
	if err != nil {
		return sys, transcript
	}
	return sys, user
}

func CompactSummaryBody(sep, summaryLLM, retainedBlock string) string {
	summaryLLM = strings.TrimSpace(summaryLLM)
	retainedBlock = strings.TrimSpace(retainedBlock)
	var b strings.Builder
	fmt.Fprintf(&b, "%s\n%s\n%s\n\n%s", sep, "[Conversation summary]", sep, summaryLLM)
	if retainedBlock != "" {
		fmt.Fprintf(&b, "\n\n%s\n%s\n%s\n\n%s", sep, "[Retained messages]", sep, retainedBlock)
		fmt.Fprintf(&b, "\n%s", sep)
	} else {
		fmt.Fprintf(&b, "\n%s", sep)
	}
	return chatstore.NormalizeSummaryWhitespace(b.String())
}

// RenderCompactSummaryBody applies terminal color to a plain-text summary body
// for display only. The returned string must never be persisted.
func RenderCompactSummaryBody(body string) string {
	if body == "" {
		return ""
	}
	lines := strings.Split(body, "\n")
	for i, line := range lines {
		lines[i] = termcolor.WrapContext(line)
	}
	return strings.Join(lines, "\n")
}

func SummarizeProgressLine(dots int) string {
	return "Summarizing" + strings.Repeat(".", dots)
}

type summarizeProgress struct {
	out     io.Writer
	done    chan struct{}
	stopped chan struct{}
}

type SummarizeProgress struct {
	p *summarizeProgress
}

func NewSummarizeProgress(out io.Writer) *SummarizeProgress {
	p := &summarizeProgress{out: out, done: make(chan struct{}), stopped: make(chan struct{})}
	fmt.Fprint(p.out, SummarizeProgressLine(0))
	go p.run()
	return &SummarizeProgress{p: p}
}

func (s *SummarizeProgress) Stop() {
	s.p.stop()
}

func (p *summarizeProgress) run() {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	defer close(p.stopped)
	dots := 0
	for {
		select {
		case <-p.done:
			fmt.Fprintf(p.out, "\r%s\n", SummarizeProgressLine(dots))
			return
		case <-ticker.C:
			dots++
			fmt.Fprintf(p.out, "\r%s", SummarizeProgressLine(dots))
		}
	}
}

func (p *summarizeProgress) stop() {
	close(p.done)
	<-p.stopped
}

func SummarizeBody(d Deps) (string, error) {
	var msgs []chatstore.Message
	var snapshot chatstore.Session
	if d.MutateSession != nil {
		d.MutateSession(func(sess *chatstore.Session) {
			if sess != nil {
				snapshot = *sess
				msgs = append([]chatstore.Message(nil), sess.Messages...)
			}
		})
	} else if sess := d.Session(); sess != nil {
		snapshot = *sess
		msgs = append([]chatstore.Message(nil), sess.Messages...)
	}
	snapshot.Messages = msgs
	retained := RetainedMessages(msgs)
	msgs = chatstore.SummaryMessages(msgs)
	if len(msgs) == 0 {
		return "", fmt.Errorf("no messages to summarize")
	}
	if d.Backend == nil {
		return "", fmt.Errorf("LLM backend not configured")
	}
	progress := NewSummarizeProgress(d.Out)
	transcript := FormatChatTranscript(msgs)
	sys, userPrompt := summarizePromptFromTemplate(transcript, d.Cfg.EffectiveResponseLanguage(), d.Cfg.ReasoningEffortIsNone())
	const sep = "================================================================================"
	ask := func(request string) (string, llm.UsageStats, error) {
		return d.Backend.StreamText(d.Ctx, llm.SimpleCompletionRequest{
			Cfg:                   d.Cfg,
			Model:                 d.Model(),
			System:                sys,
			User:                  userPrompt + request,
			ForceDisableReasoning: false,
		}, io.Discard, llm.StreamOpts{})
	}
	var memories *capture.Compaction
	if d.GetEphemeralSession == nil || !d.GetEphemeralSession() {
		memories = capture.BeforeSummary(d.Ctx, d.Cfg.MemoryCapture(), d.ProjHex, filepath.Base(d.ProjRoot), &snapshot)
	}
	request := memories.Request()
	if d.ReadTextFile != nil && filedigest.Useful(msgs) {
		request += filedigest.Request
	}
	answer, usage, err := ask(request)
	summary, files := filedigest.Take(answer)
	if err == nil {
		summary = memories.Take(d.Ctx, summary)
	}
	if err == nil && summary == "" && strings.TrimSpace(answer) != "" {
		if d.NoteUsage != nil {
			d.NoteUsage(usage)
		}
		summary, usage, err = ask("")
	}
	progress.Stop()
	if err != nil {
		logging.Log(logging.ERROR_LOG_LEVEL, "/summarize StreamText failed", logging.LogOptions{Params: map[string]any{"err": err.Error()}})
		return "", err
	}
	if d.NoteUsage != nil {
		d.NoteUsage(usage)
	}
	if d.Cfg.UsageStatsEnabled() {
		ms := []chatstore.Message{{Role: "user", Content: transcript}}
		ctxTok, usrTok, ctxEst := llm.UsagePromptParts(sys, ms, usage.PromptTokens, usage.CachedPromptTokens)
		fmt.Fprintln(d.Out, termcolor.UsageTokensLine(ctxTok, usrTok, usage.ReasoningTokens, usage.ResponseTokens, usage.TotalTokens, usage.CachedPromptTokens, usage.CacheCreationPromptTokens, usage.OutputTPS, usage.TTFTSecs, usage.PromptTPS, ctxEst, usage.TurnWallSecs))
	}
	summary = strings.TrimSpace(summary)
	if summary == "" {
		logging.Log(logging.WARNING_LOG_LEVEL, "/summarize empty summary from model")
		return "", fmt.Errorf("empty summary from model")
	}
	if files != "" && d.ReadTextFile != nil {
		var threshold int64
		if d.CompactionThresholdTokens != nil {
			threshold = d.CompactionThresholdTokens()
		}
		summary = strings.TrimSpace(summary + "\n\n" + filedigest.Render(files, threshold, d.ReadTextFile))
	}
	body := CompactSummaryBody(sep, summary, FormatRetainedMessages(chatstore.SummaryMessages(retained)))
	return chatstore.ScrubCompactSummaryContent(body), nil
}

func Summarize(d Deps) error {
	body, err := SummarizeBody(d)
	if err != nil {
		return err
	}
	if d.MutateSession == nil {
		return fmt.Errorf("no active session")
	}
	d.MutateSession(func(sess *chatstore.Session) {
		chatstore.ApplyCompaction(sess, body, time.Now())
	})
	if d.PersistSession == nil {
		return fmt.Errorf("no active session")
	}
	if err := d.PersistSession(); err != nil {
		logging.Log(logging.ERROR_LOG_LEVEL, "/summarize persist compacted session failed", logging.LogOptions{Params: map[string]any{"err": err.Error()}})
		return err
	}
	fmt.Fprint(d.Out, "\033[2J\033[H")
	fmt.Fprintln(d.Out, RenderCompactSummaryBody(body))
	PrintSystem(d.Out, "History compacted: summary saved; previous messages have been replaced.")
	return nil
}
