package tooloutput

import (
	"encoding/json"
	"strings"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/compression"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/logging"
)

type Meta struct {
	SessionID  string
	ToolCallID string
	ToolName   string
}

type Service struct {
	projectHex string
	limits     Limits
}

func NewService(projectHex string, limits Limits) *Service {
	return &Service{projectHex: projectHex, limits: limits}
}

func (s *Service) Limits() Limits {
	if s == nil {
		return DefaultLimits()
	}
	return s.limits
}

func (s *Service) Fits(text string) bool {
	return s == nil || !exceedsLimits(text, s.limits)
}

func (s *Service) Apply(v any, meta Meta) any {
	if s == nil || v == nil {
		return v
	}
	if m, ok := v.(map[string]any); ok {
		if field, ok := toolPrimaryTextField[meta.ToolName]; ok {
			if updated, changed := truncatePrimaryTextField(m, meta.ToolName, field, s.limits, meta, s.projectHex); changed {
				return updated
			}
		}
	}
	b, err := json.Marshal(v)
	if err != nil {
		logging.Log(logging.WARNING_LOG_LEVEL, "tool output marshal failed", logging.LogOptions{Params: map[string]any{"tool": meta.ToolName, "err": err.Error()}})
		return v
	}
	text := string(b)
	if !exceedsLimits(text, s.limits) {
		return v
	}
	if visible, ok := withoutSDKCalls(v, meta.ToolName); ok {
		return s.Apply(visible, meta)
	}
	spillPath, err := writeSpill(s.projectHex, meta.SessionID, meta.ToolCallID, meta.ToolName, []byte(compression.ReadableJSON(text)))
	if err != nil {
		logging.Log(logging.WARNING_LOG_LEVEL, "tool output spill failed", logging.LogOptions{Params: map[string]any{"tool": meta.ToolName, "session": meta.SessionID, "err": err.Error()}})
	}
	out := truncatedResult(spillPath, err)
	if m, ok := v.(map[string]any); ok && meta.ToolName == "orchestrate" {
		if failed, ok := m["failed_sdk_calls"].(int); ok {
			out["failed_sdk_calls"] = failed
		}
		if sdkError, ok := m["sdk_error"].(string); ok {
			out["sdk_error"] = strings.ToValidUTF8(sdkError[:min(len(sdkError), 512)], "�")
		}
	}
	return out
}
