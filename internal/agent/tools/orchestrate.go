package tools

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"sync"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/isolation"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/llm/images"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/logging"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/mediaartifact"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/sandbox/compile"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/sandbox/parent"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/tooling"
	"github.com/openai/openai-go/v2"
)

func signatureOrchestrate(source, intent string) {}

type orchestrateArgs struct {
	Source string `json:"source"`
	Intent string `json:"intent"`
}

func orchestrateOpenAI() openai.ChatCompletionToolUnionParam {
	return nativeToolUnion("orchestrate", "Run a Go orchestration script (package main) that calls deferred Solomon tools via the sandbox SDK. Use searchTools for exact SDK signatures before writing the script. SDK helpers include file reads/edits, Find/Glob/Grep, ListDir/Tree, Shell, web/docs/research, plan helpers, and connected MCP tools through sdk.mcp.<tool>(intent, args). sdk.Parallel runs independent work in concurrent branches; search \"parallel\" for its contract. Scripts run in WASM: use sdk.Shell for host commands (not os/exec). sdk.Shell returns (string, error) — assign output to a variable and fmt.Println it; bare sdk.Shell calls do not appear in the tool result. Read/transform/write files via SDK — do not paste large bodies with backticks into Go raw strings. Only fmt.Print/Println/Printf in main() is captured in the tool result output field. Compile failures return error_type=compile_error with source_hash, attempt, max_attempts, and retryable; do not repeat an identical source after a compile failure. In Go, := requires at least one new variable in the current scope; use = to reassign existing variables, or separate repeated operations into blocks.", map[string]any{
		"source": map[string]any{"type": "string", "description": "Complete Go source: package main, import sandbox SDK via import \"sdk\", func main(); use the exact signatures returned by searchTools"},
		"intent": map[string]any{"type": "string", "description": "Brief phrase describing what this script does"},
	}, []string{"source", "intent"})
}

func appendOrchestrateDump(b *dumpBuilder) error {
	sig, err := tooling.FuncSignature(signatureOrchestrate)
	if err != nil {
		return err
	}
	b.addBlock("orchestrate", "Run multi-tool Go scripts compiled to WASM. Import sandbox SDK via import \"sdk\" only and use the exact signatures from searchTools. Helpers include ReadFile, ReadFileLines, ReplaceInFile, WriteFile, DeleteFile, RenameFile, Find/Glob/Grep, ListDir/Tree, Shell (not os/exec), WebSearch, FetchWeb, DocsRetrieval, plan and research helpers, plus connected MCP tools through sdk.mcp.<tool>(intent, args). sdk.Parallel runs independent work in concurrent branches. Do not embed markdown backticks in Go raw strings — ReadFile/transform/WriteFile instead. sdk.Shell returns (string, error): assign to a variable and fmt.Println it — bare calls are invisible in the tool result. Compile failures include source_hash and retry metadata; fix the source and do not repeat an identical failed script. Use = when reassigning existing variables; := requires a new variable in the current scope. Put repeated operations in separate blocks when reusing local names. Only fmt.Print/Println/Printf in main() is captured in the tool result output field.", sig)
	return nil
}

func execOrchestrate(ctx context.Context, env *Env, raw json.RawMessage) (any, error) {
	var a orchestrateArgs
	if err := json.Unmarshal(raw, &a); err != nil {
		return nil, err
	}
	if env == nil {
		return nil, fmt.Errorf("orchestrate: runtime environment unavailable")
	}
	cacheDir, _ := compile.CacheDir()
	var mcpTools []compile.MCPToolBinding
	if env.MCP != nil {
		for _, tool := range env.MCP.Catalog() {
			mcpTools = append(mcpTools, compile.MCPToolBinding{
				ExposedName: tool.Name,
				ServerName:  tool.Server,
				ToolName:    tool.Tool,
			})
		}
	}
	wasm, err := compile.BuildWASM(compile.Options{Source: a.Source, CacheDir: cacheDir, MCPTools: mcpTools})
	if err != nil {
		logging.Log(logging.WARNING_LOG_LEVEL, "orchestrate compile failed", logging.LogOptions{Params: map[string]any{"err": err.Error()}})
		return orchestrateCompileErrorResult(a.Source, err), nil
	}
	var calls []orchestrateCall
	var callsMu sync.Mutex
	sequence := map[int]int{}
	var eventsMu sync.Mutex
	var attachments []images.Attachment
	var attachmentsMu sync.Mutex
	ctx, closeShellBatch := isolation.BeginShellBatch(ctx)
	defer closeShellBatch()
	done, err := parent.RunGlobal(ctx, wasm, deferredExecMode(env), func(ctx context.Context, name string, args json.RawMessage) (json.RawMessage, error) {
		branch := parent.Branch(ctx)
		callsMu.Lock()
		index := len(calls)
		sequence[branch]++
		call := orchestrateCall{ID: fmt.Sprintf("%s/sdk/%d", env.ParentToolCallID, sequence[branch]), Name: name, Arguments: args}
		if branch > 0 {
			call.Branch = new(int)
			*call.Branch = branch - 1
			call.ID = fmt.Sprintf("%s/sdk/b%d/%d", env.ParentToolCallID, branch-1, sequence[branch])
		}
		inv := tooling.Invocation{Name: name, Args: args, ToolCallID: call.ID}
		calls = append(calls, call)
		callsMu.Unlock()
		if name != "shell" && env.DeferredToolStart != nil {
			eventsMu.Lock()
			env.DeferredToolStart(inv)
			eventsMu.Unlock()
		}
		result, callErr := orchestrateHostCall(ctx, env, inv, func(imgs []images.Attachment) {
			attachmentsMu.Lock()
			defer attachmentsMu.Unlock()
			attachments = append(attachments, imgs...)
		})
		if callErr != nil {
			result, _ = json.Marshal(map[string]any{"error": callErr.Error()})
		}
		failure := orchestrationCallFailure(name, result, callErr)
		callsMu.Lock()
		calls[index].Result = result
		calls[index].failure = failure
		callsMu.Unlock()
		if name != "shell" && env.DeferredToolResult != nil {
			eventsMu.Lock()
			env.DeferredToolResult(inv, result, callErr)
			eventsMu.Unlock()
		}
		return result, callErr
	})
	if err != nil {
		logging.Log(logging.WARNING_LOG_LEVEL, "orchestrate sandbox run failed", logging.LogOptions{Params: map[string]any{"err": err.Error()}})
		return nil, err
	}
	callsMu.Lock()
	recorded := slices.Clone(calls)
	callsMu.Unlock()
	attachmentsMu.Lock()
	collected := slices.Clone(attachments)
	attachmentsMu.Unlock()
	out := map[string]any{
		"ok":             done.Error == "",
		"tool_calls":     done.ToolCalls,
		"sdk_tool_calls": recorded,
		"duration_ms":    done.DurationMs,
	}
	if strings.TrimSpace(done.Output) != "" {
		out["output"] = done.Output
	}
	if done.Error != "" {
		out["error"] = done.Error
	}
	for _, call := range recorded {
		if call.failure != "" {
			count, _ := out["failed_sdk_calls"].(int)
			out["failed_sdk_calls"] = count + 1
			if count == 0 {
				out["sdk_error"] = call.failure
			}
		}
	}
	if len(collected) > 0 {
		out[images.ToolAttachmentsKey] = collected
		vision, previews := 0, 0
		for _, a := range collected {
			if a.PresentationOnly {
				previews++
			} else {
				vision++
			}
		}
		if vision > 0 {
			out["images_attached"] = vision
		}
		if previews > 0 {
			out["media_previews"] = previews
		}
	}
	return out, nil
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
