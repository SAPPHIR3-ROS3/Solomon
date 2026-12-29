package cievents

import (
	"encoding/json"
	"time"
)

const SchemaVersion = 1

const (
	TypeRunStart         = "run_start"
	TypeAssistantStart   = "assistant_start"
	TypeAssistantDelta   = "assistant_delta"
	TypeAssistantRetry   = "assistant_retry"
	TypeAssistantQueued  = "assistant_queued"
	TypeAssistantEnd     = "assistant_end"
	TypeToolStart        = "tool_start"
	TypeSubagentStart    = "subagent_start"
	TypeToolResult       = "tool_result"
	TypeError            = "error"
	TypeRunEnd           = "run_end"
	TypeContextCompacted = "context_compacted"
	TypeUserMessage      = "user_message"
)

const (
	ChannelContent   = "content"
	ChannelReasoning = "reasoning"
)

type Event map[string]any

func baseEvent(typ string) Event {
	return Event{
		"v":    SchemaVersion,
		"type": typ,
		"ts":   time.Now().UTC().Format(time.RFC3339Nano),
	}
}

func RunStart(prompt, model, provider, projHex string, ephemeral bool) Event {
	e := baseEvent(TypeRunStart)
	e["prompt"] = prompt
	e["model"] = model
	e["provider"] = provider
	e["proj_hex"] = projHex
	e["ephemeral"] = ephemeral
	return e
}

func ContextCompacted(projectID, chatID string) Event {
	e := baseEvent(TypeContextCompacted)
	e["project_id"] = projectID
	e["chat_id"] = chatID
	return e
}

func AssistantStart(turn, checkpointSeq int) Event {
	e := baseEvent(TypeAssistantStart)
	e["turn"] = turn
	e["checkpoint_seq"] = checkpointSeq
	return e
}

func AssistantDelta(turn int, channel, delta string) Event {
	e := baseEvent(TypeAssistantDelta)
	e["turn"] = turn
	e["channel"] = channel
	e["delta"] = delta
	return e
}

// AssistantRetry reports that the answer of turn starts again from nothing:
// consumers must discard the deltas received so far.
func AssistantRetry(turn, attempt, max int, offline bool, wait time.Duration, message, reason string) Event {
	e := baseEvent(TypeAssistantRetry)
	e["turn"] = turn
	e["attempt"] = attempt
	e["max_attempts"] = max
	e["offline"] = offline
	e["wait_ms"] = wait.Milliseconds()
	e["message"] = message
	e["reason"] = reason
	return e
}

func AssistantQueued(turn, position int, reasons []string, message string) Event {
	e := baseEvent(TypeAssistantQueued)
	e["turn"] = turn
	e["position"] = position
	e["reasons"] = reasons
	e["message"] = message
	return e
}

func AssistantEnd(turn int, content, reasoning string, toolCalls []map[string]any) Event {
	e := baseEvent(TypeAssistantEnd)
	e["turn"] = turn
	e["content"] = content
	if reasoning != "" {
		e["reasoning"] = reasoning
	}
	if len(toolCalls) > 0 {
		e["tool_calls"] = toolCalls
	}
	return e
}

func ToolStart(turn int, id, name string, arguments json.RawMessage, checkpointSeq int, checkpointBranch string) Event {
	e := baseEvent(TypeToolStart)
	e["turn"] = turn
	e["id"] = id
	e["name"] = name
	e["checkpoint_seq"] = checkpointSeq
	if checkpointBranch != "" {
		e["checkpoint_branch"] = checkpointBranch
	}
	var args any
	if len(arguments) > 0 {
		_ = json.Unmarshal(arguments, &args)
	}
	if args == nil {
		args = map[string]any{}
	}
	e["arguments"] = args
	return e
}
