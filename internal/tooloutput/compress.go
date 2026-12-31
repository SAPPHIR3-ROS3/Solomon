package tooloutput

import (
	"bytes"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/compression"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/logging"
)

const referenceBytes = 220

var verbatimTools = map[string]bool{
	"readFile": true, "loadSkill": true, "searchSkill": true, "searchTools": true, "docsRetrieval": true,
	"readChat": true, "searchCompaction": true, "subagent": true, "listSubAgents": true, "settings": true,
	"activeRuns": true, "runLogs": true,
	"listChats": true, "searchChats": true, "queryChats": true, "chatStats": true, "recall": true, "memoryProgress": true,
	"buildPlan": true, "checkPlan": true, "createPlan": true, "editPlan": true,
}

var textFields = []string{"output", "content", "body", "text"}

var resultNouns = map[string]string{
	compression.KindItems:  "items",
	compression.KindLog:    "lines",
	compression.KindSearch: "matches with text",
}

type modelText struct {
	text   string
	pieces []compression.Piece
	wrap   func(string) string
}

func (s *Service) Compress(result any, meta Meta, message string, arguments json.RawMessage) string {
	if s == nil || result == nil || verbatimTools[meta.ToolName] {
		return ""
	}
	started := time.Now()
	source := newModelText(result, meta.ToolName, message)
	if len(source.text) < compression.MinBytes {
		return ""
	}
	query := newQuery(message, meta.ToolName, arguments)
	segments := compression.Segments(source.text, source.pieces, query)
	after := 0
	for i := range segments {
		segment := &segments[i]
		size := len(segment.Result.Text)
		if !segment.Result.Whole {
			size += referenceBytes
		}
		if segment.Compressed && size*5 < len(segment.Text)*4 {
			after += size
			continue
		}
		segment.Compressed = false
		after += len(segment.Text)
	}
	if after*5 >= len(source.text)*4 {
		return ""
	}
	if after > s.limits.MaxBytes || lineCount(joinSegments(segments)) > s.limits.MaxLines {
		return ""
	}
	saved := map[string]string{}
	for i := range segments {
		segment := &segments[i]
		if !segment.Compressed || segment.Result.Whole {
			continue
		}
		path, err := s.saveOriginal(segment.Result.Saved, meta, saved)
		if err != nil {
			segment.Compressed = false
			continue
		}
		segment.Result.Text += fmt.Sprintf("\n[Shortened: %d of %d %s shown. Full output at %s (open it with readFile, not the shell)]", segment.Result.Kept, segment.Result.Total, resultNouns[segment.Result.Kind], path)
	}
	text := joinSegments(segments)
	if len(text)*5 >= len(source.text)*4 || exceedsLimits(source.wrap(text), s.limits) {
		return ""
	}
	logCompression(meta, segments, len(source.text), len(text), time.Since(started))
	return source.wrap(text)
}

func (s *Service) saveOriginal(text string, meta Meta, saved map[string]string) (string, error) {
	if path := saved[text]; path != "" {
		return path, nil
	}
	path, err := writeSpill(s.projectHex, meta.SessionID, meta.ToolCallID, meta.ToolName, []byte(text))
	if err == nil {
		saved[text] = path
	}
	return path, err
}

func joinSegments(segments []compression.Segment) string {
	var builder strings.Builder
	for _, segment := range segments {
		if segment.Compressed {
			builder.WriteString(segment.Result.Text)
		} else {
			builder.WriteString(segment.Text)
		}
	}
	return builder.String()
}

func newModelText(result any, toolName, message string) modelText {
	plain := func(text string) string { return text }
	if text, ok := result.(string); ok {
		return modelText{text: text, wrap: plain}
	}
	if fields, ok := result.(map[string]any); ok {
		if text, ok := fields["output"].(string); ok && len(text) >= compression.MinBytes {
			var pieces []compression.Piece
			if toolName == "orchestrate" {
				pieces = sdkPieces(fields["sdk_tool_calls"], message)
			}
			return modelText{text: text, pieces: pieces, wrap: func(updated string) string {
				out := cloneStringMap(fields)
				delete(out, "sdk_tool_calls")
				out["output"] = updated
				return encodeJSON(out)
			}}
		}
		if toolName == "orchestrate" {
			return modelText{}
		}
		if repeatsStructuredContent(fields) {
			result = fields["structuredContent"]
		}
	}
	return modelText{text: encodeJSON(result), wrap: plain}
}

func encodeJSON(value any) string {
	var buffer bytes.Buffer
	encoder := json.NewEncoder(&buffer)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(value); err != nil {
		return ""
	}
	return strings.TrimSuffix(buffer.String(), "\n")
}

func repeatsStructuredContent(fields map[string]any) bool {
	structured, ok := fields["structuredContent"]
	if !ok || len(fields) != 2 {
		return false
	}
	content, ok := fields["content"].([]any)
	if !ok || len(content) != 1 {
		return false
	}
	text, ok := content[0].(string)
	if !ok {
		return false
	}
	var repeated, original any
	return json.Unmarshal([]byte(text), &repeated) == nil &&
		json.Unmarshal([]byte(encodeJSON(structured)), &original) == nil &&
		reflect.DeepEqual(repeated, original)
}

func sdkPieces(calls any, message string) []compression.Piece {
	if calls == nil {
		return nil
	}
	encoded, err := json.Marshal(calls)
	if err != nil {
		return nil
	}
	var decoded []struct {
		Name      string          `json:"name"`
		Arguments json.RawMessage `json:"arguments"`
		Result    any             `json:"result"`
	}
	if err := json.Unmarshal(encoded, &decoded); err != nil {
		return nil
	}
	var pieces []compression.Piece
	for _, call := range decoded {
		for _, text := range resultTexts(call.Result) {
			pieces = append(pieces, compression.Piece{Text: text, Query: newQuery(message, call.Name, call.Arguments), Verbatim: verbatimTools[call.Name]})
		}
	}
	return pieces
}

func resultTexts(result any) []string {
	if text, ok := result.(string); ok {
		return []string{text}
	}
	fields, ok := result.(map[string]any)
	if !ok {
		return nil
	}
	var texts []string
	for _, field := range textFields {
		if text, ok := fields[field].(string); ok {
			texts = append(texts, text)
		}
	}
	return texts
}

func newQuery(message, toolName string, arguments json.RawMessage) compression.Query {
	query := compression.Query{Message: message}
	var fields map[string]any
	if json.Unmarshal(arguments, &fields) != nil {
		return query
	}
	query.Intent, _ = fields["intent"].(string)
	if toolName == "orchestrate" {
		return query
	}
	delete(fields, "intent")
	var values []string
	for _, value := range fields {
		values = append(values, fmt.Sprint(value))
	}
	slices.Sort(values)
	query.Arguments = strings.Join(values, " ")
	return query
}

func logCompression(meta Meta, segments []compression.Segment, before, after int, elapsed time.Duration) {
	for _, segment := range segments {
		if !segment.Compressed {
			continue
		}
		logging.Log(logging.INFO_LOG_LEVEL, "tool output compressed", logging.LogOptions{Params: map[string]any{
			"tool":          meta.ToolName,
			"session":       meta.SessionID,
			"call":          meta.ToolCallID,
			"kind":          segment.Result.Kind,
			"variant":       segment.Result.Variant,
			"kept":          segment.Result.Kept,
			"total":         segment.Result.Total,
			"segment_bytes": len(segment.Text),
			"segment_after": len(segment.Result.Text),
			"output_bytes":  before,
			"output_after":  after,
			"ms":            elapsed.Milliseconds(),
		}})
	}
}
