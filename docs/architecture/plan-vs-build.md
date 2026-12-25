# Session modes: agent and chat

## Purpose

`Runtime.Mode` is either **`agent`** (default) or **`chat`**. It switches the native tool surface and the system prompt template.

## Modes

| Mode | Set by | Native tools (OpenAI) |
|------|--------|------------------------|
| **`agent`** | `/agent`, default (`NewRuntime`) | `searchTools`, `orchestrate`, `activeRuns`, `runLogs`, `subagent`, `listSubAgents`, skills, research, `switchMode`, `docsRetrieval` |
| **`chat`** | `/chat` | `fetchWeb`, `webSearch`, research, `switchMode`, `docsRetrieval` |

Connected MCP tools are deferred in agent mode. Use `searchTools` for their schemas, then invoke them from `orchestrate` as `sdk.mcp.<tool>(intent, args)`. Resources and prompts remain host-managed through the MCP manager API. See [`toolParams`](../../internal/agent/runtime/mcp.go), [`modeAllowed`](../../internal/agent/tools/exec.go).

Deep research follows the same distinction: chat receives `deepResearch` and
`researchStatus` as native tools, while agent mode discovers their deferred
forms and runs them through `orchestrate`. The job itself is shared and
asynchronous across both modes; see [Deep research](research.md).

**Planning** is not a separate mode: `Session.PlanningActive` (set when a plan is created via plan tools) appends native plan tools until cleared.

## Deferred tools (orchestrate)

Filesystem, shell, and most plan tools are **deferred** in agent mode. The model uses **`searchTools`** to discover them and **`orchestrate`** to run Go scripts that call the sandbox SDK (`internal/sandbox/sdk`). **`subagent` is excluded** from the deferred catalog and cannot run inside orchestrate scripts; invoke it as a **native** tool_call.

`AllowDeferredTools` on the tool env (set by orchestrate host) allows deferred handlers without exposing them in the API tool list.

Every invocation entering `tools.Exec` emits lifecycle records through Solomon's internal logging system. Calls made by a native tool, including each SDK call inside `orchestrate`, carry the parent tool and parent call ID, intent, deferred/native scope, duration, and outcome; raw argument payloads are intentionally not logged.

## Parallel branches

`sdk.Parallel(n, fn)` runs `fn(i)` for `i` from 0 to n-1 as concurrent branches, with at most 8 active and up to 256 in total. WASM instances cannot be cloned, so every branch is a new instance of the same compiled module. It replays the script from the start, answering each SDK call from the main script's recorded results without running the tool again. When it reaches the `sdk.Parallel` call it receives its branch index, runs `fn(i)`, reports the JSON-encoded result and exits. Replay works because the sandbox gives scripts fake clocks and a deterministic random source. A branch whose calls differ from the recording fails with a divergence error.

Each branch has its own error, so a failure or panic does not stop the others. Branch output is muted during replay; after the fork it is collected and appended to the script output as `[branch i]`. Branches cannot call `sdk.Parallel`. The script and its branches share one time limit, 30 minutes unless the call sets another, and time spent waiting for approvals is not counted. See [Background runs](background-runs.md). Stopping the turn kills the worker process together with every branch and in-flight call. Using `sdk.Parallel` raises the tool call cap from 256 to 1024. Every instance is limited to 1 GiB of memory.

Branches do not share Go memory. The `sdk.Shared*` helpers keep JSON values in the worker: `SharedSet`, `SharedGet`, `SharedDelete`, the atomic `SharedUpdate`, and explicit per-key `SharedLock`/`SharedUnlock` served in arrival order. A branch's locks are released when it ends, and the main script must release its own before calling `sdk.Parallel`.

The worker reads its pipe in one goroutine and routes tool responses to the waiting call by request ID, ignoring stale ones. The parent executes tool requests concurrently and tags each with its branch; SDK call IDs are `<call>/sdk/<k>` for the main script and `<call>/sdk/b<i>/<k>` for branch `i`.

## Legacy XML tools

When `[tools].legacy` is enabled, deferred tool names are also allowed via `<tool_calls>` XML. With `legacy_force`, the deferred tool dump is appended to the agent system prompt and native API tool schemas are omitted.

## Packages and files

| File | Role |
|------|------|
| `internal/agent/tools/params.go` | `NativeToolParams(mode)` |
| `internal/agent/tools/exec.go` | Mode guards; `AllowDeferredTools` for orchestrate host |
| `internal/agent/tools/orchestrate.go` | Compile + worker IPC |
| `internal/agent/tools/search_tools.go` | Deferred catalog search |
| `internal/agent/tools/switch_mode.go` | Mode switch tool |
| `internal/agent/runtime/core.go` | `systemPrompt` → `RenderAgent` / `RenderChat` |
| `internal/agent/runtime/mcp.go` | Plan tools when `PlanningActive` |
| `internal/sandbox/` | SDK, compile, worker, wazero host |
| `internal/prompt/templates/agent.tmpl`, `chat.tmpl` | System prompts |

## See also

- [Native tools](native-tools.md)
- [Checkpoints](checkpoints.md)
- [Agent turn pipeline](agent-turn-pipeline.md)
