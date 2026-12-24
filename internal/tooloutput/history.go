package tooloutput

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/chatstore"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/compression"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/logging"
)

const (
	cutSteps     = 4
	readFileNote = " File contents are as they were at that call; read the files again for their current version."
)

func NextCutLevel(messages []chatstore.Message, contextTokens, compactionThreshold int64) int {
	if compactionThreshold <= 0 || contextTokens >= compactionThreshold {
		return 0
	}
	done := 0
	for _, message := range messages {
		done = max(done, message.CutLevel)
	}
	if reached := int(contextTokens * cutSteps / compactionThreshold); reached > done {
		return reached
	}
	return 0
}

func (s *Service) CutHistory(messages []chatstore.Message, sessionID string, level int) map[int]string {
	if s == nil || level <= 0 {
		return nil
	}
	cut := map[int]string{}
	var pending []chatstore.ToolCall
	before, after := 0, 0
	for i, message := range messages {
		if message.Role == "assistant" {
			pending = slices.Clone(message.ToolCalls)
			continue
		}
		payload, ok := chatstore.ToolResultPayload(message)
		if !ok {
			continue
		}
		var call chatstore.ToolCall
		if index := slices.IndexFunc(pending, func(call chatstore.ToolCall) bool { return message.Role == "user" || call.ID == message.ToolCallID }); index >= 0 {
			call = pending[index]
			pending = slices.Delete(pending, index, index+1)
		}
		current := len(chatstore.ModelToolText(message))
		if message.CutLevel > 0 || current < compression.MinBytes || call.Name == "" || chatstore.IsCapabilityTool(call.Name) {
			continue
		}
		line, err := s.cutLine(payload, sessionID, call)
		if err != nil {
			continue
		}
		cut[i] = chatstore.ToolResultMessage(message.ToolCallID, "", line).APIContent
		before += current
		after += len(cut[i])
	}
	if len(cut) > 0 {
		logging.Log(logging.INFO_LOG_LEVEL, "tool history cut", logging.LogOptions{Params: map[string]any{"session": sessionID, "level": level, "outputs": len(cut), "before_bytes": before, "after_bytes": after}})
	}
	return cut
}

func ApplyCut(messages, snapshot []chatstore.Message, cut map[int]string, level int) {
	for i, text := range cut {
		if i < len(messages) && messages[i].ToolCallID == snapshot[i].ToolCallID && messages[i].Content == snapshot[i].Content {
			messages[i].APIContent = text
			messages[i].CutLevel = level
		}
	}
}

func (s *Service) cutLine(payload, sessionID string, call chatstore.ToolCall) (string, error) {
	text, path := visibleOutput(payload)
	if path == "" {
		var err error
		if path, err = writeSpill(s.projectHex, sessionID, call.ID, call.Name, []byte(text)); err != nil {
			return "", err
		}
	}
	var arguments struct {
		Intent string `json:"intent"`
	}
	_ = json.Unmarshal([]byte(call.Arguments), &arguments)
	var line strings.Builder
	line.WriteString("[Earlier output of " + call.Name)
	if arguments.Intent != "" {
		fmt.Fprintf(&line, " (%s)", strings.Join(strings.Fields(arguments.Intent), " "))
	}
	if headline := compression.Headline(text); headline != "" && !strings.HasPrefix(text, TruncatedMarker) {
		fmt.Fprintf(&line, ": %d lines, %d bytes, key line %q", lineCount(text), len(text), headline)
	}
	fmt.Fprintf(&line, ". Full output at %s (open it with readFile, not the shell).", path)
	if readsFiles(call.Name, payload) {
		line.WriteString(readFileNote)
	}
	line.WriteString("]")
	return line.String(), nil
}

func readsFiles(toolName, payload string) bool {
	if toolName == "readFile" {
		return true
	}
	var result struct {
		Calls []struct {
			Name string `json:"name"`
		} `json:"sdk_tool_calls"`
	}
	if json.Unmarshal([]byte(payload), &result) != nil {
		return false
	}
	for _, call := range result.Calls {
		if call.Name == "readFile" {
			return true
		}
	}
	return false
}

func visibleOutput(payload string) (string, string) {
	content := chatstore.ModelToolContent(payload)
	var value any
	if json.Unmarshal([]byte(content), &value) != nil {
		return content, ""
	}
	if text, ok := value.(string); ok {
		return compression.ReadableJSON(text), ""
	}
	if fields, ok := value.(map[string]any); ok {
		path, _ := fields["spill_path"].(string)
		for _, field := range textFields {
			if text, ok := fields[field].(string); ok && len(text)*2 >= len(content) || ok && path != "" {
				return compression.ReadableJSON(text), path
			}
		}
		return compression.ReadableJSON(content), path
	}
	return compression.ReadableJSON(content), ""
}
