package webaccess

import (
	"context"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/usage"
)

func (b *Broker) UsageApprover(chat string) usage.Approver {
	return func(ctx context.Context, req usage.Request) error {
		return b.approve(ctx, chat, Request{Kind: "usage", Tool: req.Tool, Arguments: req.Arguments, ToolCallID: req.ToolCallID, ParentTool: req.ParentTool, Host: req.Host}, "usage", nil)
	}
}
