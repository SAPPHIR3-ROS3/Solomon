package webaccess

import (
	"context"
	"encoding/json"
	"regexp"
	"slices"
	"strings"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/usage"
)

var (
	usageURLPattern = regexp.MustCompile(`(?i)\b(?:https?|wss?)://[^\s'"` + "`" + `<>|;)]+`)
	usageIPPattern  = regexp.MustCompile(`\b(?:\d{1,3}\.){3}\d{1,3}(?::\d{1,5})?\b`)
)

func (b *Broker) UsageApprover(chat string) usage.Approver {
	return func(ctx context.Context, req usage.Request) error {
		base := Request{Kind: "usage", Tool: req.Tool, Arguments: req.Arguments, ToolCallID: req.ToolCallID, ParentTool: req.ParentTool, Host: req.Host}
		level := policyLevel(ctx)
		if level == "ask" || level == "ask-new-links" {
			if command, links := usageWebLinks(req.Arguments); len(links) > 0 {
				base.Command = command
				for _, link := range links {
					pending := base
					pending.URL, pending.Sections, pending.Reusable = link, sections(link), true
					if err := b.approve(ctx, chat, pending, level, nil); err != nil {
						return err
					}
				}
				return nil
			}
		}
		return b.approve(ctx, chat, base, "usage", nil)
	}
}

func policyLevel(ctx context.Context) string {
	access, _ := ctx.Value(contextKey{}).(policy)
	return access.level
}

func usageWebLinks(raw json.RawMessage) (string, []string) {
	var args struct {
		Command string `json:"command"`
	}
	if json.Unmarshal(raw, &args) != nil || strings.TrimSpace(args.Command) == "" {
		return "", nil
	}
	urls := usageURLPattern.FindAllString(args.Command, -1)
	var links []string
	for _, ip := range usageIPPattern.FindAllString(args.Command, -1) {
		if !slices.ContainsFunc(urls, func(u string) bool { return strings.Contains(u, ip) }) {
			urls = append(urls, "tcp://"+ip)
		}
	}
	for _, target := range urls {
		if link, err := canonical(target); err == nil && !slices.Contains(links, link) {
			links = append(links, link)
		}
	}
	return args.Command, links
}
