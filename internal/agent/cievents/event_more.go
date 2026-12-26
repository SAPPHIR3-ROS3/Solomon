package cievents

import (
	"encoding/json"
	"strings"
	"time"
)

func ToolResult(turn int, id, name string, result json.RawMessage, errMsg string) Event {
	e := baseEvent(TypeToolResult)
	e["turn"] = turn
	e["id"] = id
	e["name"] = name
	var res any
	if len(result) > 0 {
		_ = json.Unmarshal(result, &res)
	}
	if res == nil {
		res = map[string]any{}
	}
	e["result"] = res
	if errMsg != "" {
		e["error"] = errMsg
	}
	return e
}

func SubagentStart(id, subchatID, status string) Event {
	e := baseEvent(TypeSubagentStart)
	e["id"] = id
	e["subchatId"] = subchatID
	if strings.TrimSpace(status) != "" {
		e["status"] = status
	}
	return e
}

func UserMessage(requestID, content string, createdAt time.Time, checkpointSeq int, checkpointBranch string) Event {
	e := baseEvent(TypeUserMessage)
	e["user"] = map[string]any{
		"role": "user", "id": "stream-user-" + requestID, "requestId": requestID, "content": content,
		"createdAt": createdAt.Format(time.RFC3339Nano), "checkpointSeq": checkpointSeq, "checkpointBranch": checkpointBranch,
	}
	return e
}

func ErrorEvent(code int, message string, detail ...string) Event {
	e := baseEvent(TypeError)
	e["code"] = code
	e["message"] = message
	if len(detail) > 0 {
		if value := strings.TrimSpace(detail[0]); value != "" && value != message {
			e["detail"] = value
		}
	}
	return e
}

func RunEnd(exitCode int, exitReason, finalContent string, usage any) Event {
	e := baseEvent(TypeRunEnd)
	e["exit_code"] = exitCode
	e["exit_reason"] = exitReason
	if finalContent != "" {
		e["final_content"] = finalContent
	}
	if usage != nil {
		e["usage"] = usage
	}
	return e
}
