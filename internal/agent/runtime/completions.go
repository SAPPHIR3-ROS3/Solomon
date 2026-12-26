package agentruntime

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/cievents"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/filelocks"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/runs"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/chatstore"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/llm/images"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/mediaartifact"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/tooling"
)

const runStopTimeout = 15 * time.Second

type inboxKey struct{}

func (r *Runtime) inbox(ctx context.Context) *runs.Inbox {
	if inbox, ok := ctx.Value(inboxKey{}).(*runs.Inbox); ok {
		return inbox
	}
	return &r.subagentCompletions
}

func (r *Runtime) runsChat() string {
	if r.RunsChat != "" {
		return r.RunsChat
	}
	return r.currentSessionID()
}

func (r *Runtime) finishSubagent(cfg NestedRunConfig, result NestedRunResult, err error) {
	task := strings.TrimSpace(cfg.Task)
	status := strings.TrimSpace(result.Status)
	if status == "" {
		status = "failed"
	}
	message := fmt.Sprintf("[subagent-completed] Subagent task %q finished with status %s. Subchat: %s.", task, status, result.SubchatID)
	if err != nil {
		message += "\nError: " + err.Error()
	}
	if output := strings.TrimSpace(result.Output); output != "" {
		text := []rune(output)
		if len(text) > 16000 {
			text = text[len(text)-16000:]
		}
		message += "\nResult:\n" + string(text)
	}
	r.subagentCompletions.Finish(runs.Message{Text: message})
}

func (r *Runtime) DeliverSubagentCompletions(ctx context.Context, wait bool) (bool, error) {
	messages, err := r.takeCompletions(ctx, r.agentIdentity(ctx), wait)
	if err != nil || len(messages) == 0 {
		return false, err
	}
	history, capabilities := r.visibleContext()
	delivered := make([]completion, 0, len(messages))
	var posted []runs.Message
	for _, message := range messages {
		if message.RequestID != "" {
			posted = append(posted, message)
			continue
		}
		done := r.completionMessage(message, history, capabilities)
		if r.machineMode() && done.toolCallID != "" {
			r.ciEmit(cievents.ToolResult(r.ciTurn, done.toolCallID, "orchestrate", done.payload, ""))
		}
		delivered = append(delivered, done)
	}
	r.mutateSession(func(s *chatstore.Session) {
		if s == nil {
			return
		}
		for _, done := range delivered {
			done.updateToolResult(s.Messages)
			s.Messages = append(s.Messages, done.message)
		}
	})
	if len(posted) > 0 {
		return true, r.deliverPostedMessages(ctx, posted)
	}
	return true, r.persistSession()
}

func (r *Runtime) takeCompletions(ctx context.Context, agent filelocks.Agent, wait bool) ([]runs.Message, error) {
	ended := r.endedShells(agent)
	messages, err := r.inbox(ctx).Take(ctx, wait && len(ended) == 0)
	if err != nil {
		return nil, err
	}
	return append(ended, messages...), nil
}

func (r *Runtime) endedShells(agent filelocks.Agent) []runs.Message {
	chat := r.runsChat()
	ended := runs.Default.TakeEndedShells(r.ProjHex, chat, agent)
	if len(agent.Ancestors) == 0 && chat != "" && r.lostShellsChat != chat {
		r.lostShellsChat = chat
		ended = append(ended, runs.TakeLostShells(r.ProjHex, chat)...)
	}
	var messages []runs.Message
	for _, info := range ended {
		text := fmt.Sprintf("[run-ended] Background shell %s (%s) is no longer running: %s.", info.RunID, info.Intent, info.Status)
		if info.ExitCode != nil {
			text += fmt.Sprintf(" Exit code %d.", *info.ExitCode)
		}
		if info.Reason != "" {
			text += " Reason: " + info.Reason + "."
		}
		if len(info.Ports) > 0 {
			text += fmt.Sprintf(" Its ports are closed: %v.", info.Ports)
		}
		messages = append(messages, runs.Message{Text: text + " runLogs still shows its output."})
	}
	return messages
}

type completion struct {
	message    chatstore.Message
	toolCallID string
	payload    json.RawMessage
}

func (r *Runtime) completionMessage(message runs.Message, history []chatstore.Message, capabilities chatstore.CapabilityRegistry) completion {
	done := completion{message: chatstore.Message{Role: "user", Content: message.Text, GUIHidden: true, CreatedAt: time.Now()}, toolCallID: message.ToolCallID}
	if message.Result == nil {
		return done
	}
	result, attachments := images.TakeToolAttachments(message.Result)
	done.message.ToolImages = mediaartifact.Capture(result, r.ProjRoot, attachments)
	visible, compressed := r.applyToolOutput(result, tooling.Invocation{Name: "orchestrate", ToolCallID: message.ToolCallID}, history, capabilities)
	payload, err := json.Marshal(visible)
	if err != nil {
		payload = []byte(`{"error":"marshal"}`)
	}
	done.payload = payload
	if compressed == "" {
		compressed = chatstore.ModelToolContent(string(payload))
	}
	done.message.Content += "\nResult:\n" + compressed
	return done
}

func (c completion) updateToolResult(messages []chatstore.Message) {
	if c.toolCallID == "" || len(c.payload) == 0 {
		return
	}
	for i := len(messages) - 1; i >= 0; i-- {
		if messages[i].Role != "tool" || messages[i].ToolCallID != c.toolCallID {
			continue
		}
		messages[i].APIContent = chatstore.ModelToolText(messages[i])
		messages[i].Content = string(c.payload)
		for _, attachment := range c.message.ToolImages {
			attachment.PresentationOnly = true
			messages[i].ToolImages = append(messages[i].ToolImages, attachment)
		}
		return
	}
}

func (r *Runtime) closeRuns() error {
	r.dropProcessWatch()
	if r.KeepRuns {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), runStopTimeout)
	defer cancel()
	if r.RL != nil {
		return runs.Default.Close(ctx)
	}
	return runs.Default.StopChat(ctx, r.ProjHex, r.runsChat())
}

func (r *Runtime) stopOwnRuns(agent filelocks.Agent) {
	ctx, cancel := context.WithTimeout(context.Background(), runStopTimeout)
	defer cancel()
	_ = runs.Default.StopOwned(ctx, agent, runs.Orchestrate)
}
