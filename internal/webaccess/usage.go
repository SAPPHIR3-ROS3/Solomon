package webaccess

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/usage"
)

func (b *Broker) UsageApprover(chat string) usage.Approver {
	return func(ctx context.Context, req usage.Request) error {
		base := Request{Kind: "usage", Tool: req.Tool, Arguments: req.Arguments, ToolCallID: req.ToolCallID, ParentTool: req.ParentTool, Host: req.Host}
		base.Intent, base.Command, base.Summary = usageDisplay(req.Tool, req.Arguments)
		network := parseShellNetwork(base.Command)
		if len(network.Links) == 0 {
			base.Reusable = base.Command != ""
			return b.approve(ctx, chat, base, "usage", nil)
		}
		base.Program = network.Program
		for _, link := range network.Links {
			pending := base
			pending.URL, pending.Reusable = link, true
			if err := b.approve(ctx, chat, pending, "usage", nil); err != nil {
				return err
			}
		}
		return nil
	}
}

func usageDisplay(tool string, raw json.RawMessage) (intent, command, summary string) {
	var args map[string]any
	if json.Unmarshal(raw, &args) != nil {
		return "", "", tool
	}
	intent, _ = args["intent"].(string)
	command, _ = args["command"].(string)
	if command != "" {
		return intent, command, command
	}
	for _, key := range []string{"path", "url", "source", "name", "query", "destination", "target"} {
		if value, ok := args[key].(string); ok && strings.TrimSpace(value) != "" {
			return intent, "", value
		}
	}
	keys := make([]string, 0, len(args))
	for key, value := range args {
		switch value.(type) {
		case string, float64, bool:
			if key != "intent" {
				keys = append(keys, key)
			}
		}
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, key := range keys {
		parts = append(parts, fmt.Sprintf("%s %v", key, args[key]))
	}
	return intent, "", strings.Join(parts, " · ")
}
