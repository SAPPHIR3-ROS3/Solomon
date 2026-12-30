package agentruntime

import (
	"context"
	"io"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/runtime/turnloop"
	agenttools "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/tools"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/chatstore"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/instructions"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/tooling"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/tooloutput"
)

var execToolHook func(context.Context, tooling.Invocation) (any, error)

func NewTestRuntime(cfg *config.Root, prov *config.Provider, projHex, projRoot string, sess *chatstore.Session, out io.Writer) *Runtime {
	if out == nil {
		out = io.Discard
	}
	return &Runtime{
		Model:                     cfg.Current.Model,
		Cfg:                       cfg,
		Prov:                      prov,
		ProjHex:                   projHex,
		ProjRoot:                  projRoot,
		Mode:                      "agent",
		Session:                   sess,
		CompactionThresholdTokens: config.EffectiveCompactionThresholdTokens(cfg),
		Out:                       out,
		ToolOut:                   tooloutput.NewService(projHex, tooloutput.LimitsFromConfig(cfg)),
		Instructions:              instructions.NewLoader(),
	}
}

func (r *Runtime) RunAgentTurnsForTest(ctx context.Context) error {
	return r.runAgentTurns(ctx)
}

func (r *Runtime) HandleSlashForTest(ctx context.Context, line string) error {
	return r.handleSlash(ctx, line)
}

func (r *Runtime) RunSubagentToolForTest(ctx context.Context, cfg NestedRunConfig) (NestedRunResult, error) {
	return r.runSubagentTool(ctx, cfg)
}

func (r *Runtime) ControlSubagentForTest(id, action string) error {
	return r.controlSubagent(id, action)
}

func WaitSubagentForTest(ctx context.Context, id string) error {
	return subagentRuns.Wait(ctx, id)
}

func StopAgentGenerationForTest() {
	turnloop.StopForTest(errUserStopGeneration)
}

func SetExecToolHookForTest(fn func(context.Context, tooling.Invocation) (any, error)) func() {
	prev := execToolHook
	execToolHook = fn
	return func() { execToolHook = prev }
}

func (r *Runtime) ToolEnvForTest() *agenttools.Env {
	return r.toolEnv(tooling.Invocation{})
}

func (r *Runtime) ToolEnvForInvocationForTest(inv tooling.Invocation) *agenttools.Env {
	return r.toolEnv(inv)
}

func (r *Runtime) SystemPromptForTest(disableThinking bool) (string, error) {
	return r.systemPrompt(disableThinking)
}
