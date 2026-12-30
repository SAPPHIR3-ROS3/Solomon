package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/isolation"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/tooling"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/usage"
)

func checkUsage(ctx context.Context, env *Env, inv tooling.Invocation) error {
	_, managed := usage.FromContext(ctx)
	if !managed {
		return nil
	}
	if isSavedChatsTool(inv.Name) {
		return checkSavedChatsUsage(ctx, env, inv)
	}
	if isMemoryTool(inv.Name) {
		return checkMemoryUsage(ctx, env, inv)
	}
	switch inv.Name {
	case "orchestrate", "searchTools", "readChat", "searchCompaction", "readFile", "readBigMedia", "readVideo", "transcribeVideo", "listImageModels", "listVideoModels", "listWidgets", "stat", "fileLock", "find", "listDir", "tree", "readPDFPage", "readPDFPages", "analyzePDFFast", "analyzePDFFull", "searchInPDF", "docsRetrieval", "fetchWeb", "httpRequest", "webSearch", "researchStatus", "searchSkill", "loadSkill", "todoList", "checkPlan", "listSubAgents", "subagent", "switchMode", "activeRuns", "runLogs", "buildPlan", "deepResearch", "cloakBrowser", "virtualization", "requestSecret", "ssh":
		return nil
	}
	if inv.Name == "languageServer" {
		var query languageServerArgs
		if json.Unmarshal(inv.Args, &query) == nil && !query.mutates() {
			return nil
		}
	}
	if inv.Name == "settings" {
		var query struct {
			Action string `json:"action"`
		}
		if json.Unmarshal(inv.Args, &query) == nil && query.Action == "read" {
			return nil
		}
	}
	var args struct {
		TrueShell bool `json:"trueshell"`
	}
	if err := json.Unmarshal(inv.Args, &args); err != nil {
		return err
	}
	if args.TrueShell && inv.Name != "shell" {
		return fmt.Errorf("trueshell is supported only by shell")
	}
	if args.TrueShell {
		if err := isolation.CheckShellHostAccess(ctx); err != nil {
			return err
		}
	}
	req := usage.Request{Tool: inv.Name, Arguments: append(json.RawMessage(nil), inv.Args...), ToolCallID: inv.ToolCallID, Host: args.TrueShell || inv.Name == "installSkill"}
	return usage.Check(ctx, withParentTool(env, req))
}

func withParentTool(env *Env, req usage.Request) usage.Request {
	if env != nil && env.ParentToolName == "orchestrate" {
		req.ParentTool = "orchestrate"
		req.ToolCallID = env.ParentToolCallID
	}
	return req
}
