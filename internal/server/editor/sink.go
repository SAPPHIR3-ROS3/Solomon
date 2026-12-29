package editor

import (
	"encoding/json"
	"fmt"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/acp"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/cievents"
)

type sink struct {
	emit      func(acp.Update)
	content   bool
	reasoning bool
	plan      func()
}

func (s *sink) StreamMode() bool                                                { return true }
func (s *sink) Events() []cievents.Event                                        { return nil }
func (s *sink) FlushReport(cievents.ReportMeta, int, string, string, any) error { return nil }
func (s *sink) Emit(e cievents.Event) {
	switch e["type"] {
	case cievents.TypeAssistantStart:
		s.content = false
		s.reasoning = false
	case cievents.TypeAssistantEnd:
		for _, item := range []struct {
			key, kind string
			sent      bool
		}{{"content", "agent_message_chunk", s.content}, {"reasoning", "agent_thought_chunk", s.reasoning}} {
			if text, ok := e[item.key].(string); ok && text != "" && !item.sent {
				s.emit(acp.Update{"sessionUpdate": item.kind, "content": map[string]any{"type": "text", "text": text}})
			}
		}
	case cievents.TypeAssistantDelta:
		if e["channel"] == cievents.ChannelReasoning {
			s.reasoning = true
		} else {
			s.content = true
		}
		kind := "agent_message_chunk"
		if e["channel"] == cievents.ChannelReasoning {
			kind = "agent_thought_chunk"
		}
		s.emit(acp.Update{"sessionUpdate": kind, "content": map[string]any{"type": "text", "text": e["delta"]}})
	case cievents.TypeAssistantQueued:
		if position, _ := e["position"].(int); position > 0 {
			s.emit(acp.Update{"sessionUpdate": "agent_thought_chunk", "content": map[string]any{"type": "text", "text": fmt.Sprintf("%v\n\n", e["message"])}})
		}
	case cievents.TypeAssistantRetry:
		if s.content {
			s.emit(acp.Update{"sessionUpdate": "agent_message_chunk", "content": map[string]any{"type": "text", "text": "\n\n*Connection interrupted, the answer starts again.*\n\n"}})
		}
		s.content = false
		s.reasoning = false
	case cievents.TypeToolStart:
		s.emit(acp.Update{"sessionUpdate": "tool_call", "toolCallId": e["id"], "title": e["name"], "name": e["name"], "kind": "other", "status": "in_progress", "rawInput": e["arguments"]})
	case cievents.TypeToolResult:
		status := "completed"
		if e["error"] != nil {
			status = "failed"
		}
		output, _ := json.Marshal(e["result"])
		s.emit(acp.Update{"sessionUpdate": "tool_call_update", "toolCallId": e["id"], "status": status, "rawOutput": e["result"], "content": []any{map[string]any{"type": "content", "content": map[string]any{"type": "text", "text": string(output)}}}})
		s.plan()
	}
}
