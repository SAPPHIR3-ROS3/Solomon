package agentruntime

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/cievents"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/filelocks"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/runs"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/runtime/replcomplete"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/atmention"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/chatstore"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/checkpoint"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/llm/images"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/memory"
)

const (
	progressLogLines = 40
	progressLogRunes = 4000
	progressIntro    = "[run-progress] State of your background runs at the time of the next user message. If the user asks how they are going, answer from this without calling activeRuns or runLogs, unless you need a detail that is missing here. The runs continue and each result is delivered to you when it ends.\n"
)

type runProgress struct {
	runs.Info
	LastOutput string `json:"lastOutput,omitempty"`
}

func (r *Runtime) PostUserMessage(requestID, content string) bool {
	return r.subagentCompletions.Post(runs.Message{Text: content, RequestID: requestID})
}

func (r *Runtime) WithdrawUserMessage(requestID string) bool {
	return r.subagentCompletions.Withdraw(requestID)
}

func (r *Runtime) EndTurnFor(requestID string) {
	r.subagentCompletions.EndTurn(requestID)
}

func (r *Runtime) TurnEnding() bool {
	return r.subagentCompletions.Ending()
}

func (r *Runtime) deliverPostedMessages(ctx context.Context, posted []runs.Message) error {
	var turn int
	r.mutateSession(func(s *chatstore.Session) {
		for i := len(s.Messages) - 1; i >= 0; i-- {
			if s.Messages[i].Role == "user" && !s.Messages[i].GUIHidden {
				turn = s.Messages[i].CheckpointSeq
				return
			}
		}
	})
	if err := r.saveTurnFileChanges(turn); err != nil {
		return err
	}
	progress := r.runProgress(r.agentIdentity(ctx))
	messages := make([]chatstore.Message, 0, len(posted))
	expanded := make([]string, len(posted))
	memories := make([][]memory.Note, len(posted))
	for i, message := range posted {
		expanded[i] = r.expandAtMentions(ctx, message.Text)
		memories[i] = r.relevantMemories(ctx, message.Text)
	}
	r.mutateSession(func(s *chatstore.Session) {
		if progress != "" {
			s.Messages = append(s.Messages, chatstore.Message{Role: "user", Content: progress, GUIHidden: true, CreatedAt: time.Now()})
		}
		for i, message := range posted {
			messages = append(messages, appendUserMessage(s, message.Text, expanded[i], message.RequestID, memories[i]))
		}
	})
	r.postedMessageSeq = messages[len(messages)-1].CheckpointSeq
	if err := r.persistSession(); err != nil {
		return err
	}
	for _, message := range messages {
		r.ciEmit(cievents.UserMessage(message.RequestID, message.Content, message.CreatedAt, message.CheckpointSeq, message.CheckpointBranchKey))
	}
	return nil
}

func (r *Runtime) runProgress(agent filelocks.Agent) string {
	var active []runProgress
	for _, run := range runs.Default.List(r.ProjHex, r.runsChat(), agent) {
		info := run.Info()
		if info.Status != runs.StatusRunning {
			continue
		}
		state := runProgress{Info: info}
		if lines, err := run.Log.Tail("", progressLogLines, false, ""); err == nil {
			output := []rune(lines.Text)
			state.LastOutput = string(output[max(0, len(output)-progressLogRunes):])
		}
		active = append(active, state)
	}
	if len(active) == 0 {
		return ""
	}
	data, err := json.Marshal(active)
	if err != nil {
		return ""
	}
	return progressIntro + string(data)
}

func (r *Runtime) expandAtMentions(ctx context.Context, line string) string {
	if !strings.Contains(line, "@") {
		return ""
	}
	entries, err := replcomplete.AtIndexEntries(ctx, replcomplete.ReplCompleteEnv{ProjRoot: r.ProjRoot})
	if err != nil {
		return ""
	}
	expanded, err := atmention.ExpandLine(ctx, line, r.ProjRoot, entries)
	if err != nil {
		return ""
	}
	return expanded
}

func appendUserMessage(s *chatstore.Session, line, apiContent, requestID string, memories []memory.Note) chatstore.Message {
	line = images.CanonicalizeUserLineForStorage(line, s.ImageFiles)
	if strings.TrimSpace(apiContent) != "" {
		apiContent = images.CanonicalizeUserLineForStorage(apiContent, s.ImageFiles)
	}
	apiContent = atmention.ExpandTerminalClips(line, apiContent, s.TerminalClips)
	apiContent = atmention.ExpandAttachments(line, apiContent, s.FileAttachments)
	seq := checkpoint.Bump(s)
	message := chatstore.Message{CreatedAt: time.Now(), Role: "user", Content: line, APIContent: apiContent, RequestID: requestID, Memories: s.UnseenMemories(memories)}
	checkpoint.StampMsg(&message, s, seq)
	s.Messages = append(s.Messages, message)
	s.Capabilities.CaptureUser(message)
	chatstore.RepairSessionMalformedImages(s)
	s.LastMessageAt = time.Now()
	s.LastUserMessageAt = time.Now()
	return message
}
