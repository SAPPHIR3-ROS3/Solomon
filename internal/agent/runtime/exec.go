package agentruntime

import (
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/webaccess"

	"context"
	"encoding/json"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/cievents"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/filechanges"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/logging"
	"os"
	"slices"
	"strings"
	"time"

	agenttools "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/tools"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/chatstore"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/research"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/tooling"
)

func (r *Runtime) toolEnv(inv tooling.Invocation) *agenttools.Env {
	checkpointSeq := inv.CheckpointSeq
	return &agenttools.Env{
		DeferredToolStart: func(child tooling.Invocation) {
			if r.machineMode() {
				event := cievents.ToolStart(0, child.ToolCallID, child.Name, child.Args, checkpointSeq, "")
				event["parent_tool_call_id"] = inv.ToolCallID
				r.ciEmit(event)
			} else {
				r.printToolLine(checkpointSeq, "", child.Name, child.Args)
			}
		},
		DeferredToolResult: func(child tooling.Invocation, result json.RawMessage, err error) {
			errText := ""
			if err != nil {
				errText = err.Error()
			}
			event := cievents.ToolResult(0, child.ToolCallID, child.Name, result, errText)
			event["parent_tool_call_id"] = inv.ToolCallID
			r.ciEmit(event)
		},
		RecordFileChanges: func(changes []filechanges.Change, committed []filechanges.Commit) {
			r.processWatch.toolChanged(changes, committed)
			r.recordChatFileChanges(checkpointSeq, changes, committed, "")
		},
		WatchProcessChanges: r.watchProcessChanges,
		FileChangesError: func(err error) {
			logging.Diagnostic("file change tracking unavailable", map[string]any{"error": err.Error()})
		},
		ChatID:        r.currentSessionID(),
		CurrentChatID: r.currentSessionID,
		RunsChatID:    r.runsChat,
		ProjHex:       r.ProjHex,
		ProjRoot:      r.ProjRoot,
		FileAccess:    r.FileAccess,
		AllowedPaths:  sessionAllowedPaths(r.Session),
		OpenToolSpill: func(path string) (*os.File, error) {
			if r.ToolOut == nil {
				return nil, os.ErrNotExist
			}
			return r.ToolOut.OpenSpill(r.currentSessionID(), path)
		},
		Cfg:                  r.Cfg,
		ActiveServerSettings: r.ActiveServerSettings,
		ReloadSettings:       r.reloadSettings,
		MCP:                  r.MCP,
		Cloak:                r.Cloak,
		WebSearch:            r.WebSearch,
		WebFetch:             r.WebFetch,
		RequestSecret:        r.requestSecret,
		UseSecret:            r.useSecret,
		RunNested:            r.runNested,
		RunNestedWithSystem:  r.runNestedWithSystem,
		RunSubagent: func(ctx context.Context, req agenttools.SubagentRequest) (agenttools.SubagentResponse, error) {
			return r.runSubagentFromTool(context.WithValue(ctx, editCheckpointKey{}, checkpointSeq), req)
		},
		StartResearch:           r.startResearchFromTool,
		ResearchStatus:          r.researchStatusFromTool,
		SetMode:                 func(m string) { r.Mode = m },
		CurrentMode:             func() string { return r.Mode },
		CheckpointStageProjAbs:  r.checkpointStageProjAbs,
		CheckpointBeforeProjAbs: r.checkpointBeforeProjAbs,
		CheckpointBaseline:      r.checkpointBaseline,
		CheckpointRecordEdit: func(kind, path, renameTo string, content []byte) {
			r.checkpointRecordEditAt(checkpointSeq, kind, path, renameTo, content)
		},
		CheckpointRecordLateEdit: func(kind, path, renameTo string, content []byte) {
			r.checkpointRecordEditAt(currentCheckpoint, kind, path, renameTo, content)
		},
		CheckpointCpSeq:     func() int { return checkpointSeq },
		AllowDeferredTools:  inv.LegacyDeferred,
		SwitchModeCountdown: r.switchModeCountdown,
		ActivateInstructionsFromAbsPath: func(absPath string) {
			r.activateInstructionsFromAbsPath(absPath)
		},
		ActivateInstructionsFromShellCommand: func(command string) {
			r.activateInstructionsFromShellCommand(command)
		},
		MergeInstructionBlock: r.mergeSystemWithInstructions,
		PlanningActive: func() bool {
			return r.Session != nil && r.Session.PlanningActive
		},
		ActivePlanName: func() string {
			if r.Session == nil {
				return ""
			}
			return r.Session.ActivePlanName
		},
		SetPlanningActive: func(planName string) {
			r.mutateSession(func(s *chatstore.Session) {
				s.PlanningActive = planName != ""
				s.ActivePlanName = planName
				if planName == "" {
					s.PlanImplementing = false
				}
			})
		},
		SetPlanImplementing: func(v bool) {
			r.mutateSession(func(s *chatstore.Session) {
				s.PlanImplementing = v
			})
		},
	}
}

func (r *Runtime) execTool(ctx context.Context, inv tooling.Invocation) (any, error) {
	if execToolHook != nil {
		return execToolHook(ctx, inv)
	}
	ctx = r.usageContext(r.webContext(ctx))
	env := r.toolEnv(inv)
	env.Agent = r.agentIdentity(ctx)
	env.Inbox = r.inbox(ctx)
	env.ParentToolCallID = inv.ToolCallID
	if seq, nested := ctx.Value(editCheckpointKey{}).(int); nested {
		env.CheckpointRecordEdit = func(kind, path, renameTo string, content []byte) {
			r.checkpointRecordEditAt(seq, kind, path, renameTo, content)
		}
	}
	return agenttools.Exec(ctx, env, r.Mode, inv)
}

func (r *Runtime) runSubagentFromTool(ctx context.Context, req agenttools.SubagentRequest) (agenttools.SubagentResponse, error) {
	parentChatID := ""
	if r.Session != nil {
		parentChatID = r.Session.ID
	}
	cfg := NestedRunConfig{
		SysPromptPath:    req.SysPromptPath,
		SysPrompt:        req.SysPrompt,
		Task:             req.Task,
		ResumeID:         req.Resume,
		Interrupt:        req.Interrupt,
		RunInBackground:  req.RunInBackground,
		ReasoningEffort:  req.ReasoningEffort,
		RoleProvider:     strings.TrimSpace(req.RoleProvider),
		RoleModel:        strings.TrimSpace(req.RoleModel),
		ParentChatID:     parentChatID,
		ParentToolCallID: req.ToolCall.ID,
		ToolCall:         req.ToolCall,
		SpawnTime:        time.Now().UTC(),
		Origin:           chatstore.SubOriginParent,
		ProjectHex:       r.ProjHex,
	}
	res, err := r.runSubagentTool(ctx, cfg)
	return agenttools.SubagentResponse{
		Output:    res.Output,
		SubchatID: res.SubchatID,
		Status:    res.Status,
	}, err
}

func sessionAllowedPaths(sess *chatstore.Session) []string {
	if sess == nil {
		return nil
	}
	paths := make([]string, 0, len(sess.ImageFiles)+len(sess.FileAttachments))
	for _, path := range sess.ImageFiles {
		if path != "" && !slices.Contains(paths, path) {
			paths = append(paths, path)
		}
	}
	for _, path := range sess.FileAttachments {
		if path != "" && !slices.Contains(paths, path) {
			paths = append(paths, path)
		}
	}
	slices.Sort(paths)
	return paths
}

func (r *Runtime) startResearchFromTool(ctx context.Context, query, category string) (research.JobRecord, error) {
	return r.startResearchJob(context.WithoutCancel(ctx), query, category)
}

func (r *Runtime) researchStatusFromTool(jobID string) (research.JobRecord, error) {
	return r.ResearchStatus(jobID)
}

func (r *Runtime) webContext(ctx context.Context) context.Context {
	if r.WebAccess == "" {
		return ctx
	}
	return webaccess.WithPolicy(ctx, r.WebAccess, r.ApproveWeb)
}

func (r *Runtime) AttachWebBrowser(ctx context.Context) {
	if r.Cloak != nil {
		r.Cloak.SetRunWebPolicy(r.webContext(ctx))
	}
}
