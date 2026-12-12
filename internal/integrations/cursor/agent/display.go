package agent

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/termcolor"
)

type cursorNativeToolEvent struct {
	CallID      string          `json:"callId"`
	Name        string          `json:"name"`
	Status      string          `json:"status"`
	Args        json.RawMessage `json:"args"`
	Result      json.RawMessage `json:"result"`
	Error       string          `json:"error"`
	DisplayLine string          `json:"displayLine"`
}

func PrintNativeToolEvent(out io.Writer, rawJSON string) bool {
	if out == nil || strings.TrimSpace(rawJSON) == "" {
		return false
	}
	var ev cursorNativeToolEvent
	if err := json.Unmarshal([]byte(rawJSON), &ev); err != nil {
		return false
	}
	name := strings.TrimSpace(ev.Name)
	if name == "" {
		name = "tool"
	}
	label := name + " (cursor)"
	display := strings.TrimSpace(ev.DisplayLine)
	switch strings.TrimSpace(ev.Status) {
	case "running":
		body := display
		if body == "" {
			body = cursorNativeArgsPreview(ev.Args)
		}
		if body != "" {
			fmt.Fprintln(out, termcolor.ToolHeaderLine(label, body))
		} else {
			fmt.Fprintln(out, termcolor.ToolHeaderLine(label, "…"))
		}
	case "completed":
		body := display
		if body == "" {
			body = cursorNativeResultPreview(ev.Result)
		}
		if body != "" {
			fmt.Fprintln(out, termcolor.ToolHeaderLine(label, body))
		} else {
			fmt.Fprintln(out, termcolor.ToolHeaderLine(label, "done"))
		}
	case "error":
		msg := display
		if msg == "" {
			msg = strings.TrimSpace(ev.Error)
		}
		if msg == "" {
			msg = "failed"
		}
		fmt.Fprintln(out, termcolor.WrapRed("cursor tool "+name+": "+msg))
	default:
		body := display
		if body == "" {
			body = cursorNativeArgsPreview(ev.Args)
		}
		if body != "" {
			fmt.Fprintln(out, termcolor.ToolHeaderLine(label, body))
		}
	}
	return true
}

func cursorNativeArgsPreview(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(raw, &m); err != nil {
		return truncateCursorPreview(string(raw), 160)
	}
	for _, key := range []string{"path", "command", "query", "pattern", "url", "task", "prompt", "description"} {
		if v, ok := m[key]; ok {
			if s := cursorJSONString(v); s != "" {
				return s
			}
		}
	}
	b, err := json.Marshal(m)
	if err != nil {
		return ""
	}
	return truncateCursorPreview(string(b), 160)
}

func cursorNativeResultPreview(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(raw, &m); err != nil {
		return truncateCursorPreview(string(raw), 200)
	}
	for _, key := range []string{"output", "content", "text", "message", "stdout", "stderr"} {
		if v, ok := m[key]; ok {
			if s := cursorJSONString(v); s != "" {
				return truncateCursorPreview(s, 200)
			}
		}
	}
	b, err := json.Marshal(m)
	if err != nil {
		return ""
	}
	return truncateCursorPreview(string(b), 200)
}

func cursorJSONString(raw json.RawMessage) string {
	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		return ""
	}
	return strings.TrimSpace(s)
}

func truncateCursorPreview(s string, max int) string {
	s = strings.TrimSpace(s)
	if max < 1 || len(s) <= max {
		return s
	}
	return s[:max] + "…"
}
