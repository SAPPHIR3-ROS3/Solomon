package tools

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/llm/images"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/logging"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/mediaartifact"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/sandbox/compile"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/tooling"
	"github.com/openai/openai-go/v2"
)

func signatureOrchestrate(source, intent string) {}

type orchestrateArgs struct {
	Source          string
	Intent          string
	RunInBackground bool
	Timeout         time.Duration
}

func orchestrateOpenAI(permissions string) openai.ChatCompletionToolUnionParam {
	return nativeToolUnion("orchestrate", "Run a Go orchestration script (package main) that calls deferred Solomon tools via the sandbox SDK. Use searchTools for exact SDK signatures before writing the script. SDK helpers include file reads/edits, Find/Glob/Grep, ListDir/Tree, Shell, web/docs/research, plan helpers, and connected MCP tools through sdk.mcp.<tool>(intent, args). sdk.Parallel runs independent work in concurrent branches; search \"parallel\" for its contract. Scripts run in WASM: use sdk.Shell for shell commands (not os/exec). sdk.Shell returns (string, error) — assign output to a variable and fmt.Println it; bare sdk.Shell calls do not appear in the tool result. Read/transform/write files via SDK — do not paste large bodies with backticks into Go raw strings. Only fmt.Print/Println/Printf in main() is captured in the tool result output field. Compile failures return error_type=compile_error with source_hash, attempt, max_attempts, and retryable; do not repeat an identical source after a compile failure. By default the call waits for the script; a script still running after about 60 seconds moves to the background and the call returns its runId, partial output and the calls in progress. Set run_in_background true for long work that does not block you: the call returns a runId at once and the result is delivered to you when the script ends. Do not wait for a background script or poll it: go on with other work, or end your answer and you are called again with its result. When the user writes in the meantime, the progress of the script comes with the message. Use activeRuns only to stop it and runLogs only for output you need and do not have. In Go, := requires at least one new variable in the current scope; use = to reassign existing variables, or separate repeated operations into blocks."+permissions, map[string]any{
		"source":            map[string]any{"type": "string", "description": "Complete Go source: package main, import sandbox SDK via import \"sdk\", func main(); use the exact signatures returned by searchTools"},
		"intent":            map[string]any{"type": "string", "description": "Brief phrase describing what this script does"},
		"run_in_background": map[string]any{"type": "boolean", "description": "Return a runId at once and keep the script running; its result is delivered when it ends"},
		"timeout_minutes":   map[string]any{"type": "integer", "minimum": 1, "maximum": int(maxScriptTimeout.Minutes()), "description": "Limit for the whole script, default 30. Waiting for approvals is not counted"},
	}, []string{"source", "intent"})
}

var orchestrateDump = toolDump{"orchestrate", "Run multi-tool Go scripts compiled to WASM. Import sandbox SDK via import \"sdk\" only and use the exact signatures from searchTools. Helpers include ReadFile, ReadFileLines, ReplaceInFile, WriteFile, DeleteFile, RenameFile, Find/Glob/Grep, ListDir/Tree, Shell (not os/exec), WebSearch, FetchWeb, DocsRetrieval, plan and research helpers, plus connected MCP tools through sdk.mcp.<tool>(intent, args). sdk.Parallel runs independent work in concurrent branches. Do not embed markdown backticks in Go raw strings — ReadFile/transform/WriteFile instead. sdk.Shell returns (string, error): assign to a variable and fmt.Println it — bare calls are invisible in the tool result. Compile failures include source_hash and retry metadata; fix the source and do not repeat an identical failed script. Use = when reassigning existing variables; := requires a new variable in the current scope. Put repeated operations in separate blocks when reusing local names. Only fmt.Print/Println/Printf in main() is captured in the tool result output field.", signatureOrchestrate}

func execOrchestrate(ctx context.Context, env *Env, raw json.RawMessage) (any, error) {
	a, err := parseOrchestrateArgs(raw)
	if err != nil {
		return nil, err
	}
	if env == nil {
		return nil, fmt.Errorf("orchestrate: runtime environment unavailable")
	}
	if a.RunInBackground && env.Inbox == nil {
		return nil, fmt.Errorf("orchestrate: run_in_background is not available in this session")
	}
	cacheDir, _ := compile.CacheDir()
	var mcpTools []compile.MCPToolBinding
	if env.MCP != nil {
		for _, tool := range env.MCP.Catalog() {
			mcpTools = append(mcpTools, compile.MCPToolBinding{
				ExposedName: tool.Name,
				ServerName:  tool.Server,
				ToolName:    tool.Tool,
				Schema:      tool.Schema,
			})
		}
	}
	wasm, err := compile.BuildWASM(compile.Options{Source: a.Source, CacheDir: cacheDir, MCPTools: mcpTools})
	if err != nil {
		logging.Log(logging.WARNING_LOG_LEVEL, "orchestrate compile failed", logging.LogOptions{Params: map[string]any{"err": err.Error()}})
		return orchestrateCompileErrorResult(a.Source, err), nil
	}
	return startScript(ctx, env, wasm, a)
}

func parseOrchestrateArgs(raw json.RawMessage) (orchestrateArgs, error) {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		return orchestrateArgs{}, err
	}
	a := orchestrateArgs{Timeout: defaultScriptTimeout}
	for name, target := range map[string]*string{"source": &a.Source, "intent": &a.Intent} {
		if value, ok := fields[name]; ok {
			if err := json.Unmarshal(value, target); err != nil {
				return orchestrateArgs{}, err
			}
		}
	}
	a.RunInBackground, _ = ParseJSONBool(fields["run_in_background"])
	if value, ok := fields["timeout_minutes"]; ok {
		var minutes int
		if err := json.Unmarshal(value, &minutes); err != nil || minutes < 1 || minutes > int(maxScriptTimeout.Minutes()) {
			return orchestrateArgs{}, fmt.Errorf("orchestrate: timeout_minutes must be between 1 and %d", int(maxScriptTimeout.Minutes()))
		}
		a.Timeout = time.Duration(minutes) * time.Minute
	}
	return a, nil
}

func orchestrateCompileErrorResult(source string, err error) map[string]any {
	hash := sha256.Sum256([]byte(source))
	return map[string]any{
		"ok":            false,
		"error_type":    "compile_error",
		"phase":         "compile",
		"compile_error": err.Error(),
		"source_hash":   hex.EncodeToString(hash[:]),
		"retryable":     true,
	}
}

func orchestrateHostCall(ctx context.Context, env *Env, inv tooling.Invocation, collect func([]images.Attachment)) (json.RawMessage, error) {
	hostEnv := *env
	hostEnv.AllowDeferredTools = true
	hostEnv.ParentToolName = "orchestrate"
	result, err := Exec(ctx, &hostEnv, "agent", inv)
	if err != nil {
		return nil, err
	}
	result, attachments := images.TakeToolAttachments(result)
	attachments = mediaartifact.Capture(result, env.ProjRoot, attachments)
	if collect != nil && len(attachments) > 0 {
		collect(attachments)
	}
	return json.Marshal(result)
}

func deferredExecMode(env *Env) string {
	if env.CurrentMode != nil {
		if m := env.CurrentMode(); m != "" {
			return m
		}
	}
	return "agent"
}
