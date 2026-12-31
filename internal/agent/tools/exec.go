package tools

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/logging"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/tooling"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/webaccess"
)

func Exec(ctx context.Context, env *Env, mode string, inv tooling.Invocation) (result any, err error) {
	started := time.Now()
	startParams := toolCallLogParams(env, mode, inv)
	logging.Log(logging.INFO_LOG_LEVEL, "tool call started", logging.LogOptions{Params: startParams})
	defer func() {
		params := toolCallLogParams(env, mode, inv)
		params["duration_ms"] = time.Since(started).Milliseconds()
		if ctx.Err() != nil {
			params["context_error"] = ctx.Err().Error()
		}
		if resultMap, ok := result.(map[string]any); ok {
			if exit, exists := resultMap["exit"]; exists {
				params["exit"] = exit
			}
			if calls, exists := resultMap["tool_calls"]; exists {
				params["child_tool_calls"] = calls
			}
			if okValue, exists := resultMap["ok"]; exists {
				params["ok"] = okValue
			}
			if failures, exists := resultMap["failed_sdk_calls"]; exists {
				params["failed_sdk_calls"] = failures
			}
		}
		if err != nil {
			params["error"] = err.Error()
			logging.Log(logging.WARNING_LOG_LEVEL, "tool call failed", logging.LogOptions{Params: params})
			return
		}
		logging.Log(logging.INFO_LOG_LEVEL, "tool call completed", logging.LogOptions{Params: params})
	}()
	if err := tooling.ValidateToolIntent(inv.Args); err != nil {
		return nil, fmt.Errorf("%s: %w", inv.Name, err)
	}
	if err := checkUsage(ctx, env, inv); err != nil {
		return nil, err
	}
	intent, _ := tooling.ToolIntent(inv.Args)
	return resolveToolInvocation(webaccess.WithIntent(ctx, intent), env, mode, inv)
}

// toolCallLogParams deliberately records call metadata instead of raw
// arguments. Tool arguments can contain file contents, shell commands, or
// credentials; the intent and parent correlation are sufficient to trace the
// call while keeping the internal log safe to persist.
func toolCallLogParams(env *Env, mode string, inv tooling.Invocation) map[string]any {
	params := map[string]any{
		"tool":     inv.Name,
		"mode":     normalizeMode(mode),
		"deferred": env != nil && env.AllowDeferredTools,
	}
	if intent, ok := tooling.ToolIntent(inv.Args); ok {
		params["intent"] = intent
	}
	if inv.ToolCallID != "" {
		params["tool_call_id"] = inv.ToolCallID
	}
	if env != nil {
		if env.ParentToolName != "" {
			params["parent_tool"] = env.ParentToolName
		}
		if env.ParentToolCallID != "" && env.ParentToolCallID != inv.ToolCallID {
			params["parent_tool_call_id"] = env.ParentToolCallID
		}
	}
	return params
}

func resolveToolInvocation(ctx context.Context, env *Env, mode string, inv tooling.Invocation) (any, error) {
	if isInternalToolName(inv.Name) {
		return dispatchInternal(ctx, env, mode, inv)
	}
	if isSkillToolName(inv.Name) || mcpToolAllowed(env, inv.Name) {
		return dispatchExternal(ctx, env, mode, inv)
	}
	err := fmt.Errorf("unknown tool %q", inv.Name)
	logging.Log(logging.WARNING_LOG_LEVEL, "unknown tool", logging.LogOptions{Params: map[string]any{"tool": inv.Name}})
	return nil, err
}

func isInternalToolName(name string) bool {
	switch name {
	case "docsRetrieval", "readChat", "searchCompaction", "listChats", "searchChats", "queryChats", "chatStats",
		"remember", "recall", "update", "link", "forget", "memoryProgress",
		"createPlan", "editPlan", "buildPlan", "addTodo", "todoList", "checkTodo", "removeTodo", "checkPlan", "deletePlan",
		"shell", "readFile", "readBigMedia", "readVideo", "transcribeVideo", "generateImage", "listImageModels", "generateVideo", "listVideoModels", "cropImage", "createWidget", "listWidgets", "exportMedia", "analyzePDFFast", "analyzePDFFull", "readPDFPage", "readPDFPages", "searchInPDF", "extractPDFImages", "annotatePDF", "editPDFPages", "mergePDFs", "deletePDFPages", "editFile", "find", "listDir", "tree", "subagent", "fetchWeb", "webSearch",
		"deepResearch", "researchStatus", "cloakBrowser", "httpRequest", "stat", "copyFile", "createDir", "languageServer", "fileLock", "virtualization", "requestSecret", "ssh",
		"searchTools", "orchestrate", "settings", "customizeUI", "switchMode", "listSubAgents", "activeRuns", "runLogs":
		return true
	default:
		_, visual := visualToolByName(name)
		return visual
	}
}

func isSkillToolName(name string) bool {
	return name == "loadSkill" || name == "searchSkill" || name == "installSkill"
}

func modeAllowed(env *Env, mode, tool string) bool {
	if tool == "shell" {
		return env != nil && env.AllowDeferredTools && env.ParentToolName == "orchestrate" && normalizeMode(mode) == "agent"
	}
	if tool == "cloakBrowser" {
		return env != nil && env.AllowDeferredTools && normalizeMode(mode) == "agent"
	}
	if IsUniversalTool(tool) {
		return true
	}
	if env != nil && env.AllowDeferredTools {
		if mcpToolAllowed(env, tool) {
			return true
		}
		switch tool {
		case "searchTools", "orchestrate", "settings", "customizeUI", "switchMode", "subagent", "activeRuns", "runLogs":
			return false
		default:
			return isInternalToolName(tool) || isSkillToolName(tool)
		}
	}
	m := normalizeMode(mode)
	switch m {
	case "agent":
		switch tool {
		case "searchTools", "orchestrate", "settings", "customizeUI", "switchMode", "loadSkill", "searchSkill", "installSkill", "subagent", "listSubAgents", "activeRuns", "runLogs":
			return true
		default:
			if isPlanTool(tool) {
				return planAllowed(env, tool)
			}
			return false
		}
	case "chat":
		switch tool {
		case "fetchWeb", "webSearch", "settings", "customizeUI", "switchMode", "deepResearch", "researchStatus":
			return true
		default:
			return isSavedChatsTool(tool) || isMemoryTool(tool)
		}
	default:
		return false
	}
}

func rejectMode(tool, mode string) error {
	err := fmt.Errorf("tool %s not available in %s mode", tool, normalizeMode(mode))
	if isSavedChatsTool(tool) || isMemoryTool(tool) {
		err = fmt.Errorf("%w outside orchestrate: call sdk.%s in a script", err, strings.ToUpper(tool[:1])+tool[1:])
	}
	logging.Log(logging.WARNING_LOG_LEVEL, "tool rejected: wrong session mode", logging.LogOptions{Params: map[string]any{"tool": tool, "mode": mode}})
	return err
}

func dispatchInternal(ctx context.Context, env *Env, mode string, inv tooling.Invocation) (any, error) {
	if !modeAllowed(env, mode, inv.Name) {
		return nil, rejectMode(inv.Name, mode)
	}
	switch inv.Name {
	case "docsRetrieval":
		return execDocsRetrieval(env, inv.Args)
	case "readChat":
		return execReadChat(ctx, inv.Args)
	case "searchCompaction":
		return execSearchCompaction(ctx, env, inv.Args)
	case "listChats", "searchChats", "queryChats", "chatStats":
		return execSavedChats(ctx, env, inv)
	case "remember", "recall", "update", "link", "forget", "memoryProgress":
		return execMemory(ctx, env, inv)
	case "createPlan":
		return execCreatePlan(env, inv.Args)
	case "editPlan":
		return execEditPlan(env, inv.Args)
	case "buildPlan":
		return execBuildPlan(env, inv.Args)
	case "addTodo":
		return execAddTodo(env, inv.Args)
	case "todoList":
		return execTodoList(env, inv.Args)
	case "checkTodo":
		return execCheckTodo(env, inv.Args)
	case "removeTodo":
		return execRemoveTodo(env, inv.Args)
	case "checkPlan":
		return execCheckPlan(env, inv.Args)
	case "deletePlan":
		return execDeletePlan(env, inv.Args)
	case "shell":
		return execShell(ctx, env, inv.Args)
	case "analyzePDFFast":
		return execAnalyzePDF(ctx, env, inv.Args, 25)
	case "analyzePDFFull":
		return execAnalyzePDF(ctx, env, inv.Args, 0)
	case "readPDFPage":
		return execReadPDFPages(ctx, env, inv.Args, true)
	case "readPDFPages":
		return execReadPDFPages(ctx, env, inv.Args, false)
	case "editPDFPages", "mergePDFs", "deletePDFPages":
		return execEditPDF(ctx, env, inv.Args, inv.Name)
	case "annotatePDF":
		return execAnnotatePDF(ctx, env, inv.Args)
	case "extractPDFImages":
		return execExtractPDFImages(ctx, env, inv.Args)
	case "searchInPDF":
		return execSearchInPDF(ctx, env, inv.Args)
	case "readBigMedia":
		return execReadBigMedia(ctx, env, inv.Args)
	case "readVideo":
		return execReadVideo(ctx, env, inv.Args)
	case "transcribeVideo":
		return execTranscribeVideo(ctx, env, inv.Args)
	case "generateImage":
		return execGenerateImage(ctx, env, inv.Args)
	case "generateVideo":
		return execGenerateVideo(ctx, env, inv.Args)
	case "listVideoModels":
		return execListVideoModels(ctx, env, inv.Args)
	case "listImageModels":
		return execListImageModels(ctx, env, inv.Args)
	case "cropImage":
		return execCropImage(ctx, env, inv.Args)
	case "createWidget":
		return execCreateWidget(ctx, env, inv.Args)
	case "listWidgets":
		return execListWidgets(ctx, env, inv.Args)
	case "exportMedia":
		return execExportMedia(ctx, env, inv.Args)
	case "readFile":
		return execReadFile(env, inv.Args)
	case "find":
		return execFind(ctx, env, inv.Args)
	case "languageServer":
		return execLanguageServer(ctx, env, inv.Args)
	case "virtualization":
		return execVirtualization(ctx, env, inv)
	case "ssh":
		return execSSH(ctx, env, inv)
	case "requestSecret":
		return execRequestSecret(ctx, env, inv.Args)
	case "fileLock":
		return execFileLock(ctx, env, inv.Args)
	case "listDir":
		return execListDir(env, inv.Args)
	case "tree":
		return execTree(env, inv.Args)
	case "editFile":
		paths, err := editInvocationPaths(env, inv.Args)
		if err != nil {
			return nil, err
		}
		return withFileEdit(ctx, env, paths, func() (any, error) { return execEditFile(env, inv.Args) })
	case "subagent":
		return execSubagent(ctx, env, inv.Args)
	case "cloakBrowser":
		return execCloakBrowser(ctx, env, inv.Args)
	case "fetchWeb":
		return execFetchWeb(ctx, env, inv.Args)
	case "httpRequest":
		return execHTTPRequest(ctx, env, inv.Args)
	case "stat":
		return execStat(env, inv.Args)
	case "createDir":
		return execCreateDir(env, inv.Args)
	case "copyFile":
		paths, err := copyInvocationPaths(env, inv.Args)
		if err != nil {
			return nil, err
		}
		return withFileEdit(ctx, env, paths, func() (any, error) { return execCopyFile(env, inv.Args) })
	case "webSearch":
		return execWebSearch(ctx, env, inv.Args)
	case "deepResearch":
		return execDeepResearch(ctx, env, inv.Args)
	case "researchStatus":
		return execResearchStatus(env, inv.Args)
	case "searchTools":
		return execSearchTools(ctx, env, inv.Args)
	case "orchestrate":
		return execOrchestrate(ctx, env, inv.Args)
	case "settings":
		return execSettings(ctx, env, inv.Args, toolCallLogParams(env, mode, inv))
	case "customizeUI":
		return execCustomizeUI(ctx, inv.Args)
	case "switchMode":
		return execSwitchMode(ctx, env, inv.Args)
	case "activeRuns":
		return execActiveRuns(ctx, env, inv.Args)
	case "runLogs":
		return execRunLogs(env, inv.Args)
	case "listSubAgents":
		return execListSubAgents(env, inv.Args)
	default:
		if tool, ok := visualToolByName(inv.Name); ok {
			return execVisual(env, tool, inv.Args)
		}
		err := fmt.Errorf("unknown tool %q", inv.Name)
		logging.Log(logging.WARNING_LOG_LEVEL, "unknown tool", logging.LogOptions{Params: map[string]any{"tool": inv.Name}})
		return nil, err
	}
}

func dispatchExternal(ctx context.Context, env *Env, mode string, inv tooling.Invocation) (any, error) {
	if isSkillToolName(inv.Name) {
		return dispatchSkill(ctx, env, mode, inv)
	}
	if env.MCP != nil && env.MCP.HasTool(inv.Name) {
		if !modeAllowed(env, mode, inv.Name) {
			return nil, rejectMode(inv.Name, mode)
		}
		if err := checkProtectedMCPArguments(env.ProjRoot, inv.Args); err != nil {
			return nil, err
		}
		return env.MCP.CallTool(ctx, inv.Name, inv.Args)
	}
	err := fmt.Errorf("unknown tool %q", inv.Name)
	logging.Log(logging.WARNING_LOG_LEVEL, "unknown tool", logging.LogOptions{Params: map[string]any{"tool": inv.Name}})
	return nil, err
}

func dispatchSkill(ctx context.Context, env *Env, mode string, inv tooling.Invocation) (any, error) {
	if !modeAllowed(env, mode, inv.Name) {
		return nil, rejectMode(inv.Name, mode)
	}
	switch inv.Name {
	case "installSkill":
		return execInstallSkill(ctx, env, inv.Args)
	case "loadSkill":
		return execLoadSkill(env, inv.Args)
	case "searchSkill":
		return execSearchSkill(env, inv.Args)
	default:
		err := fmt.Errorf("unknown tool %q", inv.Name)
		logging.Log(logging.WARNING_LOG_LEVEL, "unknown tool", logging.LogOptions{Params: map[string]any{"tool": inv.Name}})
		return nil, err
	}
}
