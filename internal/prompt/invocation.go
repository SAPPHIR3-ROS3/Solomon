package prompt

import (
	"strings"
)

func AnonymizeNativeToolInvocationSyntax() string {
	return strings.TrimSpace(`Native function calling: use the API tool/functions exposed for this session (names and JSON schemas match the tools below). Every tool call must include a non-empty, non-whitespace string "intent" argument describing why it is being made; otherwise Solomon will reject the call and will not execute it. Use API tool_calls only; do not emit standalone Tool: lines in assistant text as tool invocations.`)
}

func ExternalToolBridgeInvocationSyntax() string {
	return strings.TrimSpace(`Cursor proxy: invoke Solomon tools via native API tool_calls (function calling) only. Tool names and JSON argument schemas match ## Available tools below. Do not emit <tool_calls> XML blocks, Tool: lines, markdown pseudo-calls, or plain-text tool narration — only API tool_calls execute on the host. Never use Cursor IDE built-ins (Read, StrReplace, Shell, Task, …).

Rules:
- Native entry tools: orchestrate, activeRuns, runLogs, searchTools, subagent, listSubAgents, switchMode, searchSkill, loadSkill, installSkill, docsRetrieval, readChat, searchCompaction, and buildPlan while a planning session is active.
- Use exact tool names from ## Available tools below.
- Optional brief prose may precede tool_calls; do not describe a tool call in text instead of invoking it.
- Workspace read/edit/shell/find work: call searchTools when unsure which deferred SDK to use, then orchestrate (package main, import "sdk" only).
- subagent is a native tool_call only — never invoke it inside orchestrate scripts.
- Deferred tools (readFile, editFile, shell, find, plan tools, …) are for orchestrate SDK use only — never direct native tool_calls.
- Connected MCP schemas are discovered through searchTools and invoked only from orchestrate as sdk.mcp.<tool>(intent, args); never emit MCP.* calls as direct native tools.

` + NativeToolInvocationSyntax(false))
}

func ExternalToolBridgeChatInvocationSyntax() string {
	return strings.TrimSpace(`Cursor proxy: invoke chat tools via native API tool_calls (function calling) only. Tool names and JSON argument schemas match ## Available tools below. Do not emit Cursor IDE built-ins, <tool_calls> XML blocks, Tool: lines, markdown pseudo-calls, or plain-text tool narration — only API tool_calls execute on the host.

Rules:
- Chat native tools: docsRetrieval, readChat, searchCompaction, listChats, searchChats, queryChats, chatStats, fetchWeb, webSearch, deepResearch, researchStatus, and switchMode.
- Chat has no direct workspace read, edit, shell, find, plan, skill, subagent, or MCP tool surface.
- Use switchMode to move to agent mode before workspace implementation; after the switch, follow the agent/orchestrate workflow.
- Use exact tool names from ## Available tools below.

` + NativeToolInvocationSyntax(false))
}

func NativeToolInvocationSyntax(legacyFallbackEnabled bool) string {
	first := "Native function calling: use the API tool/functions exposed for this session (names and JSON schemas match the tools below). Every tool call must include a non-empty, non-whitespace string \"intent\" argument describing why it is being made; otherwise Solomon will reject the call and will not execute it. Use API tool_calls only; do not emit standalone Tool: lines in assistant text unless legacy text fallback is explicitly enabled for this chat."
	if !legacyFallbackEnabled {
		first = "Native function calling: use the API tool/functions exposed for this session (names and JSON schemas match the tools below). Every tool call must include a non-empty, non-whitespace string \"intent\" argument describing why it is being made; otherwise Solomon will reject the call and will not execute it. Use API tool_calls only; do not emit standalone Tool: lines in assistant text as tool invocations."
	}
	return strings.TrimSpace(first + `

The harness may echo executed calls as lines like:

Tool: TOOL_NAME({JSON_OBJECT})

for readability after execution; those echoes are not a substitute for native tool_calls when the API supports them.
`)
}

func LegacyOnlyToolInvocationSyntax(planningActive bool) string {
	return strings.TrimSpace(`
Legacy text tools force is ON. Native API tool_calls are disabled; you must invoke every tool via XML (no function calling):
` + legacyToolInvocationSyntaxBody(planningActive))
}

func LegacyOnlyChatToolInvocationSyntax() string {
	return strings.TrimSpace(`
Legacy text tools force is ON. Native API tool_calls are disabled; you must invoke every available chat tool via XML (no function calling):
` + legacyToolInvocationSyntaxCommon() + legacyToolInvocationSyntaxExamplesChat())
}

func LegacyToolInvocationSyntaxAppend(planningActive bool) string {
	return strings.TrimSpace(`
Optional legacy text tools are enabled: you may invoke tools with native API tool_calls (preferred) or wrap invocations in XML when helpful:
` + legacyToolInvocationSyntaxBody(planningActive))
}

func LegacyChatToolInvocationSyntaxAppend() string {
	return strings.TrimSpace(`
Optional legacy text tools are enabled: you may invoke available chat tools with native API tool_calls (preferred) or wrap invocations in XML when helpful:
` + legacyToolInvocationSyntaxCommon() + legacyToolInvocationSyntaxExamplesChat())
}

func ToolInvocationSyntaxSection(legacyEnabled, legacyForced, planningActive bool) string {
	if legacyForced {
		return LegacyOnlyToolInvocationSyntax(planningActive)
	}
	if legacyEnabled {
		return strings.TrimSpace(NativeToolInvocationSyntax(true) + "\n\n" + LegacyToolInvocationSyntaxAppend(planningActive))
	}
	return ""
}

func legacyToolInvocationSyntaxCommon() string {
	return `

Preferred wrapper (Solomon canonical):

<tool_calls>
<tool name="TOOL_NAME">
<intent>brief purpose</intent>
<args>{"key":"value"}</args>
</tool>
</tool_calls>

Also accepted (normalized automatically before execution):
- Qwen-style JSON in tags: <tool_call>{"name":"TOOL_NAME","arguments":{...}}</tool_call>
- Glaive-style: <functioncall>{"name":"TOOL_NAME","arguments":{...}}</functioncall>
- Mixed Solomon + misspelled closers: use <tool name="..."> with <args>{...}</args> and close with </tool> (not </tool_call>); do not nest <tool_call> around <tool name="...">.

Rules:
- In the skeleton above, TOOL_NAME is syntax only, not a callable tool; substitute an exact name from ## Available tools below (never emit the literal string TOOL_NAME).
- Solomon parses tool XML only from your main assistant response text, not from reasoning or thinking. You may plan tool use there, but only XML in the response body is executed.
- Use exactly one tool-invocation region per assistant reply that calls tools (prefer one <tool_calls> wrapper).
- Put optional prose before the block; do not emit text after the closing tag (</tool_calls> or last </tool> / </tool_call>).
- Each <args> must be a valid JSON object matching the tool schema (for JSON-in-<tool_call>, put arguments in the "arguments" or "args" field).
- Every tool invocation requires a non-empty, non-whitespace intent: use the <intent> element in the canonical wrapper, or an "intent" string inside JSON arguments for the alternate JSON forms. Otherwise Solomon will reject the invocation and will not execute it.
- Multiple tools: include multiple <tool> entries (or multiple <tool_call> JSON objects) in order of execution.
`
}

func legacyToolInvocationSyntaxExamplesPlan() string {
	return `
Examples (PLAN):
<tool_calls>
<tool name="createPlan">
<intent>Create the implementation plan</intent>
<args>{"name": "feature.md", "goal": "Implement the requested feature"}</args>
</tool>
</tool_calls>

Examples (PLAN):
<tool_calls>
<tool name="editPlan">
<intent>Reorder first step</intent>
<args>{"name": "feature.md", "old": "## Steps\n1. A", "new": "## Steps\n1. B"}</args>
</tool>
</tool_calls>
`
}

func legacyToolInvocationSyntaxExamplesChat() string {
	return `
Examples (CHAT):
<tool_calls>
<tool name="docsRetrieval">
<intent>Find the relevant documentation</intent>
<args>{"query": "configuration"}</args>
</tool>
</tool_calls>

Examples (CHAT):
<tool_calls>
<tool name="webSearch">
<intent>Find current information</intent>
<args>{"query": "latest project release"}</args>
</tool>
</tool_calls>

Examples (CHAT):
<tool_calls>
<tool name="fetchWeb">
<intent>Inspect the referenced web page</intent>
<args>{"url": "https://example.com"}</args>
</tool>
</tool_calls>

Examples (CHAT):
<tool_calls>
<tool name="deepResearch">
<intent>Start background research</intent>
<args>{"query": "compare the available approaches"}</args>
</tool>
</tool_calls>
`
}

func legacyToolInvocationSyntaxExamplesDeferred() string {
	return `
Examples (DEFERRED TOOLS):
<tool_calls>
<tool name="readFile">
<intent>Inspect the requested source file</intent>
<args>{"path": "cmd/app/main.go"}</args>
</tool>
</tool_calls>

Examples (DEFERRED TOOLS):
<tool_calls>
<tool name="shell">
<intent>Run full test suite</intent>
<args>{"command": "go test ./..."}</args>
</tool>
</tool_calls>

Examples (DEFERRED TOOLS):
<tool_calls>
<tool name="editFile">
<intent>Fix variable name</intent>
<args>{"path": "cmd/app/main.go", "oldString": "foo", "newString": "bar"}</args>
</tool>
</tool_calls>

Examples (DEFERRED TOOLS):
<tool_calls>
<tool name="editFile">
<intent>Remove obsolete helper</intent>
<args>{"path": "internal/legacy/helper.go", "delete": true}</args>
</tool>
</tool_calls>

Examples (DEFERRED TOOLS):
<tool_calls>
<tool name="find">
<intent>Find Go files in the workspace</intent>
<args>{"pattern": "**/*.go", "files": true}</args>
</tool>
</tool_calls>

Examples (DEFERRED TOOLS):
<tool_calls>
<tool name="find">
<intent>Find the tool registration code</intent>
<args>{"pattern": "RegisterTool", "files": false, "pathGlob": "*.go"}</args>
</tool>
</tool_calls>

Examples (DEFERRED TOOLS, multiple tools):
<tool_calls>
<tool name="shell">
<intent>Run unit tests</intent>
<args>{"command": "go test ./internal/..."}</args>
</tool>
<tool name="readFile">
<intent>Inspect config</intent>
<args>{"path": "config.toml"}</args>
</tool>
</tool_calls>
`
}

func legacyToolInvocationSyntaxBody(planningActive bool) string {
	if planningActive {
		return legacyToolInvocationSyntaxCommon() + legacyToolInvocationSyntaxExamplesPlan()
	}
	return legacyToolInvocationSyntaxCommon() + legacyToolInvocationSyntaxExamplesDeferred()
}
