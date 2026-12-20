package agentruntime

import (
	"context"
	"fmt"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/cmd/solomonh/agentpermissions"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/runtime/repl"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/tooling"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/usage"
)

func (r *Runtime) usageContext(ctx context.Context) context.Context {
	policy := agentpermissions.Active()
	level, err := policy.ResolveUsage(r.Usage)
	if err != nil {
		level = policy.MaxUsage
	}
	approve := r.ApproveUsage
	if approve == nil && r.RL != nil {
		approve = r.terminalUsageApproval
	}
	return usage.WithPolicy(ctx, usage.Policy{Level: level, Backend: policy.Backend, Root: r.ProjRoot, Files: r.FileAccess, Allowed: sessionAllowedPaths(r.Session), Approve: approve})
}

func (r *Runtime) terminalUsageApproval(ctx context.Context, req usage.Request) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	where := "sandbox"
	if req.Host {
		where = "host"
	}
	fmt.Fprintln(r.Out, tooling.ToolIntentDisplay(req.Arguments))
	fmt.Fprintf(r.Out, "Usage approval · %s · %s · %s\n%s\n", req.ParentTool, req.Tool, where, req.Arguments)
	answer, err := repl.Prompt(r.RL, "Allow this exact action? [yes/no] ")
	if err != nil {
		return err
	}
	if answer != "yes" {
		return fmt.Errorf("Usage action denied")
	}
	return ctx.Err()
}
