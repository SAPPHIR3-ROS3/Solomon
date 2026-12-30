package agentruntime

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/cmd/solomonh/agentpermissions"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/runtime/repl"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/readable"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/tooling"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/usage"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/webaccess"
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
	var environment map[string]string
	if r.NoColor {
		environment = map[string]string{"NO_COLOR": "1"}
	}
	return usage.WithPolicy(ctx, usage.Policy{Environment: environment, Level: level, Backend: policy.Backend, Root: r.ProjRoot, Files: r.FileAccess, Allowed: sessionAllowedPaths(r.Session), Approve: approve})
}

var allChats webaccess.Broker

func (r *Runtime) terminalChatsPrompt(_ context.Context, pending webaccess.Pending) (string, error) {
	fmt.Fprintf(r.Out, "%s\nUsage approval · %s\n%s\n", pending.Intent, pending.Tool, pending.Summary)
	question, actions := "Allow? [yes/no] ", map[string]string{"yes": "once"}
	if pending.Reusable {
		question, actions = "Allow? [yes/chat/always/no] ", map[string]string{"yes": "once", "chat": "all-chats-here", "always": "all-chats"}
	}
	answer, err := repl.Prompt(r.RL, question)
	if err != nil {
		return "", err
	}
	if action, ok := actions[strings.TrimSpace(answer)]; ok {
		return action, nil
	}
	return "deny", nil
}

func approvalDetail(req usage.Request) (string, error) {
	var args struct {
		Command string `json:"command"`
	}
	raw := string(req.Arguments)
	if json.Unmarshal(req.Arguments, &args) != nil || args.Command == "" {
		return raw, nil
	}
	if req.Tool == "ssh" {
		return args.Command, nil
	}
	decoded, err := readable.Command(args.Command)
	if err != nil || decoded == args.Command {
		return raw, err
	}
	return raw + "\n" + readable.Visible(decoded), nil
}

func (r *Runtime) terminalUsageApproval(ctx context.Context, req usage.Request) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if req.AllChats {
		return allChats.UsageApproverWithPrompt(r.ProjHex+"\x00"+r.Session.ID, r.terminalChatsPrompt)(ctx, req)
	}
	where := "sandbox"
	if req.Host {
		where = "host"
	}
	detail, err := approvalDetail(req)
	if err != nil {
		return err
	}
	fmt.Fprintln(r.Out, tooling.ToolIntentDisplay(req.Arguments))
	fmt.Fprintf(r.Out, "Usage approval · %s · %s · %s\n%s\n", req.ParentTool, req.Tool, where, detail)
	answer, err := repl.Prompt(r.RL, "Allow this exact action? [yes/no] ")
	if err != nil {
		return err
	}
	if answer != "yes" {
		return fmt.Errorf("Usage action denied")
	}
	return ctx.Err()
}
