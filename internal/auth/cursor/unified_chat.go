package cursor

import (
	"encoding/json"
	"fmt"
	"io"
	"runtime"
	"strings"
	"time"
)

// encodeUnifiedChatRequest is the ChatService StreamUnifiedChat body.
func encodeUnifiedChatRequest(model string, turns []ChatTurn, tools []ChatTool) []byte {
	model = normalizeChatModel(model)
	var request []byte
	for _, turn := range turns {
		role := strings.ToLower(strings.TrimSpace(turn.Role))
		switch role {
		case "system":
			continue
		case "assistant":
			msg := pbVarint(2, 2)
			if turn.Content != "" {
				msg = append(pbString(1, turn.Content), msg...)
			}
			for _, call := range turn.ToolCalls {
				result := pbString(1, call.ID)
				result = append(result, pbString(2, call.Name)...)
				result = append(result, pbString(4, call.Arguments)...)
				msg = append(msg, pbBytes(18, result)...)
			}
			if len(msg) > 0 {
				request = append(request, pbBytes(1, msg)...)
			}
		case "tool":
			result := pbString(1, turn.ToolCallID)
			result = append(result, pbString(2, turn.ToolName)...)
			result = append(result, pbString(7, turn.Content)...)
			msg := pbVarint(2, 1)
			msg = append(msg, pbBytes(18, result)...)
			request = append(request, pbBytes(1, msg)...)
		default:
			if strings.TrimSpace(turn.Content) == "" {
				continue
			}
			msg := pbString(1, turn.Content)
			msg = append(msg, pbVarint(2, 1)...)
			msg = append(msg, pbString(13, newCursorID())...)
			request = append(request, pbBytes(1, msg)...)
		}
	}
	details := pbString(1, CanonicalCursorModelID(model))
	request = append(request, pbBytes(5, details)...)
	request = append(request, pbVarint(22, 1)...)
	request = append(request, pbString(23, newCursorID())...)
	env := pbString(1, cursorClientOS())
	env = append(env, pbString(2, cursorClientArch())...)
	env = append(env, pbString(3, cursorClientOSVersion())...)
	env = append(env, pbString(4, runtime.GOOS)...)
	env = append(env, pbString(5, time.Now().Format(time.RFC3339Nano))...)
	env = append(env, pbString(7, cursorClientVersionHeader())...)
	env = append(env, pbString(9, cursorClientOS())...)
	request = append(request, pbBytes(26, env)...)
	request = append(request, pbVarint(45, 1)...)
	request = append(request, pbVarint(69, 1)...)
	if len(tools) > 0 {
		request = append(request, pbVarint(27, 1)...)
		request = append(request, pbVarint(29, 19)...)
		request = append(request, pbVarint(29, 49)...)
	}
	for _, tool := range tools {
		if strings.TrimSpace(tool.Name) == "" {
			continue
		}
		params, _ := json.Marshal(tool.Parameters)
		if len(params) == 0 {
			params = []byte("{}")
		}
		def := pbString(1, tool.Name)
		def = append(def, pbString(2, tool.Description)...)
		def = append(def, pbString(3, string(params))...)
		def = append(def, pbString(4, "solomon")...)
		request = append(request, pbBytes(34, def)...)
	}
	return request
}

func readUnifiedChatResponse(reader io.Reader, out io.Writer) (ChatResult, error) {
	result := ChatResult{Usage: ChatUsage{CachedPromptTokens: -1, CacheWriteTokens: -1}}
	var text strings.Builder
	for {
		var header [5]byte
		if _, err := io.ReadFull(reader, header[:]); err != nil {
			if text.Len() > 0 {
				result.Content = text.String()
				result.FinishReason = "stop"
				return result, nil
			}
			return result, fmt.Errorf("cursor chat: incomplete stream: %w", err)
		}
		payload, err := readFrameBody(reader, header)
		if err != nil {
			return result, err
		}
		if header[0]&2 != 0 {
			if message := jsonChatError(payload); message != "" {
				return result, fmt.Errorf("cursor chat: %s", message)
			}
			result.Content = text.String()
			if len(result.ToolCalls) > 0 {
				result.FinishReason = "tool_calls"
			} else if text.Len() > 0 {
				result.FinishReason = "stop"
			} else {
				return ChatResult{}, fmt.Errorf("cursor chat: empty response")
			}
			return result, nil
		}
		fields, err := inferenceFields(payload)
		if err != nil {
			continue
		}
		wrapped := false
		for _, field := range fields {
			if field.number == 2 {
				wrapped = true
				break
			}
		}
		if wrapped {
			for _, field := range fields {
				switch field.number {
				case 1:
					if call := parseUnifiedToolCall(field.data); call.Name != "" || call.ID != "" {
						result.ToolCalls = append(result.ToolCalls, call)
					}
				case 2:
					inner, err := inferenceFields(field.data)
					if err != nil {
						continue
					}
					if err := applyUnifiedResponseFields(&result, &text, out, inner); err != nil {
						return result, err
					}
				}
			}
			continue
		}
		if err := applyUnifiedResponseFields(&result, &text, out, fields); err != nil {
			return result, err
		}
	}
}

func applyUnifiedResponseFields(result *ChatResult, text *strings.Builder, out io.Writer, fields []inferenceField) error {
	for _, field := range fields {
		switch field.number {
		case 1:
			if len(field.data) == 0 {
				continue
			}
			text.Write(field.data)
			if out != nil {
				if _, err := out.Write(field.data); err != nil {
					return err
				}
			}
		case 13, 36:
			if call := parseUnifiedToolCall(field.data); call.Name != "" || call.ID != "" {
				result.ToolCalls = append(result.ToolCalls, call)
			}
		}
	}
	return nil
}

func parseUnifiedToolCall(data []byte) ChatToolCall {
	fields, err := inferenceFields(data)
	if err != nil {
		return ChatToolCall{}
	}
	call := ChatToolCall{}
	for _, field := range fields {
		switch field.number {
		case 2:
			call.ID = string(field.data)
		case 27:
			inner, err := inferenceFields(field.data)
			if err != nil {
				continue
			}
			for _, part := range inner {
				switch part.number {
				case 2:
					call.Name = string(part.data)
				case 3:
					if raw, err := json.Marshal(protoStructMap(part.data)); err == nil {
						call.Arguments = string(raw)
					}
				}
			}
		}
	}
	return call
}

func protoStructMap(data []byte) map[string]any {
	out := map[string]any{}
	fields, err := inferenceFields(data)
	if err != nil {
		return out
	}
	for _, field := range fields {
		if field.number != 1 {
			continue
		}
		entry, err := inferenceFields(field.data)
		if err != nil {
			continue
		}
		key := ""
		var value any
		for _, part := range entry {
			switch part.number {
			case 1:
				key = string(part.data)
			case 2:
				value = protoValue(part.data)
			}
		}
		if key != "" {
			out[key] = value
		}
	}
	return out
}

func protoValue(data []byte) any {
	fields, err := inferenceFields(data)
	if err != nil || len(fields) == 0 {
		return string(data)
	}
	field := fields[0]
	switch field.number {
	case 3:
		return string(field.data)
	case 5:
		return protoStructMap(field.data)
	default:
		return string(field.data)
	}
}
