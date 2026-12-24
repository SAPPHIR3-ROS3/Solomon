package usage

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/cmd/solomonh/agentpermissions"
)

type Request struct {
	Tool       string          `json:"tool"`
	Arguments  json.RawMessage `json:"arguments"`
	ToolCallID string          `json:"toolCallId"`
	ParentTool string          `json:"parentTool,omitempty"`
	Host       bool            `json:"host"`
	AllChats   bool            `json:"allChats,omitempty"`
}

type Approver func(context.Context, Request) error

type Policy struct {
	Environment map[string]string
	Level       string
	Backend     string
	Root        string
	Files       string
	Allowed     []string
	Approve     Approver
}

type key struct{}

func WithPolicy(ctx context.Context, policy Policy) context.Context {
	if _, ok := FromContext(ctx); ok {
		return ctx
	}
	return context.WithValue(ctx, key{}, policy)
}

func FromContext(ctx context.Context) (Policy, bool) {
	p, ok := ctx.Value(key{}).(Policy)
	return p, ok
}

func Check(ctx context.Context, req Request) error {
	policy, ok := FromContext(ctx)
	if !ok {
		return nil
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if _, err := agentpermissions.Active().ResolveUsage(policy.Level); err != nil {
		return err
	}
	switch policy.Level {
	case "read-only":
		if req.AllChats {
			break
		}
		return fmt.Errorf("Usage read only blocks modifications and command execution")
	case "ask":
		if req.Host {
			return fmt.Errorf("Usage Ask first permits execution only inside the sandbox")
		}
	case "ask-execution":
		if !req.Host && !req.AllChats {
			return nil
		}
	case "full":
		return nil
	default:
		return fmt.Errorf("invalid Usage policy")
	}
	if policy.Approve == nil {
		return fmt.Errorf("this action requires approval on a supported user surface")
	}
	if err := policy.Approve(ctx, req); err != nil {
		return err
	}
	if _, err := agentpermissions.Active().ResolveUsage(policy.Level); err != nil {
		return err
	}
	return ctx.Err()
}
