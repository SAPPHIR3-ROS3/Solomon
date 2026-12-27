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
	return b.UsageApproverWithPrompt(chat, nil)
}

func (b *Broker) UsageApproverWithPrompt(chat string, prompt func(context.Context, Pending) (string, error)) usage.Approver {
	return func(ctx context.Context, req usage.Request) error {
		base := Request{Kind: "usage", Tool: req.Tool, Arguments: req.Arguments, ToolCallID: req.ToolCallID, ParentTool: req.ParentTool, Host: req.Host}
		base.Intent, base.Command, base.Summary = usageDisplay(req.Tool, req.Arguments)
		if req.AllChats {
			base.AllChats, base.Reusable, base.Summary = true, true, allChatsSummary(req.Arguments)
			return b.approve(ctx, chat, base, "usage", prompt)
		}
		network := parseShellNetwork(base.Command)
		if note := backgroundNote(req.Arguments); note != "" && base.Command != "" {
			base.Command += note
			base.Summary = base.Command
		}
		if len(network.Links) == 0 {
			base.Reusable = base.Command != ""
			return b.approve(ctx, chat, base, "usage", prompt)
		}
		base.Program = network.Program
		for _, link := range network.Links {
			pending := base
			pending.URL, pending.Reusable = link, true
			if !b.isGranted(chat, pending) {
				pending.Address = network.address(ctx, link)
			}
			if err := b.approve(ctx, chat, pending, "usage", prompt); err != nil {
				return err
			}
		}
		return nil
	}
}

func backgroundNote(raw json.RawMessage) string {
	var args struct {
		Background bool  `json:"run_in_background"`
		Ports      []int `json:"ports"`
	}
	if json.Unmarshal(raw, &args) != nil || !args.Background {
		return ""
	}
	note := "\nKeeps running in the background"
	for i, port := range args.Ports {
		if i == 0 {
			note += ", opens"
		}
		note += fmt.Sprintf(" localhost:%d", port)
	}
	return note
}

func allChatsSummary(raw json.RawMessage) string {
	lines := []string{"Read the chats of all projects"}
	var args map[string]any
	if json.Unmarshal(raw, &args) != nil {
		return lines[0]
	}
	for _, field := range [][2]string{{"sql", ""}, {"report", "report"}, {"groupBy", "by"}, {"query", "text"}, {"title", "title"}, {"chatId", "chat"}, {"since", "from"}, {"until", "to"}} {
		value := ""
		switch content := args[field[0]].(type) {
		case string:
			value = strings.TrimSpace(content)
		case []any:
			value = strings.Trim(strings.Join(strings.Fields(fmt.Sprint(content...)), ", "), "[]")
		}
		if value != "" {
			lines = append(lines, strings.TrimPrefix(field[1]+": "+value, ": "))
		}
	}
	return strings.Join(lines, "\n")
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
