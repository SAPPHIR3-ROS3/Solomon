package tooling

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/termcolor"
)

func FormatToolResultDisplayLines(toolName string, payload string) []string {
	toolName = strings.TrimSpace(toolName)
	label := toolName
	if label == "" {
		label = "tool"
	}
	payload = strings.TrimSpace(payload)
	if payload == "" {
		return nil
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal([]byte(payload), &m); err != nil {
		return []string{termcolor.WrapThinking(truncateDisplayRunes(payload, 200))}
	}
	if toolResultDisplaySuppressed(toolName, m) {
		return nil
	}
	if body := formatToolResultBody(toolName, m); body != "" {
		return []string{termcolor.ToolHeaderLine(label, body)}
	}
	return []string{termcolor.WrapThinking(compactToolResultJSON(m, 200))}
}

func formatToolResultBody(toolName string, m map[string]json.RawMessage) string {
	if errMsg := jsonDisplayString(m["error"]); errMsg != "" {
		return "error: " + errMsg
	}
	switch toolName {
	case "readFile":
		path := jsonDisplayString(m["path"])
		if path == "" {
			path = "file"
		}
		body := "→ " + path
		if n, ok := jsonDisplayInt(m["total_lines"]); ok && n > 0 {
			body += fmt.Sprintf(" (%d lines)", n)
		}
		return body
	case "shell":
		exit := 0
		if n, ok := jsonDisplayInt(m["exit"]); ok {
			exit = n
		}
		body := fmt.Sprintf("→ exit %d", exit)
		if out := strings.TrimSpace(jsonDisplayString(m["output"])); out != "" {
			body += " • " + firstDisplayLine(out, 120)
		}
		return body
	case "editFile", "editPlan":
		if ok := jsonDisplayBool(m["ok"]); !ok {
			if r := jsonDisplayString(m["reason"]); r != "" {
				return "→ " + r
			}
			return "→ failed"
		}
		return ""
	case "createPlan", "buildPlan", "addTodo", "checkTodo", "removeTodo", "checkPlan", "deletePlan", "todoList":
		if body := formatPlanToolResultBody(toolName, m); body != "" {
			return body
		}
		if toolName == "editPlan" {
			return ""
		}
		return formatGenericToolResultBody(m)
	case "find":
		if n, ok := jsonDisplayInt(m["count"]); ok {
			return fmt.Sprintf("→ %d matches", n)
		}
		return "→ done"
	case "languageServer":
		n, ok := jsonDisplayInt(m["count"])
		if !ok {
			return "→ done"
		}
		body := fmt.Sprintf("→ %d results", n)
		if jsonDisplayBool(m["applied"]) {
			body += " • applied"
		}
		if jsonDisplayBool(m["approximate"]) {
			body += " • approximate"
		}
		if jsonDisplayBool(m["incomplete"]) {
			body += " • incomplete"
		}
		return body
	case "ssh":
		if n, ok := jsonDisplayInt(m["exit"]); ok && n != 0 {
			return fmt.Sprintf("→ exit %d", n)
		}
		return "→ done"
	case "virtualization":
		if n, ok := jsonDisplayInt(m["count"]); ok {
			return fmt.Sprintf("→ %d results", n)
		}
		if n, ok := jsonDisplayInt(m["exit"]); ok && n != 0 {
			return fmt.Sprintf("→ exit %d", n)
		}
		return "→ done"
	case "listDir":
		if n, ok := jsonDisplayInt(m["count"]); ok {
			return fmt.Sprintf("→ %d entries", n)
		}
		return "→ done"
	case "tree":
		if jsonDisplayBool(m["truncated"]) {
			return "→ truncated"
		}
		if n, ok := jsonDisplayInt(m["entries"]); ok {
			return fmt.Sprintf("→ %d nodes", n)
		}
		return "→ done"
	case "orchestrate":
		if jsonDisplayBool(m["truncated"]) {
			if p := jsonDisplayString(m["spill_path"]); p != "" {
				body := "→ truncated"
				if n, ok := jsonDisplayInt(m["tool_calls"]); ok {
					body += fmt.Sprintf(" (%d sdk calls)", n)
				}
				body += " • " + p
				return body
			}
		}
		if out := strings.TrimSpace(jsonDisplayString(m["output"])); out != "" {
			return "→ " + firstDisplayLine(out, 160)
		}
		if errMsg := jsonDisplayString(m["compile_error"]); errMsg != "" {
			return "→ compile error"
		}
		if errMsg := jsonDisplayString(m["error"]); errMsg != "" {
			return "→ " + firstDisplayLine(errMsg, 120)
		}
		if ok := jsonDisplayBool(m["ok"]); ok {
			if n, ok := jsonDisplayInt(m["tool_calls"]); ok {
				return fmt.Sprintf("→ ok (%d sdk calls)", n)
			}
			return "→ ok"
		}
		return ""
	case "deepResearch":
		if body := formatResearchToolResultBody(m); body != "" {
			return body
		}
		return formatGenericToolResultBody(m)
	case "researchStatus":
		if body := formatResearchStatusResultBody(m); body != "" {
			return body
		}
		return formatGenericToolResultBody(m)
	case "listSubAgents":
		if table := jsonDisplayString(m["table"]); table != "" {
			return table
		}
		if errMsg := jsonDisplayString(m["error"]); errMsg != "" {
			return "→ " + errMsg
		}
		if n, ok := jsonDisplayInt(m["count"]); ok {
			return fmt.Sprintf("→ %d subagents", n)
		}
		return formatGenericToolResultBody(m)
	default:
		return formatGenericToolResultBody(m)
	}
}

func toolResultDisplaySuppressed(toolName string, m map[string]json.RawMessage) bool {
	if jsonDisplayString(m["error"]) != "" {
		return false
	}
	rawOK, hasOK := m["ok"]
	if hasOK && len(rawOK) > 0 && !jsonDisplayBool(rawOK) {
		return false
	}
	switch toolName {
	case "editFile", "editPlan", "addTodo", "checkTodo", "removeTodo", "createPlan", "buildPlan", "checkPlan", "deletePlan":
		return hasOK && len(rawOK) > 0 && jsonDisplayBool(rawOK)
	default:
		return false
	}
}

func formatGenericToolResultBody(m map[string]json.RawMessage) string {
	rawOK, hasOK := m["ok"]
	if !hasOK || len(rawOK) == 0 {
		return ""
	}
	if !jsonDisplayBool(rawOK) {
		if r := jsonDisplayString(m["reason"]); r != "" {
			return "→ " + r
		}
		return "→ failed"
	}
	if a := jsonDisplayString(m["action"]); a != "" {
		return "→ " + a
	}
	return "→ ok"
}

func compactToolResultJSON(m map[string]json.RawMessage, maxRunes int) string {
	omit := map[string]bool{"content": true, "output": true}
	trimmed := make(map[string]json.RawMessage, len(m))
	for k, v := range m {
		if omit[k] {
			continue
		}
		trimmed[k] = v
	}
	if len(trimmed) == 0 {
		return "→ (large result omitted)"
	}
	b, err := json.Marshal(trimmed)
	if err != nil {
		return "→ (result)"
	}
	return "→ " + truncateDisplayRunes(string(b), maxRunes)
}

func jsonDisplayInt(raw json.RawMessage) (int, bool) {
	if len(raw) == 0 {
		return 0, false
	}
	var n int
	if json.Unmarshal(raw, &n) == nil {
		return n, true
	}
	return 0, false
}

func firstDisplayLine(s string, maxRunes int) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[:i]
	}
	return truncateDisplayRunes(strings.TrimSpace(s), maxRunes)
}

func truncateDisplayRunes(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max]) + "…"
}
