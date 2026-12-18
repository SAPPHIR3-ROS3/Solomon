package agentruntime

import (
	"encoding/json"
	"strings"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/tools"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/chatstore"
)

func nestedRunConfigFromToolArgs(r *Runtime, args map[string]json.RawMessage) (NestedRunConfig, error) {
	cfg := NestedRunConfig{
		SpawnTime:  time.Now().UTC(),
		Origin:     chatstore.SubOriginParent,
		ProjectHex: r.ProjHex,
	}
	if r.Session != nil {
		cfg.ParentChatID = r.Session.ID
	}
	if v := jsonString(args["sysPromptPath"]); v != "" {
		cfg.SysPromptPath = v
	}
	if v := jsonString(args["task"]); v != "" {
		cfg.Task = v
	}
	if v := jsonString(args["resume"]); v != "" {
		cfg.ResumeID = v
	}
	if b, ok := tools.ParseJSONBool(args["interrupt"]); ok {
		cfg.Interrupt = b
	}
	if b, ok := tools.ParseJSONBool(args["run_in_background"]); ok {
		cfg.RunInBackground = b
	}
	if v := jsonString(args["reasoningEffort"]); v != "" {
		cfg.ReasoningEffort = v
	}
	if v := jsonString(args["roleProvider"]); v != "" {
		cfg.RoleProvider = v
	}
	if v := jsonString(args["roleModel"]); v != "" {
		cfg.RoleModel = v
	}
	cfg.ToolCall = chatstore.ToolCall{
		Name:      "subagent",
		Arguments: string(mustMarshal(args)),
	}
	return cfg, nil
}

func jsonString(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return strings.TrimSpace(s)
	}
	return ""
}

func mustMarshal(v any) []byte {
	b, _ := json.Marshal(v)
	return b
}
