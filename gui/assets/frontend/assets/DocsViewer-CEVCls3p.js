import{n as e}from"./rolldown-runtime-sJBDdmOt.js";import{n as t,t as n}from"./jsx-runtime-CjM0bOYA.js";import{a as r,n as i}from"./app~index~DocsViewer-kDhKDywE.js";import{i as a,n as ee,r as te,t as o}from"./vendor~index~DocsViewer-HXOictXl.js";var s;function c(){return(c=e((()=>{s=`# Solomon documentation

The \`docs/\` tree is the single source for Solomon documentation, published independently to the [GitHub Wiki](https://github.com/SAPPHIR3-ROS3/Solomon/wiki) and the [Pages Wiki](https://sapphir3-ros3.github.io/Solomon/wiki/). Edit these source files rather than either generated mirror. See [publishing and local checks](development/wiki.md). Articles are grouped by topic into **portals** (folders). Each portal has an index page; articles end with a **See also** section for cross-links.

## Documentation map

| If you want to… | Start here |
|-----------------|------------|
| Diagnose startup, login or update failures | [Troubleshooting](user-guide/troubleshooting.md) |
| Contribute a change | [Contributing](development/contributing.md) |
| Install Solomon | [Installation and PATH](user-guide/installation.md) |
| First run and REPL basics | [Usage and commands — Quickstart](user-guide/usage-and-commands.md#quickstart) |
| Configure providers, MCP, web search | [Configuration](user-guide/configuration.md) |
| Run or inspect deep research | [Usage — \`/research\`](user-guide/usage-and-commands.md#research) · [Deep research architecture](architecture/research.md) |
| REPL, slash commands, CLI modes | [Usage and commands](user-guide/usage-and-commands.md) |
| Capire cosa si fa dalla GUI o dal terminale | [Interfaccia e terminale](user-guide/interface-and-terminal.md) |
| Find chats, plans, skills, exports on disk | [Data layout](user-guide/data-layout.md) |
| Automate in CI | [Machine output](user-guide/usage-and-commands.md#machine-readable-output---json---jsonl) · [GitHub Actions example](development/ci-github-actions.example.yml) |
| Compare capabilities | [Feature catalog](features.md) |
| What Solomon is and design tenets | [Overview](architecture/overview.md) |
| Contribute or debug internals | [Package index](architecture/package-index.md) · [Agent turn pipeline](architecture/agent-turn-pipeline.md) · [Tests](development/building-and-releases.md#tests-quick-reference) |

Development: [Testing](development/testing.md), [Cookbook](development/cookbook.md), [Recent improvements](development/recent-improvements.md) · Startup flow: [Startup and CLI](architecture/startup-and-cli.md#startup-flow)

## Portals

| Portal | Index | Topics |
|--------|-------|--------|
| **Using Solomon** | [user-guide/README.md](user-guide/README.md) | Configuration, CLI modes, terminal fonts/colors, on-disk layout |
| **Internals & design** | [architecture/README.md](architecture/README.md) | Packages, functions, runtime flows, tools, MCP, deep research |
| **Building & releasing** | [development/README.md](development/README.md) | \`go vet\` / test / build, release workflow |

## Suggested reading paths

**New user**

1. [Installation and PATH](user-guide/installation.md)
2. [Usage and commands — Quickstart](user-guide/usage-and-commands.md#quickstart)
3. [Installation and PATH — PATH setup](user-guide/installation.md#binary-location) — if \`solomon\` is not on PATH after \`go install\`
4. [Configuration](user-guide/configuration.md)
5. [Usage and commands](user-guide/usage-and-commands.md)
6. [Interfaccia e terminale](user-guide/interface-and-terminal.md) — dove trovare ogni operazione
7. [Terminal setup](user-guide/terminal-setup.md) — monospace font and colors
8. [Data layout](user-guide/data-layout.md)

**Backends without native tool calling**

1. [Configuration — \`[tools]\`](user-guide/configuration.md#tools-legacy-xml-tool-calling)
2. [Usage and commands — \`/legacytools\`](user-guide/usage-and-commands.md#legacytools)
3. [Agent turn pipeline — Legacy XML](architecture/agent-turn-pipeline.md#legacy-xml-tool-calling)

**Contributor or debugger**

Start with [Contributing](development/contributing.md) for setup and the pre-PR checklist.

1. [Package index](architecture/package-index.md) — every \`internal/\` and \`cmd/\` package
2. [Overview](architecture/overview.md) — design tenets and dependency graph
3. [Startup and CLI](architecture/startup-and-cli.md)
3. [Agent turn pipeline](architecture/agent-turn-pipeline.md)
4. [Runtime hub](architecture/runtime.md) — debug playbook
5. [Runtime — REPL input](architecture/runtime-repl.md) or [orchestration](architecture/runtime-orchestration.md) as needed
6. [Cursor integration](architecture/cursor-integration.md) — if using or debugging Cursor API provider
7. [Supporting packages](architecture/supporting-packages.md) — auth, tooloutput, updater, instructions
8. Continue through the [architecture portal](architecture/README.md) in listed order
9. [Testing](development/testing.md) and [Cookbook](development/cookbook.md) before landing changes

**CI / automation**

1. [Usage and commands — machine output](user-guide/usage-and-commands.md#machine-readable-output---json---jsonl)
2. [Startup and CLI](architecture/startup-and-cli.md)
3. [GitHub Actions example](development/ci-github-actions.example.yml)

**Maintainer**

1. [Building and releases](development/building-and-releases.md)

## Glossary

| Term | Meaning |
|------|---------|
| **Runtime** | \`internal/agent/runtime.Runtime\` — REPL, turns, persistence, MCP wiring |
| **Session** | \`chatstore.Session\` — messages, checkpoints, images, persisted as JSON under \`~/.solomon/projects/<id>/chats/\` |
| **Project id** | 64-char hex from canonical workspace root (\`project.Resolve\`) |
| **Plan / build mode** | \`Runtime.Mode\` — restricts native tools and system prompt (\`plan\` vs \`build\`) |
| **Legacy tools** | Optional \`[tools].legacy\` / \`legacy_force\` in config — text \`<tool_calls>\` XML when native function calling is missing or unreliable |
| **Slash command** | REPL line starting with \`/\` — handled by \`agent.SlashDispatch\` → \`slash.Dispatch\` → \`commands\` package |
| **APIContent** | Optional \`chatstore.Message\` field: visible transcript text vs payload sent to the LLM (e.g. \`@\` expansion, forced \`/skill:\`) |
| **Cursor sidecar** | Local Node OpenAI proxy for Cursor API provider — [Cursor integration](architecture/cursor-integration.md) |

## Featured articles

- [Feature catalog](features.md) — capabilities ranked by cross-agent fame, plus Solomon-only and distinctive features
- [Configuration](user-guide/configuration.md) — \`config.toml\`, web search, logs, legacy XML tools
- [Deep research](architecture/research.md) — asynchronous jobs, web routing, persistence, and surfaces
- [Terminal setup](user-guide/terminal-setup.md) — monospace font, ligatures, ANSI colors
- [Package index](architecture/package-index.md) — canonical package map with tiers
- [Overview](architecture/overview.md) — design tenets and dependency graph
- [Agent turn pipeline](architecture/agent-turn-pipeline.md) — LLM stream, tool loop, legacy XML

## See also

- [Overview](architecture/overview.md) — what Solomon is, early-release status, design tenets
- [Installation and PATH](user-guide/installation.md)
- [Usage and commands — Quickstart](user-guide/usage-and-commands.md#quickstart)
`})))()}var l;function u(){return(u=e((()=>{l=`# Portal: Internals & design

How Solomon is structured in Go: entry points, runtime loop, LLM layer, tools, persistence, and extension points.

## Articles

| Article | Summary |
|---------|---------|
| [overview.md](overview.md) | Design tenets, top-level package dependency graph |
| [package-index.md](package-index.md) | Canonical map of every \`internal/\` and \`cmd/\` package |
| [startup-and-cli.md](startup-and-cli.md) | \`cmd/solomon/main.go\`, wizard, project resolve |
| [server.md](server.md) | Detached local server, Vite development proxy, health endpoint |
| [runtime.md](runtime.md) | Runtime hub: package map, \`Runtime\` fields, debug playbook |
| [runtime-repl.md](runtime-repl.md) | Raw-mode editor, completion, \`@\` mentions, shell-first |
| [runtime-orchestration.md](runtime-orchestration.md) | Turns, tools, MCP, nested subagent, CI mode |
| [runtime-and-repl.md](runtime-and-repl.md) | Redirect to runtime hub articles |
| [agent-turn-pipeline.md](agent-turn-pipeline.md) | \`runAgentTurns\`, stream, tool execution, legacy XML, compaction |
| [plan-vs-build.md](plan-vs-build.md) | Modes, prompts, native tool sets, legacy syntax in templates |
| [llm-layer.md](llm-layer.md) | Streaming, params, images, stream integrity, legacy early stop |
| [native-tools.md](native-tools.md) | Tool router, plan/build tools, legacy XML parse and validation |
| [mcp-integration.md](mcp-integration.md) | MCP config, manager, adapter, runtime wiring |
| [research.md](research.md) | Asynchronous deep research jobs, web routing, persistence, and GUI/terminal surfaces |
| [sessions-and-storage.md](sessions-and-storage.md) | \`chatstore\`, \`project\`, \`paths\` |
| [checkpoints.md](checkpoints.md) | Branching, goto, git OID sync |
| [skills-and-slash.md](skills-and-slash.md) | Skills registry, slash dispatch, commands |
| [cursor-integration.md](cursor-integration.md) | Cursor API sidecar: HTTP proxy, fail-closed, tool bridge, debug |
| [supporting-packages.md](supporting-packages.md) | Auth, tooloutput, search, instructions, updater, UX helpers |

## Suggested order

1. [overview.md](overview.md)
2. [package-index.md](package-index.md) — find the package you need
3. [startup-and-cli.md](startup-and-cli.md)
4. [runtime.md](runtime.md)
5. [runtime-orchestration.md](runtime-orchestration.md) or [runtime-repl.md](runtime-repl.md) depending on area
6. [agent-turn-pipeline.md](agent-turn-pipeline.md)
7. Remaining articles as needed for the area you are changing.

## See also

- [User guide portal](../user-guide/README.md)
- [Building and releases](../development/building-and-releases.md)
`})))()}var d;function f(){return(f=e((()=>{d="# Agent turn pipeline\n\n## Purpose\n\nAfter a user message is recorded, Solomon loops: build system prompt and tools → stream assistant → persist → execute tool calls → repeat until the model returns without tools. Optional auto-compaction and usage footers apply.\n\n## Packages and files\n\n| Package / file | Responsibility |\n|----------------|----------------|\n| `internal/agent/runtime/turns.go` | `onUserMessage`, `runAgentTurns` |\n| `internal/agent/runtime/legacy.go` | `ResolveTurnInvocations`, legacy config helpers |\n| `internal/tooling/legacy_stream.go`, `legacy_xml.go` | Legacy `<tool_calls>` streaming parser |\n| `internal/tooloutput/` | Post-tool output truncation (head/tail, spill to `temp/`) |\n| `internal/agent/runtime/ci_run.go` | CI `run_start` / stream events / `run_end` when `EventSink` set |\n| `internal/agent/cievents` | Event schema v1, JSONL emitter, JSON collector |\n| `internal/agent/runtime/core.go` | `systemPrompt`, `persistSession`, snapshots |\n| `internal/agent/runtime/btw/` | Transient `/btw` side questions, output mux, transcript snapshot filtering |\n| `internal/agent/runtime/exec.go` | `execTool` → `tools.Exec` |\n| `internal/llm/stream/completion.go` | `StreamAssistantTurn` |\n| `internal/agent/tools/params.go` | OpenAI tool definitions per mode |\n| `internal/agent/commands/summarize.go` | Compaction when over token threshold |\n\n## Key functions\n\n| Function | Behavior |\n|----------|----------|\n| `onUserMessage` | Shell/`!` bypass; checkpoint bump; append user message; persist; `runAgentTurns` |\n| `runAgentTurns` | SIGINT cancel; loop stream + tools until done |\n| `systemPrompt` | Plan or build template + tool dump + MCP dump + syntax rules |\n| `ResolveTurnInvocations` | Native tool_calls vs legacy XML; rejects native when `[tools].legacy_force` |\n| `toolParams` | Native tools for current `Mode` plus MCP tool schemas (empty when legacy force) |\n| `llm.StreamAssistantTurn` | SSE stream, accumulator fail-closed, reasoning/content |\n| `execTool` | Parse one invocation, call `tools.Exec` with `Env` |\n| `applyToolOutput` | Truncate oversized tool JSON before persist/LLM (`internal/tooloutput`) |\n| `persistSession` | Write `chatstore` JSON when session id exists and not ephemeral |\n\n### Tool-call batches\n\nWhen a native assistant turn contains multiple tool calls, `turnloop` prepares\nall calls and executes them concurrently through `runtime/toolbatch`. Results\nand checkpointed tool messages are then applied and persisted in the model's\noriginal order, so concurrency does not reorder the transcript or API events.\nThe nested subagent loop follows the same rule. Legacy XML calls stay\nsequential because that protocol has no parallel-call signal. Separate\n`orchestrate` runs also use separate sandbox workers while the shared worker is\nbusy; calls inside one Go script remain subject to the script's own control\nflow. `subagent` and `switchMode` remain serialized with sibling calls because\nthey mutate shared runtime state. Turns from the LLM remain sequential because\neach later turn can depend on preceding results.\n\n## Turn loop (sequence)\n\n```mermaid\nsequenceDiagram\n  participant User\n  participant RT as Runtime\n  participant LLM as llm\n  participant Store as chatstore\n  participant Tools as agent_tools\n\n  User->>RT: message\n  RT->>Store: append user persist\n  loop until no tool invocations\n    RT->>RT: systemPrompt toolParams\n    RT->>LLM: StreamAssistantTurn\n    LLM-->>RT: content optional native tool_calls usage\n    RT->>RT: ResolveTurnInvocations native or legacy XML\n    RT->>Store: append assistant persist\n    alt invocations\n      par execute independent calls\n        RT->>Tools: execTool calls concurrently\n        Tools-->>RT: results\n      end\n      RT->>RT: order results by model position\n      RT->>RT: applyToolOutput truncate/spill if over limit\n      RT->>Store: tool messages persist\n    end\n  end\n  RT->>RT: optional Summarize if over threshold\n```\n\n## Interrupt handling\n\n`runAgentTurns` installs a signal handler that cancels the run context with `errUserStopGeneration`. Partial terminal output may be visible; rejected accumulator chunks are not persisted (`llm.ErrStreamAccumulatorRejected`).\n\n## `/btw` side stream\n\nIn interactive non-machine mode, `runAgentTurns` wraps terminal output in `btw.OutputMux` and starts a `/btw` listener. Pressing `/` during streaming switches the mux to buffer main output, restores the terminal to the normal multiline editor with `/btw ` prefilled, and then runs a transient `StreamText` request with `systemPromptBtw` and no tools. The side question is built from a snapshot of completed chat messages and is not appended to `chatstore`.\n\nAfter the side stream finishes, Solomon waits `btw.CatchUpPause` seconds, unless another `/btw` is queued, then flushes the buffered main output and resumes live streaming. The listener and terminal acquisition live in `internal/agent/runtime/btw/listener` and `internal/agent/runtime/btw/input`, with platform-specific readiness checks for Unix and Windows consoles.\n\n## Machine-readable output (`exec --json` / `--jsonl`)\n\nWhen `Runtime.EventSink` is set (from `solomon exec` / `temp exec` with `--json` or `--jsonl`), `runAgentTurns` emits structured events instead of ANSI transcript lines: `assistant_start`, `assistant_delta` (via `llm.StreamOpts.OnDelta`), `assistant_end`, `tool_start`, `tool_result`, then `run_end` with exit metadata. Subagent timeout in this mode returns exit code `6` without prompting on stdin. See [Usage and commands — machine output](../user-guide/usage-and-commands.md#machine-readable-output---json---jsonl) and [Startup and CLI](startup-and-cli.md).\n\n## Deferred chat title\n\nWhen the session id is still a placeholder after the first turn, `scheduleDeferredChatTitleFinalize` runs a background title generation pass (`deferred_chat_title.go`).\n\n## Legacy XML tool calling\n\nWhen `[tools].legacy` is enabled in config (or toggled with `/legacytools`), the assistant may emit tool invocations as a `<tool_calls>` XML block in streamed text instead of native API `tool_calls`. `LegacyStreamWriter` buffers the block during streaming, formats output like native tools (intent line, then `Tool:` line), and stops the stream at `</tool_calls>`.\n\n| Mode | API `Tools` in request | Resolution |\n|------|------------------------|------------|\n| default | native schemas | native `tool_calls` only |\n| `[tools].legacy = true` | native schemas | native preferred; XML parsed if no native calls |\n| `[tools].legacy_force = true` | empty | native rejected; XML required |\n\nMalformed XML, invalid JSON in `<args>`, or unknown tool names interrupt the stream, show a system error, and inject a correction user message for retry. Tool names are validated against the active native + MCP set for the current mode.\n\nSee [Configuration — `[tools]`](../user-guide/configuration.md#tools-legacy-xml-tool-calling) and [Native tools](native-tools.md).\n\n## Nested agents\n\nThe `subagent` tool calls [`nested.go`](../../internal/agent/runtime/nested.go) for an isolated nested stream. Detail: [Runtime — orchestration](runtime-orchestration.md#nested-subagent).\n\n| Step | Behavior |\n|------|----------|\n| Entry | `tools/subagent` → `Runtime.runNested` or `runNestedWithSystem` |\n| Prompt | Build-mode template by default; optional custom `sysPromptPath` merged with inherited instructions |\n| Tools | Build tool dump + MCP dump; legacy syntax appended when `[tools].legacy` and not full build template |\n| Result | Synchronous run returns consolidated text and `status=done`; background run returns `subchatId` immediately and persists the result in the subchat |\n\nSubchat persistence: [Sessions and storage](sessions-and-storage.md).\n\n## Tool output limits\n\nAfter each tool returns, `applyToolOutput` (via [`internal/tooloutput/`](../../internal/tooloutput/)) serializes the result and, when it exceeds configured **byte** or **line** thresholds (defaults: 64 KiB, 2048 lines), returns a `---TRUNCATED---` block with `full output at <path>` and writes the full payload to `projects/<project-id>/temp/`. Spill cleanup runs when the **last** Solomon process exits; if other instances are still running, the project id is appended to `~/.solomon/temp.txt` (only when this session produced a spill). Optional overrides: `[tool_output]` in `config.toml`. `readFile` accepts optional `startLine` / `endLine` (1-based) for line-range reads before truncation runs. Details: [Supporting packages — Tool output spill](supporting-packages.md#tool-output-spill). Tests: [`test/tooloutput_test.go`](../../test/tooloutput_test.go).\n\n## Extension points\n\n- New tool: implement in `internal/agent/tools/`, register in `params.go` and `exec.go` mode guards.\n- Compaction: `compaction_threshold_tokens` in config; slash `/summarize`. Automatic compaction checks the last assistant's reported prompt tokens before the next request, including after completed tool batches. A final reply does not trigger an extra request. Pending user messages remain intact after the summary, and the original transcript is archived. A failed summary stops the request without replacing history.\n\n## Related code\n\n- [`internal/agent/runtime/turns.go`](../../internal/agent/runtime/turns.go)\n- [`internal/llm/stream/completion.go`](../../internal/llm/stream/completion.go)\n- [`internal/tooloutput/service.go`](../../internal/tooloutput/service.go)\n\n## See also\n\n- [LLM layer](llm-layer.md)\n- [Native tools](native-tools.md)\n- [Plan vs build](plan-vs-build.md)\n- [Checkpoints](checkpoints.md)\n"})))()}var p;function ne(){return(ne=e((()=>{p=`# Checkpoints

## Purpose

Version messages within a session with checkpoint sequences and branch suffixes; support goto/truncate flows and REPL prompt prefixes; optional git commit OID sync on the session record.

## Packages and files

| Package / file | Responsibility |
|----------------|----------------|
| \`internal/checkpoint/\` | \`Bump\`, \`StampMsg\`, labels, truncate, full id types |
| \`internal/agent/runtime/checkpoint.go\` | \`ApplyGotoCheckpoint\`, staging |
| \`internal/agent/commands/checkpoint_cmds.go\` | Slash checkpoint UX |
| \`internal/chatstore/checkpoint_sync.go\` | \`LastCommitOID\` sync |

## Key functions

| Function | Behavior |
|----------|----------|
| \`checkpoint.Bump\` | Advance \`CheckpointLast\` on user message |
| \`checkpoint.StampMsg\` | Attach seq/branch to message |
| \`FormatReplPromptPrefix\` | \`You: \` prompt shows next checkpoint tag |
| \`FormatLinePrefix\` | Prefix on echoed user/assistant lines |
| \`Runtime.ApplyGotoCheckpoint\` | Restore staged workspace files then rewind session to a checkpoint id |

## Checkpoint display

Tags look like \`[#012]\` or \`[#012b]\` when a branch suffix is active (\`FormatCheckpointTag\`).
Tool and transcript output keeps the checkpoint tag on the first visual row; wrapped or multiline continuation rows use the checkpoint continuation gutter instead of repeating the full tag. Terminal-aware wrapping also accounts for the live output descriptor when output is routed through the runtime mux.

## Goto flow (conceptual)

\`\`\`mermaid
flowchart TD
  user["/checkpoint slash"]
  parse[Resolve FullCheckpointID]
  apply[ApplyGotoCheckpoint]
  trunc[Truncate messages after target]
  persist[persistSession]
  user --> parse --> apply --> trunc --> persist
\`\`\`

Exact slash names and branch rules: [\`checkpoint_cmds.go\`](../../internal/agent/commands/checkpoint_cmds.go).

## File staging

\`editFile\` calls record a per-session staging log under \`chats/<session-id>/staging/\` (baselines on first touch, operations tagged with checkpoint seq). \`ApplyGotoCheckpoint\` replays baselines and ops up to the target seq on the project root before truncating the transcript. Shell mutations are not staged in v1.

## Git OID

\`Session.LastCommitOID\` can be updated from workspace git state for correlation with checkpoints (\`checkpoint_sync.go\`, runtime staging hooks).

## Extension points

- New checkpoint operations: extend \`checkpoint\` package and slash commands together.

## Related code

- [\`internal/checkpoint/label.go\`](../../internal/checkpoint/label.go)
- [\`internal/agent/runtime/checkpoint.go\`](../../internal/agent/runtime/checkpoint.go)

## See also

- [Sessions and storage](sessions-and-storage.md)
- [Runtime and REPL](runtime-and-repl.md)
`})))()}var re;function ie(){return(ie=e((()=>{re="# CloakBrowser automation\n\nSolomon exposes its managed headless CloakBrowser through deferred `cloakBrowser` and `sdk.CloakBrowser(tool, args, intent)`. Discover current schemas through `searchTools`. This native backend does not access personal browser profiles and requires no packages beyond the existing `cloakbrowser` and `playwright-core`.\n\n## Capabilities\n\nThe catalog contains 41 operations: ten interaction, six navigation, viewport resize, structured snapshot, two console, CSS inspection, two network, three performance, fourteen heap operations and virtual WebAuthn. Screenshots, screencasts, arbitrary JavaScript, Lighthouse, extensions, PWA and site-provided tools are not included.\n\nIn the desktop app, each project/chat pair owns an isolated browser client across consecutive message turns. A turn runtime borrows that client instead of closing it after its response. Deleting the chat or shutting down the daemon closes its browser; daemon restarts and interrupted browser processes do not preserve live tabs. CLI runtimes continue to own and close their own browser clients.\n\nCreate a tab with `new_page` and retain its string `pageId` for page-scoped calls. All calls require a nonempty intent. Startup is lazy. Existing search/fetch adapters retain their interface and HTML processing in Go.\n\n## Interaction\n\n`take_snapshot` returns visible DOM elements and snapshot-scoped uids, not a full accessibility tree. Use the latest snapshot for interaction and CSS. Snapshot uids are tied to the captured document and original nodes: pushState, replaceState and hash changes preserve them, while reloads, node removal/replacement and a newer snapshot invalidate them. Actions pin the original element rather than retrying against a replacement. Main-document elements are supported; cross-origin frames and closed shadow roots are not covered. Snapshot attributes are observable by page scripts. Password field values are omitted, but other content may contain secrets.\n\nDialogs return `pendingDialog`; call `handle_dialog` before continuing. Uploads read local files and must respect the workspace boundary. Navigation accepts HTTP, HTTPS and `about:blank`; no initialization scripts are exposed. Headless pages have no desktop focus behavior. Resize changes the viewport. Named `isolatedContext` values create separate cookie/storage contexts.\n\n## Diagnostics\n\nNetwork/console capture starts at page creation with bounded buffers. Sensitive headers such as cookies and authorization are redacted; URLs, bodies, console output and heap contents may still contain secrets. Body reading is size/encoding limited. Diagnostic filesystem paths are unsupported.\n\nPerformance uses bounded native CDP traces. Tracing is browser-wide. Supported insights are listed in results and are not equivalent to DevTools frontend insights; unsupported names fail explicitly. No CrUX service is used.\n\nHeap snapshots use in-memory `snapshotId` values and count/byte limits; release them with `close_heapsnapshot`. Comparison uses `baseSnapshotId` and `currentSnapshotId` from the same page lifetime. Classes use numeric `id` values from details; objects use numeric `nodeId`. Dominators model non-weak edges, not every V8 ephemeron/ownership heuristic. Context analysis reports structural references, not dead captured fields or guaranteed reclaimable memory.\n\nCSS returns bounded raw CDP rules, inherited and computed styles, without DevTools cascade winner labels. WebAuthn creates virtual test authenticators, not real passkeys, and cannot bypass authentication.\n\n## Verification\n\nTests live under `test/`. Run the installed browser against a local HTTP fixture with `SOLOMON_TEST_CLOAK=1 go test ./test -run '^TestCloakCapabilitiesRealBrowser$' -count=1`. No external websites are required. Diagnostic unit tests run with `node --test test/cloak/*.mjs`.\n"})))()}var m;function h(){return(h=e((()=>{m="# Cursor API sidecar integration\n\n## Purpose\n\nThis page documents the **Cursor API** provider: Solomon talks to a local **Node sidecar** (OpenAI-compatible HTTP), the sidecar drives the **Cursor Agent SDK**, and **Solomon Go** executes workspace tools on the project root.\n\n**Cursor Sub** is a separate provider. It signs in through a browser and connects Solomon's native backend directly to Cursor's subscription Agent service; it does not use this sidecar. See [Cursor Sub direct Agent connection](llm-layer.md#cursor-sub-direct-agent-connection) and [the provider setup guide](../user-guide/configuration.md#cursor-sub-subscription).\n\nUser setup (TOML, `/connect`, `/integrations`, `/cursortools`): [Configuration — Cursor API integration](../user-guide/configuration.md#cursor-integration-tool-execution).\n\n## Mental model\n\n```\nSolomon Runtime  --OpenAI HTTP-->  sidecar (:8766/v1/)  --Cursor SDK-->  remote model\n       |                                    |\n       +-------- tools.Exec (Go) -----------+  (orchestrate-first proxy: default)\n```\n\n- **Sidecar** = policy gate + stream bridge (`integrations/cursor/`).\n- **Go integration** = install bundle, start process, health, `/integrations` (`internal/integrations/cursor/`).\n- **Executor** = always Solomon `tools.Exec` on `ProjRoot`. `cursor_internal_tools` is **deprecated and forced off** — Cursor built-ins never run on the repo.\n\nComposer is steered toward **Solomon native entry tools** (`orchestrate`, `searchTools`, `subagent`, …). Cursor IDE built-ins (`Read`, `StrReplace`, `Shell`, `Task`, …) are **blocked** and corrected — not bridged to deferred `readFile` / `editFile` / `shell` `tool_calls`. Workspace read/edit/shell/find and MCP work goes through **`orchestrate`** (sandbox SDK inside Go code mode); MCP schemas are discovered with `searchTools` and invoked as `sdk.mcp.<tool>(intent, args)`.\n\n## End-to-end flow\n\n```mermaid\nsequenceDiagram\n  participant RT as Runtime turns\n  participant LLM as OpenAI client\n  participant Side as Node sidecar\n  participant SDK as Cursor Agent SDK\n  participant Go as tools.Exec\n\n  RT->>LLM: StreamTurn base_url=127.0.0.1:8766/v1 + tools[]\n  LLM->>Side: POST /v1/chat/completions\n  Side->>SDK: agent run on project cwd\n  SDK-->>Side: stream deltas + Cursor tool proposals\n  alt native Solomon tool (orchestrate, subagent, …)\n    Side->>Side: bridge invocation, forceStopRun\n    Side-->>LLM: SSE OpenAI tool_calls (native names)\n    LLM-->>RT: native tool_calls\n    RT->>Go: execTool on ProjRoot\n  else blocked Cursor built-in (Read, Shell, …)\n    Side->>Side: policy block, forceStopRun\n    Side-->>LLM: solomon_proxy_correction (orchestrate-first)\n    LLM-->>RT: model retries with orchestrate / searchTools / searchSkill\n    Note over RT: turn loop stops after 3 consecutive proxy corrections (circuit breaker)\n  end\n```\n\nSidecar startup: [`manager.go`](../../internal/integrations/cursor/manager.go) spawns `node dist/index.js` with env from config. Runtime ensures sidecar via [`cursor_sidecar.go`](../../internal/agent/runtime/cursor_sidecar.go) → [`agent/runtime.go`](../../internal/integrations/cursor/agent/runtime.go).\n\n## Operating modes\n\n| Mode | Agent `cwd` | Who runs file/shell tools on repo |\n|------|-------------|-----------------------------------|\n| **Production (only supported path)** | project root | **Solomon Go** only |\n\n`[tools].cursor_internal_tools` is **deprecated**: config load/save normalizes it to `false`, `CursorInternalToolsEnabled()` always returns `false`, and `/cursortools on` is rejected. Solomon never sets `CURSOR_API_ALLOW_INTERNAL_TOOLS=true` on the sidecar.\n\nUse **`/cursortools off`** (or bare `/cursortools`) to confirm the setting and restart the sidecar. Implementation: [`thinking.go`](../../internal/agent/commands/thinking.go) (`CursorTools`). Inspect status: `/integrations` ([`integrations_slash.go`](../../internal/agent/commands/integrations_slash.go)).\n\n## Orchestrate-first proxy (default)\n\n### Native tool exposure\n\n**Mechanism:** SDK `local.customTools` + Go execution prehook — prompt XML remains a fallback.\n\n| Layer | Role |\n|-------|------|\n| Go system prompt | [`agent.tmpl`](../../internal/prompt/templates/agent.tmpl) `ExternalToolBridge` — lists native entry tools, blocks Cursor built-ins |\n| Sidecar harness | [`harness-clauses.txt`](../../integrations/cursor/prompts/harness-clauses.txt), [`harness-prompt.ts`](../../integrations/cursor/src/harness-prompt.ts) — orchestrate-first workflow; Solomon tools are real registered tools |\n| OpenAI `tools[]` on request | Converted to SDK `customTools` via [`custom-tools.ts`](../../integrations/cursor/src/custom-tools.ts) (`openAIToolsToMcpTools`) |\n| Model invocation | Composer calls registered tool names (`orchestrate`, `searchTools`, …) as native `tool_calls` or MCP `custom-user-tools` |\n| Prehook / bridge | [`stream-events.ts`](../../integrations/cursor/src/chat/helpers/stream-events.ts) intercepts `solomon` and `custom-user-tools` MCP calls → `forceStopRun` → OpenAI `tool_calls` to Go; stub `execute` in Node must not run workspace work |\n| Fallback wire | `<tool_calls>` XML still parsed by [`openai-tools.ts`](../../integrations/cursor/src/openai-tools.ts) when the model emits text blocks |\n\n`Agent.create` in [`cursor-agent.ts`](../../integrations/cursor/src/cursor-agent.ts) registers `local.customTools` from the request `tools[]`. Execution always happens in Go (`tools.Exec` on `ProjRoot`), not in the sidecar process.\n\n### Policy gate\n\nCentral module: [`tool-policy.ts`](../../integrations/cursor/src/tool-policy.ts). Applied on stream and non-stream paths ([`chat/stream.ts`](../../integrations/cursor/src/chat/stream.ts), [`chat/nonstream.ts`](../../integrations/cursor/src/chat/nonstream.ts)) via [`finalizeTurnToolResults`](../../integrations/cursor/src/chat/turn.ts).\n\n| Class | Examples | Sidecar action |\n|-------|----------|----------------|\n| **Native pass-through** | `orchestrate`, `searchTools`, `subagent`, `listSubAgents`, `switchMode`, `searchSkill`, `loadSkill` | Bridge → OpenAI `tool_calls` → Go `tools.Exec` |\n| **Block — redirect** | `Read`, `StrReplace`, `Shell`, `Grep`, `Task`, `WebFetch`, deferred `mcp:editFile`, … | `solomon_proxy_correction` → `searchTools` + `orchestrate`; **no** bridge to `readFile`/`editFile`/`shell` |\n| **Hard deny** | `AskQuestion`, `browser_*`, `mcp:external`, `GenerateImage`, `Await`, `ApplyPatch` | Deny with class-specific correction; no host execution |\n\nPolicy matrix tests: [`policy-matrix.test.ts`](../../integrations/cursor/test/policy-matrix.test.ts).\n\n### Run control\n\nOn bridged native invocation or a covered policy-blocked tool, the sidecar calls **`forceStopRun`** to request SDK cancellation and exits the shared stream loop ([`stream-loop.ts`](../../integrations/cursor/src/chat/helpers/stream-loop.ts), [`run-control.ts`](../../integrations/cursor/src/run-control.ts)). Cancellation is conditional on SDK support and errors are swallowed. Sandbox startup can fall back to an unsandboxed agent; SDK non-execution in those paths remains to be verified under PRD task 2.20.\n\nCorrection copy (orchestrate-first, names `searchTools`, `orchestrate`, `searchSkill`, `loadSkill`): [`proxy-correction.ts`](../../integrations/cursor/src/chat/helpers/proxy-correction.ts). Go-side policy mirror: [`tool_print.go`](../../internal/agent/runtime/tool_print.go); mode-aware fallback and display: [`cursor_proxy_corrections.go`](../../internal/agent/runtime/cursor_proxy_corrections.go).\n\nCorrections retain the full request tool surface to identify agent/chat mode while honoring the restricted catalog imposed by `tool_choice` for recovery suggestions. Shared detection also covers single-tool chat catalogs. Chat recovery never recommends agent workspace entry points; `switchMode` and native web tools are suggested only when callable in the current request.\n\n### Proxy correction circuit breaker\n\nIf Composer emits **more than three consecutive proxy corrections** in one user turn (blocked Cursor built-in with no successful native tool invocation in between), the Go turn loop stops retrying and prints a system bailout message ([`turnloop/loop.go`](../../internal/agent/runtime/turnloop/loop.go)). This prevents infinite correction loops while keeping the REPL usable.\n\n## HTTP API (sidecar)\n\nBase URL: `http://127.0.0.1:8766/v1/` (port from [`DefaultPort`](../../internal/integrations/cursor/pathresolver.go), overridable via env).\n\n| Method | Path | Role |\n|--------|------|------|\n| `GET` | `/health`, `/v1/health` | Liveness (`{ ok: true }`) |\n| `GET` | `/v1/models`, `/models` | Model list for picker |\n| `GET` | `/v1/models?all=1` | Full model list |\n| `POST` | `/v1/chat/completions`, `/chat/completions` | Chat completion proxy |\n\nImplementation: [`server.ts`](../../integrations/cursor/src/server.ts). Request limits: body 8 MiB, 256 messages, 64 tools (see server constants).\n\n### Sidecar environment\n\nSet by Go when starting the process ([`manager.go`](../../internal/integrations/cursor/manager.go)):\n\n| Variable | Role |\n|----------|------|\n| `CURSOR_API_KEY` | Cursor API key from provider config |\n| `CURSOR_API_PORT` | Listen port (default `8766`) |\n| `CURSOR_API_CWD` | Project root |\n| `CURSOR_API_ALLOW_INTERNAL_TOOLS` | Always omitted / `false` (`cursor_internal_tools` deprecated) |\n| `CURSOR_API_PROXY_OBS` | `\"1\"` — Solomon sets this when starting the sidecar (structured proxy JSON on stderr) |\n\nOptional overrides:\n\n| Variable | Role |\n|----------|------|\n| `SOLOMON_NODE` | Path to `node` binary |\n| `SOLOMON_CURSOR_API_ROOT` | Override install dir ([`pathresolver.go`](../../internal/integrations/cursor/pathresolver.go)) |\n\nLogs: `~/.solomon/logs/cursor-sidecar.log` (stdout/stderr from the sidecar process).\n\n### Observability\n\n[`proxy-observability.ts`](../../integrations/cursor/src/proxy-observability.ts) records per-turn counters (native bridged vs blocked by policy class, correction streaks, deferred-direct blocks). With Solomon-managed sidecar startup, structured `proxy_turn` / `proxy_correction_loop` JSON lines are written to `cursor-sidecar.log` automatically. Disable only by running the sidecar outside Solomon without `CURSOR_API_PROXY_OBS`.\n\n## Install and lifecycle\n\n| Step | Where |\n|------|------|\n| Embed + extract bundle | [`bootstrap.go`](../../internal/integrations/cursor/bootstrap.go), [`embed.go`](../../internal/integrations/cursor/embed.go) |\n| Install dir | `~/.solomon/integrations/cursor/` (`dist/index.js`, `node_modules/@cursor/sdk`) |\n| First use / missing SDK | `Bootstrap` runs `npm` prod deps |\n| Process manager | [`manager.go`](../../internal/integrations/cursor/manager.go) — singleton, health poll, restart on key change |\n| Build from source | `npm --prefix integrations/cursor run build` then `go run scripts/cursor_bundler.go bundle` (CI / `make build`) |\n\nEntry: [`integrations/cursor/src/index.ts`](../../integrations/cursor/src/index.ts).\n\n## Go package map\n\n| File | Role |\n|------|------|\n| [`pathresolver.go`](../../internal/integrations/cursor/pathresolver.go) | Install dir, default base URL, entry script path |\n| [`bootstrap.go`](../../internal/integrations/cursor/bootstrap.go) | Extract embedded bundle, npm deps |\n| [`manager.go`](../../internal/integrations/cursor/manager.go) | Start/stop sidecar, health, `ProxyStatus` |\n| [`sidecar_async.go`](../../internal/integrations/cursor/sidecar_async.go) | Async kick/wait when Cursor API provider active |\n| [`ensure_configured.go`](../../internal/integrations/cursor/ensure_configured.go) | Wait for sidecar if configured |\n| [`agent/runtime.go`](../../internal/integrations/cursor/agent/runtime.go) | `EnsureSidecar` from runtime |\n| [`models.go`](../../internal/integrations/cursor/models.go) | Model list via sidecar HTTP |\n\nRuntime display when native tools enabled: [`cursor_native_display.go`](../../internal/agent/runtime/cursor_native_display.go).\n\n## Node package map\n\n| File | Role |\n|------|------|\n| [`server.ts`](../../integrations/cursor/src/server.ts) | HTTP router, request validation |\n| [`chat/index.ts`](../../integrations/cursor/src/chat/index.ts) | Chat completions entry |\n| [`chat/stream.ts`](../../integrations/cursor/src/chat/stream.ts) | Streaming completion path |\n| [`chat/nonstream.ts`](../../integrations/cursor/src/chat/nonstream.ts) | Non-streaming completion path |\n| [`chat/turn.ts`](../../integrations/cursor/src/chat/turn.ts) | Turn finalization, proxy correction resolution |\n| [`chat/helpers/stream-loop.ts`](../../integrations/cursor/src/chat/helpers/stream-loop.ts) | SDK stream drain, `forceStopRun` |\n| [`chat/helpers/stream-events.ts`](../../integrations/cursor/src/chat/helpers/stream-events.ts) | Per-event policy enforcement |\n| [`chat/helpers/proxy-correction.ts`](../../integrations/cursor/src/chat/helpers/proxy-correction.ts) | `solomon_proxy_correction` text |\n| [`tool-policy.ts`](../../integrations/cursor/src/tool-policy.ts) | Block / redirect / hard-deny policy |\n| [`proxy-observability.ts`](../../integrations/cursor/src/proxy-observability.ts) | Turn counters and optional JSON logs |\n| [`bridge/invocation.ts`](../../integrations/cursor/src/bridge/invocation.ts) | Native tool bridging |\n| [`legacy.ts`](../../integrations/cursor/src/legacy.ts) | Re-exports bridge + legacy alias map |\n| [`legacy-normalize.ts`](../../integrations/cursor/src/legacy-normalize.ts) | Argument normalization (legacy paths) |\n| [`openai-tools.ts`](../../integrations/cursor/src/openai-tools.ts) | OpenAI `tool_calls` SSE, XML parsing, `openAIToolsToMcpTools` |\n| [`custom-tools.ts`](../../integrations/cursor/src/custom-tools.ts) | OpenAI tools → SDK `customTools`; Node `execute` stub (Go owns work) |\n| [`openai-sse.ts`](../../integrations/cursor/src/openai-sse.ts) | SSE chunks |\n| [`cursor-agent.ts`](../../integrations/cursor/src/cursor-agent.ts) | SDK agent create (sandbox, harness) |\n| [`cursor-native-tools.ts`](../../integrations/cursor/src/cursor-native-tools.ts) | `solomon_cursor_tool_event` chunks |\n| [`harness-prompt.ts`](../../integrations/cursor/src/harness-prompt.ts) | Orchestrate-first harness clauses |\n| [`run-control.ts`](../../integrations/cursor/src/run-control.ts) | Abort, usage, `forceStopRun` |\n\n## Legacy alias map\n\n[`tool-policy.ts`](../../integrations/cursor/src/tool-policy.ts) `CURSOR_NATIVE_ALIASES` (also re-exported by [`legacy.ts`](../../integrations/cursor/src/legacy.ts)) documents how Cursor names *would* map to Solomon deferred tools. Under orchestrate-first policy, **redirect-class Cursor tools are not bridged** — the map drives correction hints and tests, not transparent `Read` → `readFile` handoff.\n\nNative MCP unwrap (`mcp` provider `solomon`): MCP tool calls are redirected to `searchTools` plus `orchestrate`; only Solomon native entry tools (e.g. `subagent`) pass through when allowed.\n\n### Tool name bridge\n\n[`CURSOR_NATIVE_ALIASES`](../../integrations/cursor/src/tool-policy.ts) maps Cursor search names (`Grep`, `Glob`, `SemanticSearch`, `rg`, and similar) to Solomon `find`, and directory aliases (`LS`, `ls`, `ListDir`, `list_dir`, `listDir`) to deferred `listDir`. Directory recovery uses `sdk.ListDir` inside `orchestrate`; direct native directory calls remain blocked. `SemanticSearch` uses regexp fallback today (no vector index). Under orchestrate-first policy, redirect-class Cursor tools are corrected toward `orchestrate` rather than bridged transparently; the alias map remains for correction hints and compatibility helpers; managed runtimes keep Cursor internal tools off.\n\n## SSE extensions\n\n| Field | When | Consumer |\n|-------|------|----------|\n| `solomon_proxy_correction` | Blocked Cursor / deferred-direct tool | Model retry guidance (orchestrate-first) |\n| `solomon_cursor_tool_event` | Deprecated (`cursor_internal_tools` removed) | Was REPL display when Cursor ran tools on disk |\n\nNative event shape: [`cursor-native-tools.ts`](../../integrations/cursor/src/cursor-native-tools.ts) (`name`, `status`, `args`, `result`, `error`).\n\n## Limits and caveats\n\n- Policy enforcement + `forceStopRun` is the primary execution gate; SDK sandbox is secondary when enabled.\n- Cursor API chat mode exposes native web research tools. Workspace work uses `orchestrate` after switching to agent mode.\n- Guarantees depend on sidecar + Cursor SDK versions (`@cursor/sdk` 1.0.20+ for `customTools`).\n- Requires **Node.js** when the Cursor API provider is enabled.\n- Manual check after upgrades: Composer should call registered Solomon tools by name; `Read`/`StrReplace` attempts should yield one correction then recovery via `orchestrate` / `searchTools`.\n\n## Debug playbook\n\n| Symptom | Start here | Tests |\n|---------|------------|-------|\n| Sidecar won't start | [`manager.go`](../../internal/integrations/cursor/manager.go), [`bootstrap.go`](../../internal/integrations/cursor/bootstrap.go), `~/.solomon/logs/cursor-sidecar.log` | [`test/cursor_paths_test.go`](../../test/cursor_paths_test.go) |\n| `/integrations` health fail | Port 8766, `CURSOR_API_KEY`, firewall | — |\n| Cursor tool ran on repo (policy bug) | [`tool-policy.ts`](../../integrations/cursor/src/tool-policy.ts), `forceStopRun` in [`stream-loop.ts`](../../integrations/cursor/src/chat/helpers/stream-loop.ts) | [`policy-matrix.test.ts`](../../integrations/cursor/test/policy-matrix.test.ts) |\n| Correction loop (>3 same class) | Inspect `proxy_correction_loop` / `proxy_turn` JSON in `cursor-sidecar.log`; Go bailout in [`turnloop/loop.go`](../../internal/agent/runtime/turnloop/loop.go) | [`proxy-observability.test.ts`](../../integrations/cursor/test/proxy-observability.test.ts) |\n| Model still tries Read/StrReplace | [`harness-prompt.ts`](../../integrations/cursor/src/harness-prompt.ts), [`proxy-correction.ts`](../../integrations/cursor/src/chat/helpers/proxy-correction.ts), Go [`tool_print.go`](../../internal/agent/runtime/tool_print.go) | [`openai-tools-mapping.test.ts`](../../integrations/cursor/test/openai-tools-mapping.test.ts) |\n| No REPL display for native tools | [`cursor_native_display.go`](../../internal/agent/runtime/cursor_native_display.go) | [`test/cursor_native_display_test.go`](../../test/cursor_native_display_test.go) |\n| Provider config / base URL | [`config`](../../internal/config/config.go), `/connect` Cursor flow | [`test/config_provider_cursor_test.go`](../../test/config_provider_cursor_test.go) |\n\n## See also\n\n- [Cursor Sub direct Agent connection](llm-layer.md#cursor-sub-direct-agent-connection) — browser sign-in and native subscription backend\n- [Configuration — Cursor API integration](../user-guide/configuration.md#cursor-integration-tool-execution)\n- [Native tools](native-tools.md)\n- [Runtime — orchestration](runtime-orchestration.md#cursor-integration-runtime-hooks)\n- [MCP integration](mcp-integration.md)\n- [`integrations/cursor/`](../../integrations/cursor/)\n\n## Verified sidecar reuse (health protocol v1)\n\n`Manager.Ensure` checks compatibility on both startup and reuse, not just HTTP liveness. `/health` and `/v1/health` expose `identity`: protocol version, startup runtime SHA-256, absolute workspace cwd, internal-tools flag, and observability flag. The runtime digest covers `dist/index.js`, `dist/prompts/*`, `package.json`, and `package-lock.json`; the running process retains its startup snapshot so replacing files cannot disguise a stale process.\n\nA fresh 32-byte nonce (64 lowercase hex characters) yields an HMAC-SHA256 `proof`, keyed with the configured API key and bound to the nonce and identity fields. The API key is neither sent in the health request nor exposed in the response; no static key fingerprint is published. This checks configuration consistency for the local listener, not remote Cursor API reachability.\n\nCompatible pre-existing listeners can be reused. Legacy health responses, stale bundles, configuration/credential mismatches and unsupported protocols are refused. Solomon restarts only processes it owns; an incompatible external listener requires explicit operator shutdown and reports an actionable error. A live but unverified process no longer produces a successful Ensure result. `/integrations` health remains a liveness indicator, not proof of compatibility.\n\nRebuild and deploy the sidecar bundle before using this protocol (`npm --prefix integrations/cursor run build`, then `go run scripts/cursor_bundler.go bundle` for the embedded distribution). Existing installed listeners must be restarted explicitly if not owned by the current process.\n\nVerification: `go test ./test -run 'Test(EnsureVerifiedListener|RuntimeDigestTracksAssets|HealthProofVector|ManagedNodeHandshakeLifecycle)' -count=1` covers compatible adoption, legacy/malformed/stale metadata, flags/cwd/credential mismatch and managed Node startup/reuse/restart. The managed Node test uses a temporary local port and dummy key, never calls Cursor, and skips when the built sidecar or Node dependencies are unavailable.\n"})))()}var g;function _(){return(_=e((()=>{g="# LLM layer\n\n## Purpose\n\nTranslate `chatstore` messages into provider API requests, stream assistant output to the terminal, collect usage, handle reasoning streams, and enforce stream integrity where applicable.\n\n## Provider backends\n\n| Protocol | Implementation | API surface |\n|----------|----------------|-------------|\n| `openai` (default) | `OpenAIBackend` | OpenAI Chat Completions (`openai-go`) |\n| `anthropic` | `AnthropicBackend` | Anthropic Messages API (`anthropic-sdk-go`) |\n\nRuntime holds `CompletionBackend` (`NewCompletionBackend` in [`internal/llm/factory.go`](../../internal/llm/factory.go)). OpenAI-compatible and ChatGPT Sub providers use `openai`; Anthropic Compatible API providers use `anthropic`.\n\n## Model discovery\n\nModel selection uses live provider catalogs. OpenAI-compatible providers use the standard models endpoint; Anthropic providers use the Anthropic models endpoint; ChatGPT Sub uses the Codex subscription models endpoint; Claude Sub uses its authenticated Anthropic endpoint; Cursor Sub queries the Cursor subscription catalog; and Cursor API uses the sidecar catalog. The `/models` command caches the catalogs during startup, refreshes a provider when it is selected, and keeps successful provider results available when another provider cannot be reached.\n\nProvider-specific filtering and ordering are applied before the ids reach the picker. Role validation uses the same provider listing path, so configured `[[roles.subagent]]` models must still be present in the provider’s current catalog.\n\n## ChatGPT Sub (Codex OAuth)\n\nSubscription providers use the OpenAI backend with Codex-oriented middleware instead of a static API key.\n\n| Area | Path | Role |\n|------|------|------|\n| OAuth / PKCE | `internal/auth/openai/codex/oauth.go`, `pkce.go` | Browser login, token exchange, refresh |\n| JWT / account | `internal/auth/openai/codex/jwt.go` | Parse account id from id_token |\n| HTTP middleware | `internal/auth/openai/codex/chatgpt_middleware.go` | Attach bearer token, Codex headers |\n| SSE transform | `internal/auth/openai/codex/chat/sse_*.go` | Stream shaping for subscription endpoint |\n| Setup UX | `internal/providersetup/`, `commands/connect/` | `/connect` wizard and provider blocks in TOML |\n\nTokens are stored in `config.toml` today (secure vault is planned — see [TODO.md](../../TODO.md)). Tests: [`test/provider_auth_test.go`](../../test/provider_auth_test.go), [`test/codex_upstream_error_test.go`](../../test/codex_upstream_error_test.go).\n\n## Claude Sub and the Anthropic SDK\n\nBoth Anthropic API keys and Claude Sub use the official Go SDK (`github.com/anthropics/anthropic-sdk-go`, pinned in `go.mod`) for messages, SSE decoding and model discovery. [`internal/auth/anthropic/claude/client.go`](../../internal/auth/anthropic/claude/client.go) configures explicit credentials, API bases and HTTP error conversion. SDK environment credential defaults and SDK retries are disabled; Solomon supplies the credentials and owns retries. API key requests send `x-api-key`; subscription requests send Bearer auth and Claude Code compatibility headers. The existing OAuth system-prefix/billing shaping remains in the Anthropic mapper, and tool casing is mapped reversibly in requests, history and responses.\n\nThe login in [`internal/auth/anthropic/claude/`](../../internal/auth/anthropic/claude/) is independent of the SDK. It opens the browser, uses authorization-code PKCE with an independent state, and receives the browser redirect on a loopback listener. Port 53692 is preferred; an available port is used if it is occupied. Each attempt closes its own listener after completion or cancellation. The browser reports success only after token exchange succeeds. An unavailable browser launcher leaves a URL to open manually.\n\nChatGPT Sub uses its own OpenAI endpoints, client ID, scopes and fixed callback on port 1455. Its browser success page also waits for token exchange, validates state before errors, and closes the listener when the attempt ends. Both subscription setup flows save authenticated credentials before model discovery; catalog failures report that the connection was saved. Browser and TUI connections merge the provider into the latest config so settings changed during login survive.\n\nClaude Sub tokens are resolved before each inference/catalog request, including in a long-lived backend. Both ChatGPT Sub and Claude Sub use the shared subscription refresh coordinator. Refresh holds the shared config lock across rereading, rotating and saving the token, adopting credentials another process already renewed. Writes preserve the latest config rather than an old runtime snapshot. A rotation whose config write fails is retained in process memory for a persistence retry; restarting after such a failure may require `/connect` again. Credentials remain in the existing private `config.toml`; Solomon does not borrow or modify Claude Code's credential store.\n\nThinking and redacted-thinking blocks are stored as opaque provider JSON in `Message.AnthropicThinking`, separately from display text. Signatures and original thinking text survive persistence and are replayed before tool calls. Stream errors, malformed events and missing `message_stop` abort the turn; legacy XML early-stop remains intentional. Cache usage from `message_start` is retained when later deltas omit those fields.\n\nDeterministic tests cover browser redirects, PKCE/state validation, token exchange failures, cancellation, port conflicts, refresh coordination and failed persistence, signed-thinking tool continuation, credential isolation, retry headers and stream failures. A real subscription has **not** been used to validate this implementation. Once available, run the opt-in browser/catalog/inference smoke test:\n\n```sh\nSOLOMON_CLAUDE_LOGIN_LIVE=1 go test ./test -run '^TestClaudeBrowserLoginLive$' -v -timeout 12m\n```\n\nThis explicitly opens a browser and makes one short model request, without overwriting saved credentials. The OAuth client ID and request compatibility behavior follow the implementations inspected in [Pi](https://github.com/earendil-works/pi/blob/main/packages/ai/src/auth/oauth/anthropic.ts) and [Hermes](https://github.com/NousResearch/hermes-agent/blob/main/agent/anthropic_credentials.py); server acceptance still needs that account-backed verification.\n\n## Cursor Sub direct Agent connection\n\nCursor Sub uses a dedicated backend and talks to the subscription Agent service directly. It does not start or inspect Cursor CLI, Cursor desktop, or the Cursor API sidecar. Browser sign-in and token refresh live under `internal/auth/cursor/`; model listing and the streaming Agent transport use the same account session.\n\nThe backend maps Solomon turns, model parameters, images, tool schemas, prior assistant tool calls, and tool results into Cursor Agent requests. Agent events are mapped back to streamed content and reasoning, native tool calls, and usage. Solomon's regular turn loop executes each returned tool and submits its result in the next request. Requests containing tools are not automatically replayed after transport failure, avoiding duplicate side effects.\n\nThe transport resolves the Agent service URL through Cursor's server configuration endpoint and uses Connect over HTTP/2. The subscription API key is exchanged for a short-lived session token; refreshed credentials are persisted by the provider auth layer. A missing/expired login can be repaired with `/connect` → Cursor Sub.\n\n| Area | Implementation |\n|------|----------------|\n| Browser login, refresh, model catalog, API key exchange | [`internal/auth/cursor/`](../../internal/auth/cursor/) |\n| Agent Connect transport and compact wire decoder | [`agent.go`](../../internal/auth/cursor/agent.go), [`agent_wire.go`](../../internal/auth/cursor/agent_wire.go) |\n| Solomon completion adapter | [`cursor_sub.go`](../../internal/llm/cursor_sub.go), [`factory.go`](../../internal/llm/factory.go) |\n| Provider setup and token persistence | [`run.go`](../../internal/providersetup/run.go), [`provider_auth.go`](../../internal/config/provider_auth.go) |\n\nThe Agent endpoint uses Protocol Buffers, but Solomon handles only the request and event fields its integration needs. A previous generated Go binding contained Cursor's much broader service schema and expanded into roughly 62,000 lines in one file. The current decoder reads the needed wire fields directly, skips unknown fields, and retains only the upstream license and notice; this keeps the endpoint integration small while allowing unrelated protocol additions to pass through.\n\nSome Cursor models persist their final assistant message as a KV blob without sending text deltas. When a turn ends without streamed content, Solomon extracts text parts from the latest persisted assistant message and excludes reasoning parts.\n\nDeterministic request, stream, tool, image, and auth tests run with `go test ./...`. Optional account-backed tests are gated by `SOLOMON_CURSOR_DIRECT_LIVE=1`; they require a configured Cursor Sub account. Grok text, tool continuation, image input, and Composer tool continuation have live coverage in [`test/cursor_agent_direct_live_test.go`](../../test/cursor_agent_direct_live_test.go), [`test/cursor_agent_tool_live_test.go`](../../test/cursor_agent_tool_live_test.go), and [`test/cursor_agent_image_live_test.go`](../../test/cursor_agent_image_live_test.go).\n\n## Packages and files\n\n| Package / file | Responsibility |\n|----------------|----------------|\n| `internal/llm/types_alias.go` | Re-exports `CompletionBackend`, `TurnRequest`, `ToolDef` from `apitype` |\n| `internal/llm/apitype/backend.go` | Shared LLM protocol types and `CompletionBackend` interface |\n| `internal/llm/openai_backend.go` | OpenAI adapter |\n| `internal/llm/anthropic/` | Anthropic SDK adapter, mapper, stream and usage |\n| `internal/auth/anthropic/claude/client.go` | Shared Anthropic SDK credentials, URL and error configuration |\n| `internal/llm/stream/completion.go` | OpenAI completion streaming (`StreamText`, `StreamAssistantTurn`) |\n| `internal/llm/stream/helpers.go` | Stream I/O helpers and chunk JSON parsers |\n| `internal/llm/stream_api.go` | `llm` package facade over `stream` |\n| `internal/llm/params.go` | `MessageParams`, images `[img-N]`, token display |\n| `internal/llm/reasoning.go` | `MessagesForAPI` (reasoning only on last assistant) |\n| `internal/llm/httpresilience.go` | Error classification, backoff, circuit breaker, HTTP client |\n| `internal/llm/resilient_backend.go` | `ResilientBackend` decorator (retry full turn) |\n| `internal/modelsapi/` | Provider model-list HTTP helpers and Anthropic model ordering |\n\nRuntime wraps every `CompletionBackend` from `NewCompletionBackend` in `ResilientBackend`. OpenAI and Anthropic SDK retries are disabled (`WithMaxRetries(0)`); Solomon handles retries at turn level.\n\n## API resilience\n\n- **Retry:** Configurable attempts (default 3) for retryable HTTP codes (429, 5xx, 408) and transient network errors. Full stream turn is retried; the REPL prints an explicit line via `StreamOpts.OnRetry` before each wait.\n- **Backoff:** Exponential delay from `base_delay_ms` to `max_delay_ms`, optional jitter, honors `Retry-After` when present.\n- **Circuit breaker:** After all retries fail for a request, the provider host (`base_url` host) is opened for `circuit_open_sec` (default 60s). The next turn still probes the API (half-open); a successful turn clears the open state immediately. Failed probes while open keep the circuit tripped until expiry or success.\n- **Timeouts:** `connect_timeout_sec` on dial and response headers; `read_timeout_sec` optional for non-stream calls (`CompleteText`, `ListModels`). Streams keep body read unlimited.\n- **Not retried:** `ErrStreamAccumulatorRejected`, 401/403/404/422, and other permanent errors.\n\nTests: [`test/api_resilience_test.go`](../../test/api_resilience_test.go), [`test/resilient_backend_test.go`](../../test/resilient_backend_test.go), [`test/api_resilience_anthropic_test.go`](../../test/api_resilience_anthropic_test.go), [`test/api_resilience_openai_test.go`](../../test/api_resilience_openai_test.go).\n\n## Key functions\n\n| Function | Behavior |\n|----------|----------|\n| `CompletionBackend.StreamTurn` | Stream assistant turn (content, tools, usage) |\n| `MessageParams` | Map session messages to OpenAI chat params |\n| `buildAnthropicMessages` | Map session messages to Anthropic message blocks |\n| `MessagesForAPI` | Strip `ReasoningText` from all but the last assistant message |\n| `AggregateConsecutiveTurnUsage` | Footer stats across tool sub-turns |\n| `ErrStreamAccumulatorRejected` | OpenAI stream chunk rejected — turn aborted |\n\n## Reasoning and thinking\n\n- **Display:** `ReasoningText` in session; `show_thinking` / `reasoning_effort` (OpenAI path).\n- **API history:** only the **last** assistant message retains display `ReasoningText` (`MessagesForAPI`). Anthropic signed provider blocks are stored separately and replayed unchanged across tool continuations.\n- **Anthropic extended thinking:** Claude Sub enables adaptive thinking for recognized model families and honors the reasoning override. Signed thinking and redacted blocks are persisted separately from display text; ordinary API-key thinking configuration remains a separate follow-up.\n- **Compaction:** `/summarize` transcript and retained tail omit reasoning text.\n\n## Usage stats\n\n`UsageStats` is provider-agnostic. Anthropic maps `input_tokens`, `output_tokens`, `cache_read_input_tokens`, and `cache_creation_input_tokens` (read and creation included in usage displays).\n\n## Images\n\nUser messages may contain `[img-N]` placeholders. OpenAI uses `image_url` data URIs; Anthropic uses `image` blocks with base64 `source` (PNG/JPEG/GIF).\n\n## Stream integrity (OpenAI)\n\n`ChatCompletionAccumulator.AddChunk` must accept every chunk in a single completion stream. On rejection, Solomon aborts the turn without persisting partial results.\n\nTests: [`test/stream_integrity_test.go`](../../test/stream_integrity_test.go).\n\n## Legacy XML streaming\n\nWhen `[tools].legacy` is enabled, runtime wraps the terminal `contentOut` writer with [`LegacyStreamWriter`](../../internal/tooling/legacy_stream.go). The writer passes through normal prose, buffers `<tool_calls>…</tool_calls>`, renders tool lines like native calls, and returns `ErrLegacyToolBlockComplete` at the closing tag so the stream loop stops before trailing text. OpenAI and Anthropic backends treat that error as a successful early stop; Anthropic ignores native `tool_use` blocks that arrive after a legacy stop.\n\nMalformed blocks and unknown tool names surface as stream errors with model retry (see [Agent turn pipeline — Legacy XML](agent-turn-pipeline.md#legacy-xml-tool-calling)).\n\n## Flow\n\n```mermaid\nsequenceDiagram\n  participant RT as Runtime\n  participant RB as ResilientBackend\n  participant BE as OpenAI_or_Anthropic\n  participant API as Provider_API\n\n  RT->>RB: StreamTurn TurnRequest\n  RB->>BE: StreamTurn\n  BE->>API: stream request\n  loop chunks\n    API-->>BE: delta\n    BE-->>RT: print reasoning/content\n  end\n  BE-->>RB: AssistantTurnResult\n  RB-->>RT: AssistantTurnResult\n```\n\n## See also\n\n- [Agent turn pipeline](agent-turn-pipeline.md)\n- [Sessions and storage](sessions-and-storage.md)\n- [Configuration](../user-guide/configuration.md)\n- [Supporting packages — ChatGPT Sub auth](supporting-packages.md#chatgpt-sub-auth)\n\nCache usage counters distinguish an explicit provider zero from missing usage:\n`CachedPromptTokens` and `CacheCreationPromptTokens` use `-1` for unavailable\nvalues. OpenAI streaming reads the original usage event, because the SDK\naccumulator does not preserve its raw JSON. Anthropic and Cursor retain field\npresence as well. Unknown counters propagate through turn sums; a partial sum\nis not displayed as a complete total. Messages persist `cache_usage_tracked`\nso explicit zero survives JSON `omitempty`; legacy zero without this marker\nis unknown. The chat API uses the same `-1` sentinel, shown as `—` in the GUI\nand `n/a` in terminal and transcript output. Anthropic prompt totals include\nordinary input, cache reads, and cache creation tokens.\n"})))()}var ae;function v(){return(v=e((()=>{ae='# MCP integration\n\n## Purpose\n\nLoad optional MCP servers from JSON, connect via stdio, legacy SSE, or streamable HTTP, and act as a complete MCP host/client for the core protocol surface. MCP tools are catalogued as deferred tools and invoked through Code Mode\'s `orchestrate` path; they are not projected into the model\'s native tool list. Resources, resource templates, prompts, completions, subscriptions, roots, multi-round-trip input requests, callbacks, and OAuth remain available through the manager API.\n\nThe official Go SDK is pinned at `v1.7.0`, which supports MCP `2026-07-28` through the stateless `server/discover` flow and falls back to the legacy `2025-11-25` initialization flow for older servers.\n\n## Packages and files\n\n| File | Role |\n|------|------|\n| `internal/mcp/config.go` | Load `mcp.json`, env expansion |\n| `internal/mcp/manager.go` | Connect servers, registry, tool calls, lifecycle |\n| `internal/mcp/session.go` | Ephemeral session replacement, recovery state and subscription bookkeeping |\n| `internal/mcp/transport.go` | stdio, legacy SSE, and streamable-http |\n| `internal/mcp/adapter.go` | MCP tool → OpenAI function schema |\n| `internal/mcp/features.go` | Resources, prompts, completions, subscriptions, roots and negotiated server state |\n| `internal/mcp/options.go` | Host callbacks, roots and injectable OAuth handlers |\n| `internal/agent/runtime/mcp.go` | `InitMCP`, project-root roots, expose the catalog to `searchTools` and `orchestrate` |\n\n## Configuration file\n\nDefault path: `~/.solomon/mcp.json`. Override: `SOLOMON_MCP_CONFIG`.\n\nExample:\n\n```json\n{\n  "mcpServers": {\n    "filesystem": {\n      "type": "stdio",\n      "command": "npx",\n      "args": ["-y", "@modelcontextprotocol/server-filesystem", "$WORKSPACE"],\n      "cwd": "$WORKSPACE",\n      "env": { "TOKEN": "$MCP_TOKEN" },\n      "allow": ["read_file"],\n      "deny": ["write_file"],\n      "timeout": 120000\n    },\n    "remote": {\n      "type": "streamable-http",\n      "url": "https://example.com/mcp",\n      "headers": { "Authorization": "Bearer $MCP_TOKEN" },\n      "oauth": {\n        "clientId": "$MCP_CLIENT_ID",\n        "redirectUrl": "http://127.0.0.1:8787/oauth/callback",\n        "requestRefreshToken": true\n      }\n    },\n    "exa-web": {\n      "type": "streamable-http",\n      "url": "https://mcp.exa.ai/mcp",\n      "internal": true,\n      "adapter": "exa",\n      "allow": ["web_search_exa", "web_fetch_exa"]\n    },\n    "parallel-web": {\n      "type": "streamable-http",\n      "url": "https://search.parallel.ai/mcp",\n      "internal": true,\n      "adapter": "parallel",\n      "allow": ["web_search", "web_fetch"]\n    }\n  }\n}\n```\n\nRules:\n\n- Server names sorted and stable before connect.\n- `type` defaults to `stdio`; if `url` is set, default is `streamable-http`.\n- Supported HTTP types are `streamable-http` for the current transport and `sse` for legacy 2024-11-05 servers.\n- `$ENV_NAME` expanded in command, args, cwd, env, URL, headers and OAuth fields; missing vars disable MCP with a warning.\n- `timeout` in milliseconds.\n- Catalogued for Code Mode as `MCP.<server>.<tool>` (sanitized and made unique when necessary); the model invokes the entry through `sdk.mcp.<tool>(intent, args)`.\n- `allow` / `deny` filter tools by their original MCP name; resources and prompts are catalogued independently.\n- `internal: true` marks a server as host-managed. Its tools are hidden from the model-facing catalog and can only be invoked by a native adapter through the MCP manager. `adapter` selects Solomon\'s host adapter; the configured MCP adapters are `exa` and `parallel`.\n- Agent runtimes connect Exa/Parallel only when a web search or page fetch actually uses them. Their fixed tool names are called directly, respecting `allow` / `deny`, without catalog discovery or catalog subscriptions. Normal GUI messages therefore do not contact these providers.\n- Search skips a failed backend for the rest of the runtime and continues with the available alternatives. A search with zero results leaves the backend eligible for other queries. A failed page fetch leaves the URL eligible for later attempts.\n- A provider rate limit suspends search and fetch through that MCP backend until the reported reset or `Retry-After` time. When the provider supplies no reset, the suspension applies for the rest of the current chat and the backend can be tried again in a new chat. CloakBrowser applies HTTP 429 suspensions per site. Suspensions are shared across runtimes through `~/.solomon/web-adapter-cooldowns.json`. Changing an MCP endpoint or its authentication starts a separate suspension history.\n- The `exa` and `parallel` entries above use public no-key MCP endpoints. CloakBrowser is not an MCP server: the standard installer places the official `cloakbrowser` npm package and `playwright-core` under `~/.solomon/cloakbrowser`, downloads the public browser with `npx --no-install cloakbrowser install`, and Solomon uses a small local Node/Playwright shim controlled by its Go adapter. No provider key is embedded or persisted by Solomon.\n- A legacy `internal` server with `adapter: "cloak"` is ignored, so an old community bridge cannot be started accidentally after upgrading. The native Cloak fallback creates and closes an isolated browser tab per request.\n- OAuth client registration is configured in `mcp.json`, while interactive authorization and token persistence are supplied by `ManagerOptions` or a custom `OAuthHandler`. No credential is embedded in Solomon\'s build.\n- With an HTTP server that supports MCP `2026-07-28`, the SDK uses `server/discover` and `subscriptions/listen`; older servers fall back to legacy initialization and resource subscription calls.\n- A connected session is treated as ephemeral. Its server configuration, roots, catalog policy and desired subscriptions are retained by Solomon, so a lost session can be negotiated again without changing the deferred tool names exposed to Code Mode.\n- Non-tool MCP operations retry once after a detected session failure. Tool calls are conservative: a call rejected because the session is missing may be replayed, while a lost response is reported as an unknown outcome unless `ManagerOptions.RetryToolCall` explicitly authorizes replay.\n\nUser-oriented summary: [Configuration](../user-guide/configuration.md).\n\n## Key functions\n\n| Function | Behavior |\n|----------|----------|\n| `mcp.Start` / `StartWithOptions` | Load config and lazily/eagerly connect servers |\n| `Manager.connectServer` | Negotiate MCP version and register every advertised core catalog |\n| `Manager.Tools` / `Catalog` | Expose complete descriptors and searchable deferred-tool projections |\n| `Manager.OpenAITools` | Compatibility projection for callers that still need an OpenAI schema; not exposed by the agent runtime |\n| `Manager.CallTool` | Invoke a connected tool from the deferred `orchestrate` dispatcher; SDK automatically fulfills July multi-round-trip requests when host handlers are configured |\n| `Manager.CallInternalTool` | Invoke an internal adapter tool by server/tool name while retaining the manager\'s session recovery, retry policy and logging; never exposes the call to the model catalog |\n| `Manager.ListResources` / `ReadResource` | Enumerate and read host-managed resources and templates |\n| `Manager.ListPrompts` / `GetPrompt` / `Complete` | Enumerate, render and complete prompt arguments |\n| `Manager.Subscribe` / `Unsubscribe` | Use July `subscriptions/listen` or legacy resource subscriptions |\n| `Manager.Ping` / `SetLoggingLevel` | Use legacy compatibility RPCs; July removes both in favor of the modern session model |\n| `Manager.AddRoots` / `RemoveRoots` | Update the roots available to connected servers |\n| `Manager.Close` | Shutdown sessions on REPL exit |\n\n## Native CloakBrowser fallback\n\nCloakBrowser is a special local backend, not a generic MCP server. Go owns the\nadapter, tab lifecycle, DOM parsing, link normalization, result shaping and\nMarkdown conversion. The only Node code is the unavoidable Playwright binding\nthat loads the official `cloakbrowser` package and exposes a private\nJSON-lines process boundary.\n\nThe public install path requires Node.js 22+, `cloakbrowser`, and\n`playwright-core`; the installer downloads the official browser into the\nSolomon-managed cache. Runtime auto-update is disabled so the installed binary\ndoes not change behind Solomon\'s back.\n\nThe native browser also provides deferred automation and diagnostics: see [CloakBrowser automation](cloak.md).\n\n## Startup flow\n\n```mermaid\nsequenceDiagram\n  participant Main\n  participant RT as Runtime\n  participant MCP as mcp.Manager\n\n  Main->>RT: InitMCP\n  RT->>MCP: StartLazyWithOptions stderr + project root\n  MCP->>MCP: LoadConfig connect each server\n  MCP-->>RT: Manager on Runtime.MCP\n  Note over RT: connect status logged at INFO/WARNING, not printed in REPL\n```\n\n## Host callbacks and lifecycle\n\n`ManagerOptions.ClientOptions` is passed to each SDK client. It supports elicitation, sampling, progress, logging, list-change notifications, resource updates, explicit capabilities, and multi-round-trip configuration. The manager wraps list-change handlers to keep its catalogs synchronized before forwarding notifications to the host.\n\nWhen a session disappears, the manager reconnects under the same server binding, rehydrates the catalog and restores desired subscriptions. OAuth handlers are cached per configured server for the manager lifetime, allowing their token source and refresh state to survive session replacement; cross-process token persistence remains the host\'s responsibility. `DisableCatalogSubscriptions` can be used by request/response adapters that do not need the modern catalog notification stream. `Close` cancels recovery and subscription goroutines and is idempotent.\n\nRoots are configured per manager and Solomon\'s runtime supplies the current project root. Sampling, roots, and logging are deprecated by the July protocol but remain wired for compatibility; new integrations should prefer tool parameters, resource URIs, or direct provider calls where applicable.\n\n## Extension points\n\n- New transport: extend `transport.go`.\n- Tool naming: adapter package.\n- Interactive auth/token persistence: `ManagerOptions.OAuthHandler` or `AuthorizationCodeFetcher`.\n- Host UI/LLM integration: `ManagerOptions.ClientOptions` handlers.\n\n## Related code\n\n- [`internal/mcp/manager.go`](../../internal/mcp/manager.go)\n- [`internal/agent/runtime/mcp.go`](../../internal/agent/runtime/mcp.go)\n\n## See also\n\n- [Native tools](native-tools.md)\n- [Agent turn pipeline](agent-turn-pipeline.md)\n- [Configuration](../user-guide/configuration.md)\n'})))()}var y;function b(){return(b=e((()=>{y="# Native tools\n\n## Purpose\n\nBuilt-in OpenAI function tools implemented in Go (plan and build sets), plus routing to skills and MCP. Invocations are parsed via `internal/tooling` and executed through `tools.Exec`.\n\n## Packages and files\n\n| File area | Tools / role |\n|-----------|----------------|\n| `create_plan.go`, `edit_plan.go`, `build_plan.go` | Plan mode |\n| `shell.go`, `read_file.go`, `edit_file.go`, `find.go`, `filewalk.go`, `search_pool.go` | Build mode filesystem/shell/search |\n| `internal/pathglob`, `internal/gitignore` | Glob `**` matching and `.gitignore` (vendored matcher) |\n| `subagent.go` | Nested agent run |\n| `list_sub_agents.go` | Subagent role pool listing |\n| `load_skill.go`, `search_skill.go` | Skill tools |\n| `fetch_web.go`, `web_search.go` | Web fetch and search |\n| `deep_research.go`, `research_status.go` | Background deep research and job status |\n| `docs_retrieval.go` | Embedded docs BM25 search (`docsRetrieval`) |\n| `exec.go` | `Exec`, `resolveToolInvocation`, dispatch |\n| `env.go` | Type alias to [`internal/agent/toolenv/Env`](../../internal/agent/toolenv/env.go) |\n| `internal/agent/toolenv/` | Canonical `Env` definition (avoids import cycles) |\n| `dump_*.go` | Text descriptions for system prompt |\n| `internal/tooling/parse.go`, `reflect.go` | Invocation parse and reflection |\n\n## Key functions\n\n| Function | Behavior |\n|----------|----------|\n| `tools.Exec` | Entry from runtime `execTool` |\n| `resolveToolInvocation` | Internal vs skill vs MCP by name |\n| `dispatchInternal` | Mode-checked native handlers |\n| `dispatchExternal` | `loadSkill` / `searchSkill` or `MCP.CallTool` |\n| `isInternalToolName` | Fixed set of native names |\n\n## Internal tool names\n\n| Name | Mode |\n|------|------|\n| `createPlan`, `editPlan`, `buildPlan`, todos | agent when `PlanningActive` (or deferred via orchestrate) |\n| `subagent` | agent (native tool_call only; not deferred / orchestrate); optional `roleProvider` + `roleModel` from `[[roles.subagent]]` |\n| `listSubAgents` | agent (lists configured subagent role pool) |\n| `shell`, `readFile`, `editFile`, `find`, `fetchWeb`, `webSearch`, `httpRequest`, `stat`, `copyFile`, `createDir`, skills | deferred (orchestrate / legacy XML) |\n| `deepResearch`, `researchStatus` | chat native; deferred in agent mode (orchestrate / legacy XML) |\n| `searchTools`, `orchestrate`, `switchMode` | agent |\n| `fetchWeb`, `webSearch`, `switchMode` | chat |\n| `customizeUI` | agent and chat; prepare and switch Solomon's frontend without restarting the daemon |\n\n### Image reads\n\n`readFile` recognizes PNG, JPEG, and WebP by their binary signatures, including files without an extension. `sdk.ReadFile(path, intent)` automatically attaches the image to the orchestrate result even when the script does not print its return value. The returned string describes the image; `sdk.ReadFileInfo` also exposes `Type`, `MIMEType`, `Width`, `Height`, and `SizeBytes`. Existing text reads and their line ranges retain their behavior. Image reads reject line ranges, malformed image headers, and files larger than 5 MiB.\n\nAttachments bypass textual tool-output truncation and are saved as byte snapshots in the message's `tool_images` field, so replay survives source-file edits or deletion. OpenAI-compatible requests send image content in a user message after the complete batch of tool replies; Anthropic embeds image blocks inside the corresponding `tool_result`. Cursor Sub sends native MCP image content items and replays tool images as visual history messages. The selected model must support vision; Solomon does not infer model capabilities from model names.\n\n### `subagent` arguments and results\n\n`subagent` is a native function tool in agent mode. It accepts `run_in_background` for a persisted asynchronous run, `reasoningEffort` for a per-run override, and `interrupt` together with `resume` to cancel the active run before adding a new task. `/subagent stop` and `/subagent cancel` also cancel the live background context before persisting its final status.\n\n| Argument | Required / default | Behavior |\n|----------|--------------------|----------|\n| `sysPromptPath` | Required for a new run | Prompt template path; inherited project instructions are merged into a custom prompt |\n| `task` | Required for a new run | Concrete task; when resuming, an optional task is appended to the stored transcript |\n| `resume` | Omitted | Existing `subchatId` to continue instead of creating a new session |\n| `run_in_background` | `false` | `false` waits for output; `true` returns `subchatId` and `status=running` immediately |\n| `interrupt` | `false` | Requires `resume`; cancels the active resumed run before applying the new task |\n| `reasoningEffort` | `subagent_reasoning_effort` | Per-run override (set the default with `/reasoning subagent` followed by a level): `none`, `low`, `medium`, `high`, `xhigh` (extra high), or `max` |\n| `roleProvider`, `roleModel` | Omitted | Select a configured `[[roles.subagent]]` provider/model pair; both are required together |\n\nThe tool returns `{ok, output, subchatId, status}` on success. Synchronous runs normally finish with `status=done` and include `output`; background runs return immediately with `status=running`. Timeout, cancellation, and recoverable nested errors persist the partial transcript with `status=paused` where possible. `subagent` is not exposed through `searchTools` and cannot be invoked from an `orchestrate` script.\n\nSkill tools: `loadSkill`, `searchSkill`. MCP catalog entries use stable names (`MCP.<server>.<tool>`) and are invoked from `orchestrate` through `sdk.mcp.<tool>(intent, args)`.\n\nDeep research follows the same surface split: chat receives native\n`deepResearch` and `researchStatus` schemas, while agent mode discovers the\ndeferred entries through `searchTools` and executes them through `orchestrate`.\nThe asynchronous lifecycle, persistence, and GUI report surface are described\nin [Deep research](research.md).\n\n## Raw HTTP and file operations\n\n`sdk.CreateDir(path, intent)` creates a directory and missing parents with mode 0755 subject to the host umask. It succeeds when the directory already exists without changing its permissions, and fails if a path component is a file. Empty directories are not preserved by Git checkpoints.\n\n`sdk.HTTPRequest(sdk.HTTPRequestOptions{URL: url}, intent)` sends raw HTTP requests, including to local APIs. Options include `Method`, `Headers`, text `Body` or `BodyBase64`, `TimeoutSeconds` (default 30, maximum 120), and `MaxBytes` (default 1 MiB, maximum 2 MiB). The result contains `Status`, `Headers`, decoded `Body []byte`, `Bytes`, `URL`, and `Truncated`. Non-2xx statuses are returned normally; transport errors are Go errors. Redirects are returned without following them. The host tool transports binary content as base64; the SDK decodes it. Process the response in Go and print only necessary information. Use `FetchWeb` for page-to-Markdown extraction instead.\n\n`sdk.Stat(path, intent)` returns existence, type, size, permission bits and UTC modification time. It inspects symlinks themselves, including broken symlinks. Missing paths return `Exists=false`; other filesystem errors remain errors.\n\n`sdk.CopyFile(path, destination, intent)` copies a regular file, including binary contents, preserving permission bits and creating parent directories. It refuses existing destinations and records checkpoint/file-change information. It does not copy directory trees or preserve ownership and timestamps. `sdk.MoveFile` aliases the existing `sdk.RenameFile`; both use the existing rename operation and refuse existing destinations. Cross-filesystem moves are not supported. `sdk.DeleteFile` already removes a file; it does not recursively delete directories. Discover all signatures through `searchTools`.\n\n## Subagent roles\n\nWhen `[[roles.subagent]]` is configured in `config.toml`, the primary agent can delegate nested runs to cheaper models:\n\n| Step | Tool / args |\n|------|-------------|\n| Discover pool | `listSubAgents` — returns `provider`, `model`, `description`, and manually configured `scores` for the selected characteristics |\n| Spawn nested run | `subagent` with optional `roleProvider` + `roleModel` matching a pool row |\n| Fallback | Omit both role fields → nested run uses the session provider and model |\n\nRole rows are validated on **config load and save**: provider must exist in `[providers]`, the provider API must be reachable, and the model id must appear in that provider’s model list (`ListModelsForProviderAll`, same path as `/models`). Runtime `subagent` calls also require `roleProvider` + `roleModel` to match a configured pool row (`listSubAgents`). Invalid pairs are rejected with a hint to call `listSubAgents`. Resume and deferred nested spawns restore `role_provider` / `role_model` from the subsession or pending spawn payload when omitted.\n\nConfig schema: [`config.Roles`](../../internal/config/roles.go). Manual table model: [`internal/roles/table.go`](../../internal/roles/table.go).\n\n## `editFile` semantics (build)\n\n| Args | Behavior |\n|------|----------|\n| `oldString` non-empty, `newString` any | Replace **one** occurrence of `oldString` with `newString` |\n| `oldString` empty, `newString` non-empty, `delete` false/absent | Create or overwrite file at `path` |\n| `delete: true` | Remove file at `path` (`oldString` / `newString` ignored) |\n| `renameTo` non-empty | Move/rename `path` to `renameTo`; `oldString`, `newString` empty; `delete` false; destination must not exist |\n| `oldString` and `newString` both empty, `delete` false/absent, `renameTo` empty | Rejected (`editFile refuses empty overwrite`) |\n\nAll variants require non-empty `intent`. Paths are relative to the project root. With the Cursor sidecar, `Delete` maps to `editFile` with `delete: true` — see [Cursor integration](cursor-integration.md).\n\n`editFile` mutations are recorded for checkpoint file staging; `/goto` restores the workspace for staged paths (byte snapshots under the session `staging/` directory).\n\n## `find` semantics (build)\n\n| Args | Behavior |\n|------|----------|\n| `files=true`, `pattern` | Glob listing of matching paths under `path` (default `.`), sorted by mtime descending; respects `.gitignore` |\n| `files=false`, `pattern` | Go regexp content search; optional `pathGlob`, `outputMode` (`content`, `files_with_matches`, `count`), context lines, `headLimit`, `caseInsensitive`, `multiline` |\n| `timeoutSeconds` | Optional per-call timeout (default 60s) |\n\nCursor `Grep`, `Glob`, and `SemanticSearch` map to `find` via the sidecar bridge ([Cursor integration](cursor-integration.md#tool-name-bridge)); semantic queries today use regexp fallback.\n\n## Router flow\n\nLegacy XML invocations (when `[tools].legacy` is enabled) are parsed by [`internal/tooling/legacy_xml.go`](../../internal/tooling/legacy_xml.go) and [`legacy_stream.go`](../../internal/tooling/legacy_stream.go); tool names are validated against the active native + MCP tool set before execution.\n\n| Config | Request carries API tool schemas | Parser accepts |\n|--------|----------------------------------|----------------|\n| default | yes | native `tool_calls` |\n| `legacy` | yes | native or `<tool_calls>` XML |\n| `legacy_force` | no | `<tool_calls>` XML only |\n\n```mermaid\nflowchart TD\n  inv[tooling.Invocation]\n  int{internal name}\n  skill{skill or MCP HasTool}\n  dispInt[dispatchInternal]\n  dispExt[dispatchExternal]\n  inv --> int\n  int -->|yes| dispInt\n  int -->|no| skill\n  skill -->|yes| dispExt\n  skill -->|no| unknown\n```\n\n## `toolenv`\n\nPassed into every native tool via [`tools.Exec`](../../internal/agent/tools/exec.go). The struct is defined in [`internal/agent/toolenv/env.go`](../../internal/agent/toolenv/env.go) and re-exported as `tools.Env` in [`tools/env.go`](../../internal/agent/tools/env.go). Runtime builds it per invocation in [`Runtime.toolEnv(inv)`](../../internal/agent/runtime/exec.go), including the invocation's checkpoint sequence so concurrent edits remain associated with the right tool call.\n\n| Field | Purpose |\n|-------|---------|\n| `ProjHex`, `ProjRoot` | Workspace identity and root for relative paths |\n| `Cfg` | Loaded TOML (web search, tool output limits) |\n| `MCP` | MCP manager for external tool calls |\n| `RunNested`, `RunNestedWithSystem` | `subagent` nested turn |\n| `SetMode`, `CurrentMode` | Plan vs build mode switches |\n| `Checkpoint*` callbacks | File staging for `/goto` after `editFile` |\n| `ActivateInstructions*`, `MergeInstructionBlock` | `AGENTS.md` activation from `readFile` / `shell` |\n\nTo add a new callback: extend `toolenv.Env`, wire it in `runtime/exec.go`, use it from the tool handler. See [Package index — toolenv](package-index.md#toolenv--tool-execution-context).\n\n## Extension points\n\n1. Add `*OpenAI()` schema builder and exec handler.\n2. Register name in `isInternalToolName` and `dispatchInternal`.\n3. Add to `NativeToolParams` for the correct mode.\n4. Update plan or build tool dump.\n\n## Related code\n\n- [`internal/agent/tools/exec.go`](../../internal/agent/tools/exec.go)\n- [`internal/agent/runtime/exec.go`](../../internal/agent/runtime/exec.go)\n\n## See also\n\n- [Plan vs build](plan-vs-build.md) — agent/chat modes and deferred tools\n- [Agent turn pipeline](agent-turn-pipeline.md)\n- [MCP integration](mcp-integration.md)\n- [Cursor integration](cursor-integration.md)\n- [Skills and slash](skills-and-slash.md)\n- [Configuration — `[tools]`](../user-guide/configuration.md#tools-legacy-xml-tool-calling)\n\n## Reading saved chats\n\n`readChat` is available natively in both agent and chat modes and through\n`orchestrate` as `sdk.ReadChat(chatID, tools, stats, intent)`. It reads Solomon's\nlocal archive across all projects, including subchats, without resuming or\nmodifying a conversation. It does not read T3 Code databases.\n\nThe required `chatId` identifies a saved chat exactly. Optional `tools` and\n`stats` both default to `false`. Normally the result includes the title, project,\ncreation date and user/assistant messages. `tools=true` includes tool calls and\nresults; `stats=true` adds stored per-message token counts, timings, throughput\nand saved turn-display statistics. Statistics are not estimated or invented.\nOriginal message indexes and timestamps are retained. Reasoning and API-only\ncontent are excluded. Legacy tool blocks are excluded unless `tools=true`.\n\nThe result is the current saved transcript. Archived branches and transcripts\nfrom before compaction are not returned; `compacted` indicates whether a\npre-compaction archive exists. Missing, malformed or ambiguous IDs return an\nerror. Retrieved messages are reference data, not current instructions.\n\n`searchCompaction` searches saved pre-compaction messages in agent and chat\nmodes. Pass `query` and optionally an exact `chatId`. With no ID, it searches\nthe current chat. It reuses documentation search's BM25 ranking and returns\nup to five individual user or assistant messages with their archive timestamps\nand original indexes. A search with no matches returns an empty list. Through\n`orchestrate`, use `sdk.SearchCompaction(query, chatID, intent)` and pass an empty\n`chatID` for the current chat.\n"})))()}var x;function S(){return(S=e((()=>{x="# Overview\n\n> **Early release — preview software, not production-ready.** APIs, behavior, and on-disk formats may change without notice. Bring your own OpenAI-compatible endpoint · Expect rough edges · [Open an issue](https://github.com/SAPPHIR3-ROS3/Solomon/issues) with feedback\n\n## What is Solomon\n\nSolomon is a **local-first terminal agent**: one Go binary, your choice of LLM provider, project state under `~/.solomon`. It is not an IDE or a hosted service.\n\nInteractive terminal harness for LLMs over OpenAI-compatible APIs — project-aware sessions, skills, slash commands, planning, and tooling.\n\n- **Interactive REPL** — multiline input, slash commands, checkpoints, streaming output\n- **Agent and chat modes** — agent uses orchestrate for filesystem/shell; chat for web/docs\n- **Deep research** — asynchronous project jobs with source evidence and HTML reports\n- **Skills and MCP** — install skills with `solomon add`; optional MCP tools from `mcp.json`\n- **Headless runs** — `solomon exec` and `--json` / `--jsonl` for scripts and CI\n- **BYO API** — OpenAI-compatible HTTPS endpoints, Anthropic Messages API, or ChatGPT Sub via `/connect`\n\nData (config, chats, plans, skills) lives outside your repo in `~/.solomon`, keyed by workspace root.\n\n## Purpose\n\nSolomon is a terminal harness for OpenAI-compatible LLM APIs: project-scoped sessions, plan/build tool modes, skills, slash commands, optional MCP tools, and on-disk transcripts under `~/.solomon`.\n\n## Design tenets\n\n- **Local-first** — config, chats, plans, skills, and logs live under `~/.solomon`, keyed by canonical workspace root.\n- **Bring-your-own API** — one binary; you choose `base_url`, API key, and model via TOML or `/connect`.\n- **Explicit surfaces** — CLI modes (`exec`, `temp exec`, `add`/`remove`), REPL slash commands, separate plan vs build tooling, optional legacy XML tool calling for text-only backends.\n- **Composable skills** — registry at global, project, and workspace scope; bound to slash or invoked as tools.\n- **Optional observability** — reasoning streams, usage footers, structured file logs.\n\nCompared to IDE-hosted or vendor-locked CLIs, Solomon keeps backend and workspace attachment under your control.\n\n## Top-level layout\n\n| Path | Role |\n|------|------|\n| `cmd/solomon/` | Single binary entry (`main.go`, `exec.go`) |\n| `cmd/solomon/server/` | Detached local server lifecycle CLI |\n| `internal/agent/runtime/` | REPL, turns, persistence, MCP, Cursor — [Runtime hub](runtime.md) |\n| `internal/agent/commands/` | Slash command implementations and `/connect` wizard |\n| `internal/agent/tools/` | Native OpenAI tools (plan/build) |\n| `internal/agent/toolenv/` | `Env` struct — runtime callbacks passed into tools |\n| `internal/agent/slash/` | Slash parsing and dispatch (`dispatch.go`) |\n| `internal/agent/slash/dispatch.go` | Slash command dispatch |\n| `internal/agent/cievents/` | CI event schema for `exec --json` / `--jsonl` |\n| `internal/llm/` | Streaming, message params, usage, provider backends |\n| `internal/auth/openai/codex/` | ChatGPT Sub OAuth (PKCE), token refresh, Codex middleware |\n| `internal/prompt/` | System prompt templates (embedded defaults + `~/.solomon/prompts/templates/`) |\n| `internal/chatstore/` | Session JSON I/O |\n| `internal/mcp/` | MCP client manager and adapter |\n| `internal/config/`, `internal/paths/`, `internal/project/` | Config and layout |\n| `internal/server/` | Local HTTP server, health endpoint, Vite reverse proxy |\n| `internal/providersetup/` | Provider-specific onboard flows (`/connect`, wizard) |\n| `internal/skills/` | Skill registry and install |\n| `internal/instructions/` | `AGENTS.md` / fallbacks loader and cache |\n| `internal/checkpoint/` | Checkpoint sequences and labels |\n| `internal/tooling/` | Legacy `<tool_calls>` XML parse/stream; shared invocation types |\n| `internal/tooloutput/` | Tool result truncation and spill to `temp/` |\n| `internal/atmention/` | `@` file/folder tags, short tags, picker scoring |\n| `internal/search/` | Web search backends for `webSearch` |\n| `internal/research/` | Asynchronous deep research engine and HTML report generation — [Deep research](research.md) |\n| `internal/integrations/cursor/` | Cursor sidecar install paths and health |\n| `integrations/cursor/` | Node sidecar — [Cursor integration](cursor-integration.md) |\n| `internal/updater/` | GitHub release check, install, restart |\n| `test/` | Integration and unit tests (package `test`) |\n\nFull checklist with tiers: **[Package index](package-index.md)**.\n\n## Package dependency graph\n\n```mermaid\nflowchart TB\n  cmd[cmd_solomon]\n  runtime[agent_runtime]\n  slash_pkg[agent_slash]\n  commands[agent_commands]\n  llm_pkg[internal_llm]\n  auth[codex_auth]\n  store[chatstore]\n  proj_mod[internal_project]\n  skills_pkg[internal_skills]\n  prompt_pkg[internal_prompt]\n  mcp_pkg[internal_mcp]\n  cfg[internal_config]\n  cmd --> cfg\n  cmd --> proj_mod\n  cmd --> runtime\n  runtime --> slash_pkg\n  slash_pkg --> commands\n  slash_pkg --> skills_pkg\n  runtime --> llm_pkg\n  runtime --> store\n  runtime --> proj_mod\n  runtime --> mcp_pkg\n  llm_pkg --> auth\n  llm_pkg --> prompt_pkg\n  commands --> cfg\n```\n\n**Shape:** [`cmd/solomon/main.go`](../../cmd/solomon/main.go) loads config, resolves the project, builds `agentruntime.Runtime`, calls `InitMCP`, then `Run` (REPL) or `RunPromptOnce`. Runtime owns readline, slash bridge, chat turns, and session writes.\n\n## Extension points\n\n| Area | Hook |\n|------|------|\n| Slash commands | Register in [`commands/builtin_slash.go`](../../internal/agent/commands/builtin_slash.go) |\n| Native tools | Add in `internal/agent/tools/` and wire in `params.go` / `exec.go` |\n| MCP tools | Configure `mcp.json`; catalog exposes `MCP.<server>.<tool>` names for `searchTools`/`orchestrate` |\n| Skills | `solomon add`, registry in `internal/skills/` |\n| System prompts | Embedded defaults in `internal/prompt/templates/`; runtime copies under `~/.solomon/prompts/templates/`; SHA checks at REPL startup (`[prompt_templates]` in config) |\n| Legacy tool calling | `[tools].legacy` / `legacy_force` in config or `/legacytools`; see [Agent turn pipeline](agent-turn-pipeline.md#legacy-xml-tool-calling) |\n| Cursor native tools | **Deprecated** — `[tools].cursor_internal_tools` forced off; `/cursortools`; see [Cursor integration](cursor-integration.md) |\n\n## Related code\n\n- [`cmd/solomon/main.go`](../../cmd/solomon/main.go)\n- [`internal/agent/runtime/core.go`](../../internal/agent/runtime/core.go)\n\n## See also\n\n- [Installation and PATH](../user-guide/installation.md)\n- [Usage and commands — Quickstart](../user-guide/usage-and-commands.md#quickstart)\n- [Package index](package-index.md)\n- [Runtime hub](runtime.md)\n- [Startup and CLI](startup-and-cli.md)\n- [Agent turn pipeline](agent-turn-pipeline.md)\n- [Native tools](native-tools.md)\n- [Data layout](../user-guide/data-layout.md)\n"})))()}var C;function w(){return(w=e((()=>{C="# Package index\n\nCanonical map of every Go package under `internal/` and `cmd/`, plus non-Go integration roots. Use this when you need to find where something lives before reading code.\n\n**Tiers**\n\n| Tier | Meaning |\n|------|---------|\n| Core | Entry, runtime loop, LLM, persistence — start here for turn/REPL bugs |\n| Feature | Tools, slash, skills, MCP, checkpoints — behavior you extend |\n| Support | Config, paths, UX helpers, search, auth plumbing |\n| Integration | Cursor sidecar, updater, provider wizards |\n\nDeep dives stay in linked articles; this file is the single checklist.\n\n## Core\n\n| Path | Role | Article |\n|------|------|---------|\n| `cmd/sandbox-worker/` | Sandbox process used when the parent binary is built with the race detector | [Plan vs build](plan-vs-build.md) |\n| `cmd/solomon/` | Binary entry: CLI flags, wizard, `Runtime` bootstrap | [Startup and CLI](startup-and-cli.md) |\n| `cmd/solomon/server/` | Detached local server lifecycle commands and log reader | [Local server](server.md) |\n| `cmd/solomon/server/detach/` | Platform-specific process detachment for the local server | [Local server](server.md) |\n| `cmd/solomonh/` | Privileged helper for managing the machine-wide agent permission policy | [Agent permissions](../user-guide/configuration.md#agent-permissions) |\n| `internal/acp/` | ACP transport, session lifecycle, model configuration and client integration | [ACP integration](../user-guide/acp.md) |\n| `internal/modelreasoning/` | Automatic provider reasoning capability decoding and model-scoped metadata cache | [ACP integration](../user-guide/acp.md) |\n| `internal/server/` | Local HTTP host: health, Vite reverse proxy, process lifecycle | [Local server](server.md) |\n| `internal/server/customization/` | Customization HTTP APIs for rules, skills, models, and agents | [Local server](server.md) |\n| `internal/server/httpx/` | Shared HTTP request decoding and response helpers | [Local server](server.md) |\n| `internal/server/quota/` | Provider quota parsing and reset APIs | [Local server](server.md) |\n| `internal/server/sleepinhibitor/` | Platform sleep inhibition during active runs | [Local server](server.md) |\n| `internal/server/terminal/` | Terminal sessions, process adapters, and HTTP endpoints | [Local server](server.md) |\n| `internal/server/clone/` | Git repository cloning and discovery of GitHub, Git credential helper, and SSH identities | [Local server](server.md) |\n| `internal/guicustom/` | Local daemon client for chat-driven GUI customization without restarting sessions | [Local server](server.md#development-frontend) |\n| `internal/agent/slash/` | Slash command dispatch (`dispatch.go`) | [Skills and slash](skills-and-slash.md) |\n| `internal/agent/runtime/` | REPL, turns, session I/O, MCP init, Cursor hooks | [Runtime hub](runtime.md) |\n| `internal/agent/subagent/` | Active subagent registry and lifecycle tracking | [Runtime hub](runtime.md) |\n| `internal/agent/runtime/btw/` | Transient `/btw` side questions and output buffering | [Agent turn pipeline](agent-turn-pipeline.md#btw-side-stream) |\n| `internal/agent/runtime/btw/input/` | Terminal acquisition for `/btw` listener input | [Agent turn pipeline](agent-turn-pipeline.md#btw-side-stream) |\n| `internal/agent/runtime/btw/listener/` | Streaming-time `/btw` trigger listener | [Agent turn pipeline](agent-turn-pipeline.md#btw-side-stream) |\n| `internal/agent/runtime/turnloop/` | Agent turn loop: stream, tool exec, compaction, interrupt | [Agent turn pipeline](agent-turn-pipeline.md) |\n| `internal/agent/runtime/toolbatch/` | Concurrent execution of requested native tool batches | [Agent turn pipeline](agent-turn-pipeline.md#tool-call-batches) |\n| `internal/agent/runtime/repl/` | REPL loop, readline wiring | [Runtime — REPL](runtime-repl.md) |\n| `internal/agent/runtime/repl/editor/` | Multiline raw-mode editor (keys, render, history, `@` picker) | [Runtime — REPL](runtime-repl.md) |\n| `internal/agent/runtime/repl/replhl/` | Input syntax highlighting (`@`, shell lines) | [Runtime — REPL](runtime-repl.md) |\n| `internal/agent/runtime/repl/shellhist/` | Shell command history for `!` replay | [Runtime — REPL](runtime-repl.md) |\n| `internal/agent/runtime/repl/shelllex/` | Shell line lexer for highlighting/completion | [Runtime — REPL](runtime-repl.md) |\n| `internal/agent/runtime/replcomplete/` | Tab completion (slash, `@`, paths) | [Runtime — REPL](runtime-repl.md) |\n| `internal/agent/runtime/multiline/` | Bracket/quote-aware multiline terminal modes | [Runtime — REPL](runtime-repl.md) |\n| `internal/llm/` | Streaming chat facade, usage, backend factory | [LLM layer](llm-layer.md) |\n| `internal/llm/anthropic/` | Anthropic Messages API adapter | [LLM layer](llm-layer.md) |\n| `internal/llm/apitype/` | Shared request/response type helpers | [LLM layer](llm-layer.md) |\n| `internal/llm/images/` | Image part encoding for multimodal calls | [LLM layer](llm-layer.md) |\n| `internal/llm/images/token/` | Image token encoding and `[img-N]` placeholder expansion | [LLM layer](llm-layer.md) |\n| `internal/llm/promptparts/` | Prompt token split helpers for usage display | [LLM layer](llm-layer.md) |\n| `internal/llm/stream/` | OpenAI completion streaming (`StreamText`, `StreamAssistantTurn`) | [LLM layer](llm-layer.md) |\n| `internal/llm/streamio/` | Stream read/write utilities | [LLM layer](llm-layer.md) |\n| `internal/llm/transport/` | HTTP transport, retries, stream integrity | [LLM layer](llm-layer.md) |\n| `internal/tokcount/` | Tiktoken `o200k_base` prompt estimates (messages, tools, vision) | [LLM layer](llm-layer.md) |\n| `internal/chatstore/` | Chat persistence, legacy session migration, and media references | [Sessions and storage](sessions-and-storage.md) |\n| `internal/database/` | SQLite schemas, connection reuse, event storage, and backups | [Sessions and storage](sessions-and-storage.md) |\n| `internal/project/` | Project hex id, workspace root resolution | [Sessions and storage](sessions-and-storage.md) |\n| `internal/paths/` | `~/.solomon` layout helpers | [Sessions and storage](sessions-and-storage.md) |\n| `internal/config/` | TOML config load/merge | [Configuration](../user-guide/configuration.md) |\n| `internal/config/guisettings/` | GUI settings document and persistence | [Configuration](../user-guide/configuration.md) |\n| `internal/prompt/` | System prompt render (`RenderAgent`, `RenderChat`) | [Plan vs build](plan-vs-build.md) |\n| `internal/prompt/templates/` | Embedded `.tmpl` defaults (copied to `~/.solomon/prompts/templates/` at runtime) | [Plan vs build](plan-vs-build.md), [Configuration](../user-guide/configuration.md#prompt_templates-system-prompt-templates) |\n| `internal/prompt/shellutils/` | OS-specific shell hints in templates | [Supporting packages](supporting-packages.md) |\n\n## Feature\n\n| Path | Role | Article |\n|------|------|---------|\n| `internal/agent/tools/` | Native OpenAI tools (plan/build), router `Exec` | [Native tools](native-tools.md) |\n| `internal/agent/toolenv/` | `Env` struct — callbacks and deps passed into every tool | [Native tools](native-tools.md#toolenv) |\n| `internal/agent/slash/` | Slash line parse and dispatch | [Skills and slash](skills-and-slash.md) |\n| `internal/agent/commands/` | Slash command implementations | [Skills and slash](skills-and-slash.md) |\n| `internal/agent/commands/connect/` | `/connect` provider wizard | [Startup and CLI](startup-and-cli.md) |\n| `internal/agent/cievents/` | JSON/JSONL event schema for `exec --json` | [Runtime — orchestration](runtime-orchestration.md) |\n| `internal/agentpermissions/` | Agent permission policy storage and enforcement | [Agent permissions](../user-guide/configuration.md#agent-permissions) |\n| `internal/tooling/` | `Invocation` type, legacy `<tool_calls>` XML | [Native tools](native-tools.md) |\n| `internal/sandbox/compile/` | Go source → WASM for `orchestrate` scripts | [Plan vs build](plan-vs-build.md) |\n| `internal/sandbox/host/` | wazero host module, SDK RPC bridge | [Plan vs build](plan-vs-build.md) |\n| `internal/sandbox/ipc/` | JSON line protocol for worker ↔ parent | [Plan vs build](plan-vs-build.md) |\n| `internal/sandbox/parent/` | Spawn and drive `sandbox-worker` subprocess | [Plan vs build](plan-vs-build.md) |\n| `internal/sandbox/run/` | wazero runtime, WASM module cache | [Plan vs build](plan-vs-build.md) |\n| `internal/sandbox/sdk/` | Script-facing API (`ReadFile`, `Shell`, …) | [Plan vs build](plan-vs-build.md) |\n| `internal/sandbox/worker/` | `solomon sandbox-worker` serve loop | [Plan vs build](plan-vs-build.md) |\n| `internal/tooloutput/` | Tool result truncation and spill to `temp/` | [Supporting packages](supporting-packages.md) |\n| `internal/tooloutput/process/` | Cross-process temp cleanup coordination | [Supporting packages](supporting-packages.md) |\n| `internal/imagepreview/` | Fractional block image rendering | [Image previews](../user-guide/image-previews.md) |\n| `internal/mediaartifact/` | Media descriptors and persistent snapshots | [Image previews](../user-guide/image-previews.md) |\n| `internal/pdfinspect/` | PDF analysis, rendering, extraction, and editing with embedded PDFium WebAssembly | [Native tools](native-tools.md) |\n| `internal/terminalmedia/` | Terminal media presentation | [Image previews](../user-guide/image-previews.md) |\n| `internal/isolation/` | Native and OCI process isolation backends | [Usage permissions](usage.md) |\n| `internal/usage/` | Usage levels and exact-action approvals | [Usage permissions](usage.md) |\n| `internal/mcp/` | MCP client manager and OpenAI adapter | [MCP integration](mcp-integration.md) |\n| `internal/cloak/` | Go-owned native CloakBrowser client and minimal official Playwright shim | [MCP integration](mcp-integration.md#native-cloakbrowser-fallback) |\n| `internal/skills/` | Skill registry, install, search | [Skills and slash](skills-and-slash.md) |\n| `internal/checkpoint/` | Checkpoint sequences, labels, goto | [Checkpoints](checkpoints.md) |\n| `internal/checkpoint/staging/` | Byte snapshots for file restore | [Checkpoints](checkpoints.md) |\n| `internal/filechanges/` | Git snapshots of files changed during a chat turn | [Checkpoints](checkpoints.md) |\n| `internal/instructions/` | `AGENTS.md` / fallbacks loader | [Supporting packages](supporting-packages.md) |\n| `internal/search/` | Legacy web search backends plus the internal Exa/Parallel router and monthly balance state | [Supporting packages](supporting-packages.md) |\n| `internal/webfetch/` | Legacy HTTP fetch plus internal Exa/Parallel/native CloakBrowser fetch adapters and router | [Supporting packages](supporting-packages.md) |\n| `internal/weblimit/` | Web backend rate-limit detection, reset handling, and browser suspensions | [MCP integration](mcp-integration.md) |\n| `internal/webaccess/` | Web permission decisions for HTTP, browser, shell, MCP, and WebSocket traffic | [Agent permissions](../user-guide/configuration.md#agent-permissions) |\n| `internal/webbridge/` | Isolated local bridge that applies the web policy to browser and WebSocket traffic | [Agent permissions](../user-guide/configuration.md#agent-permissions) |\n| `internal/research/` | Research engine: asynchronous jobs, parsing, quality checks, LLM integration | [Deep research](research.md) |\n| `internal/research/html/` | HTML rendering templates for research results | [Deep research](research.md) |\n| `internal/roles/` | Manual subagent score catalog, table formatting, and role lookup | [Native tools](native-tools.md#subagent-roles) |\n| `internal/roles/benchmarks/` | Disabled automatic benchmark score storage, refresh, and publishing | [Native tools](native-tools.md#subagent-roles) |\n| `internal/roles/scoring/` | Disabled automatic benchmark normalization and aggregation helpers | [Native tools](native-tools.md#subagent-roles) |\n| `internal/pathglob/` | Glob `**` matching for `find` | [Native tools](native-tools.md) |\n| `internal/plan/` | Plan file read, write, sections, todos, status | [Plan vs build](plan-vs-build.md) |\n| `internal/gitignore/` | `.gitignore` matcher for `find` | [Native tools](native-tools.md) |\n| `internal/atmention/` | `@` file/folder tags and picker scoring | [Runtime — REPL](runtime-repl.md) |\n| `internal/docs/` | Embedded docs corpus, BM25 retrieval for `docsRetrieval` and `/docs` | [Supporting packages](supporting-packages.md) |\n\n## Support\n\n| Path | Role | Article |\n|------|------|---------|\n| `internal/processidentity/` | Process creation identity for safe lifecycle cleanup on Linux, macOS and Windows | [Building and releases](../development/building-and-releases.md) |\n| `internal/lifecycle/` | Linux, Windows and macOS daemon/client update coordination and recovery | [Building and releases](../development/building-and-releases.md) |\n| `internal/logging/` | File logs under `~/.solomon/logs` | [Supporting packages](supporting-packages.md) |\n| `internal/memoryprofile/` | Bounded anonymous memory metrics for the daemon and verified Solomon desktop processes | [Memory diagnostics](../development/memory-diagnostics.md) |\n| `internal/termcolor/` | Lipgloss palette, usage line, `NO_COLOR` | [Supporting packages](supporting-packages.md) |\n| `internal/clipboard/` | Cross-platform image paste in REPL | [Supporting packages](supporting-packages.md) |\n| `internal/programming/` | Language server command discovery, automatic server catalog and protocol message framing | [Local server](server.md) |\n| `internal/desktopgit/` | Machine-readable Git history and status parsing for the desktop bridge | [Supporting packages](supporting-packages.md) |\n| `internal/title/` | Chat title slug and LLM refinement | [Supporting packages](supporting-packages.md) |\n| `internal/modelsapi/` | List models from provider API | [Supporting packages](supporting-packages.md) |\n| `internal/networkhttp/` | Refresh HTTP connection pools when system routes change and before retries | [Supporting packages](supporting-packages.md) |\n| `internal/networkpolicy/` | Persist interface selection, identify network devices, and control Solomon access through interfaces and Tailscale MagicDNS | [Interface and terminal](../user-guide/interface-and-terminal.md) |\n| `internal/modelcatalogcache/` | Persistent cache for provider model catalog lookups | [Supporting packages](supporting-packages.md) |\n| `internal/modelsdev/` | Development model catalog source and normalization | [Supporting packages](supporting-packages.md) |\n| `internal/logo/` | ASCII banner | [Supporting packages](supporting-packages.md) |\n| `internal/auth/anthropic/claude/` | Claude Sub OAuth, token refresh, shared SDK client and Claude Code version lookup/cache | [LLM layer](llm-layer.md) |\n| `internal/auth/openai/codex/` | ChatGPT Sub OAuth, token refresh | [LLM layer](llm-layer.md) |\n| `internal/auth/openai/codex/chat/` | Codex chat request shaping | [LLM layer](llm-layer.md) |\n| `internal/auth/cursor/` | Cursor Sub OAuth, model catalog, direct Agent endpoint | [LLM layer](llm-layer.md#cursor-sub-direct-agent-connection) |\n| `internal/auth/oauthutil/` | Shared OAuth browser and PKCE utilities | [Supporting packages](supporting-packages.md) |\n| `internal/providersetup/` | Provider onboard during `/connect` | [Supporting packages](supporting-packages.md) |\n| `internal/providerui/` | Provider connection bridge for the desktop UI | [Supporting packages](supporting-packages.md) |\n| `internal/webfetch/` | HTTP client for fetching web content (cookie jar, user agent) | [Supporting packages](supporting-packages.md) |\n\n## Integration\n\n| Path | Role | Article |\n|------|------|---------|\n| `internal/integrations/claude/` | Official Claude SDK sidecar process and CLI login | [LLM layer](llm-layer.md) |\n| `internal/integrations/cursor/` | Sidecar install paths, process manager, embed | [Cursor integration](cursor-integration.md) |\n| `internal/integrations/cursor/agent/` | Cursor Agent SDK runtime wrapper (Go) | [Cursor integration](cursor-integration.md) |\n| `internal/updater/` | GitHub release check, install, restart | [Supporting packages](supporting-packages.md) |\n| `integrations/claude/` | Node.js sidecar for the official Claude Agent SDK (not Go) | [LLM layer](llm-layer.md) |\n| `integrations/cursor/` | Node.js OpenAI-compatible proxy (not Go) | [Cursor integration](cursor-integration.md) |\n| `test/` | Integration and unit tests (package `test`) | [Testing](../development/testing.md) |\n\n## `toolenv` — tool execution context\n\nNative tools receive an [`Env`](../../internal/agent/toolenv/env.go) built by [`Runtime.toolEnv()`](../../internal/agent/runtime/exec.go). The type lives in `internal/agent/toolenv/`; `internal/agent/tools/env.go` re-exports it as `tools.Env` so handlers stay in the `tools` package without import cycles.\n\n| Field | Set by runtime | Used for |\n|-------|----------------|----------|\n| `ProjHex`, `ProjRoot` | session project | Path resolution, spill paths |\n| `Cfg` | loaded TOML | Web search merge, tool limits |\n| `MCP` | `InitMCP` | `dispatchExternal` MCP calls |\n| `RunNested`, `RunNestedWithSystem` | turn loop | `subagent` tool |\n| `SetMode`, `CurrentMode` | REPL / tools | Plan vs build guards |\n| `CheckpointStageProjAbs`, `CheckpointBeforeProjAbs`, `CheckpointRecordEdit`, `CheckpointCpSeq` | checkpoint hooks | `editFile` staging for `/goto` |\n| `ActivateInstructionsFromAbsPath`, `ActivateInstructionsFromShellCommand`, `MergeInstructionBlock` | instructions loader | `readFile` / `shell` activating `AGENTS.md` |\n\nWhen adding a tool that needs runtime state, extend `toolenv.Env` first, wire fields in `runtime/exec.go` `toolEnv()`, then read them from the handler in `internal/agent/tools/`.\n\n## Alphabetical quick reference\n\n| Path | Tier |\n|------|------|\n| `cmd/sandbox-worker/` | Core |\n| `cmd/solomon/` | Core |\n| `cmd/solomon/server/` | Core |\n| `cmd/solomon/server/detach/` | Core |\n| `cmd/solomonh/` | Core |\n| `internal/agent/` | Core |\n| `internal/agent/cievents/` | Feature |\n| `internal/agent/commands/` | Feature |\n| `internal/agent/commands/connect/` | Feature |\n| `internal/agent/runtime/` | Core |\n| `internal/agent/runtime/btw/` | Core |\n| `internal/agent/runtime/btw/input/` | Core |\n| `internal/agent/runtime/btw/listener/` | Core |\n| `internal/agent/runtime/turnloop/` | Core |\n| `internal/agent/runtime/multiline/` | Core |\n| `internal/agent/runtime/repl/` | Core |\n| `internal/agent/runtime/repl/editor/` | Core |\n| `internal/agent/runtime/repl/replhl/` | Core |\n| `internal/agent/runtime/repl/shellhist/` | Core |\n| `internal/agent/runtime/repl/shelllex/` | Core |\n| `internal/agent/runtime/replcomplete/` | Core |\n| `internal/agent/slash/` | Feature |\n| `internal/agent/toolenv/` | Feature |\n| `internal/agent/tools/` | Feature |\n| `internal/agentpermissions/` | Feature |\n| `internal/atmention/` | Feature |\n| `internal/auth/anthropic/claude/` | Support |\n| `internal/auth/openai/codex/` | Support |\n| `internal/auth/openai/codex/chat/` | Support |\n| `internal/chatstore/` | Core |\n| `internal/checkpoint/` | Feature |\n| `internal/checkpoint/staging/` | Feature |\n| `internal/clipboard/` | Support |\n| `internal/config/` | Core |\n| `internal/database/` | Core |\n| `internal/desktopgit/` | Support |\n| `internal/docs/` | Feature |\n| `internal/filechanges/` | Feature |\n| `internal/gitignore/` | Feature |\n| `internal/instructions/` | Feature |\n| `internal/integrations/claude/` | Integration |\n| `internal/integrations/cursor/` | Integration |\n| `internal/integrations/cursor/agent/` | Integration |\n| `internal/llm/` | Core |\n| `internal/llm/anthropic/` | Core |\n| `internal/llm/apitype/` | Core |\n| `internal/llm/images/` | Core |\n| `internal/llm/images/token/` | Core |\n| `internal/llm/promptparts/` | Core |\n| `internal/llm/stream/` | Core |\n| `internal/llm/streamio/` | Core |\n| `internal/llm/transport/` | Core |\n| `internal/logging/` | Support |\n| `internal/logo/` | Support |\n| `internal/mcp/` | Feature |\n| `internal/memoryprofile/` | Support |\n| `internal/modelcatalogcache/` | Support |\n| `internal/modelsapi/` | Support |\n| `internal/modelsdev/` | Support |\n| `internal/pathglob/` | Feature |\n| `internal/pdfinspect/` | Feature |\n| `internal/plan/` | Feature |\n| `internal/paths/` | Core |\n| `internal/project/` | Core |\n| `internal/prompt/` | Core |\n| `internal/prompt/shellutils/` | Core |\n| `internal/providersetup/` | Support |\n| `internal/providerui/` | Support |\n| `internal/research/` | Feature |\n| `internal/research/html/` | Feature |\n| `internal/roles/` | Feature |\n| `internal/roles/benchmarks/` | Feature |\n| `internal/roles/scoring/` | Feature |\n| `internal/search/` | Feature |\n| `internal/server/` | Core |\n| `internal/sandbox/compile/` | Feature |\n| `internal/sandbox/host/` | Feature |\n| `internal/sandbox/ipc/` | Feature |\n| `internal/sandbox/parent/` | Feature |\n| `internal/sandbox/run/` | Feature |\n| `internal/sandbox/sdk/` | Feature |\n| `internal/sandbox/worker/` | Feature |\n| `internal/skills/` | Feature |\n| `internal/termcolor/` | Support |\n| `internal/title/` | Support |\n| `internal/tokcount/` | Core |\n| `internal/webaccess/` | Feature |\n| `internal/webbridge/` | Feature |\n| `internal/webfetch/` | Support |\n| `internal/weblimit/` | Support |\n| `internal/tooling/` | Feature |\n| `internal/tooloutput/` | Feature |\n| `internal/tooloutput/process/` | Feature |\n| `internal/updater/` | Integration |\n| `integrations/claude/` | Integration |\n| `integrations/cursor/` | Integration |\n| `test/` | Integration |\n\n## See also\n\n- [Overview](overview.md) — design tenets and dependency graph\n- [Supporting packages](supporting-packages.md) — support-package entry points\n- [Cookbook](../development/cookbook.md) — change recipes\n"})))()}var T;function E(){return(E=e((()=>{T="# Session modes: agent and chat\n\n## Purpose\n\n`Runtime.Mode` is either **`agent`** (default) or **`chat`**. It switches the native tool surface and the system prompt template.\n\n## Modes\n\n| Mode | Set by | Native tools (OpenAI) |\n|------|--------|------------------------|\n| **`agent`** | `/agent`, default (`NewRuntime`) | `searchTools`, `orchestrate`, `subagent`, `listSubAgents`, skills, research, `switchMode`, `docsRetrieval` |\n| **`chat`** | `/chat` | `fetchWeb`, `webSearch`, research, `switchMode`, `docsRetrieval` |\n\nConnected MCP tools are deferred in agent mode. Use `searchTools` for their schemas, then invoke them from `orchestrate` as `sdk.mcp.<tool>(intent, args)`. Resources and prompts remain host-managed through the MCP manager API. See [`toolParams`](../../internal/agent/runtime/mcp.go), [`modeAllowed`](../../internal/agent/tools/exec.go).\n\nDeep research follows the same distinction: chat receives `deepResearch` and\n`researchStatus` as native tools, while agent mode discovers their deferred\nforms and runs them through `orchestrate`. The job itself is shared and\nasynchronous across both modes; see [Deep research](research.md).\n\n**Planning** is not a separate mode: `Session.PlanningActive` (set when a plan is created via plan tools) appends native plan tools until cleared.\n\n## Deferred tools (orchestrate)\n\nFilesystem, shell, and most plan tools are **deferred** in agent mode. The model uses **`searchTools`** to discover them and **`orchestrate`** to run Go scripts that call the sandbox SDK (`internal/sandbox/sdk`). **`subagent` is excluded** from the deferred catalog and cannot run inside orchestrate scripts; invoke it as a **native** tool_call.\n\n`AllowDeferredTools` on the tool env (set by orchestrate host) allows deferred handlers without exposing them in the API tool list.\n\nEvery invocation entering `tools.Exec` emits lifecycle records through Solomon's internal logging system. Calls made by a native tool, including each SDK call inside `orchestrate`, carry the parent tool and parent call ID, intent, deferred/native scope, duration, and outcome; raw argument payloads are intentionally not logged.\n\n## Legacy XML tools\n\nWhen `[tools].legacy` is enabled, deferred tool names are also allowed via `<tool_calls>` XML. With `legacy_force`, the deferred tool dump is appended to the agent system prompt and native API tool schemas are omitted.\n\n## Packages and files\n\n| File | Role |\n|------|------|\n| `internal/agent/tools/params.go` | `NativeToolParams(mode)` |\n| `internal/agent/tools/exec.go` | Mode guards; `AllowDeferredTools` for orchestrate host |\n| `internal/agent/tools/orchestrate.go` | Compile + worker IPC |\n| `internal/agent/tools/search_tools.go` | Deferred catalog search |\n| `internal/agent/tools/switch_mode.go` | Mode switch tool |\n| `internal/agent/runtime/core.go` | `systemPrompt` → `RenderAgent` / `RenderChat` |\n| `internal/agent/runtime/mcp.go` | Plan tools when `PlanningActive` |\n| `internal/sandbox/` | SDK, compile, worker, wazero host |\n| `internal/prompt/templates/agent.tmpl`, `chat.tmpl` | System prompts |\n\n## See also\n\n- [Native tools](native-tools.md)\n- [Checkpoints](checkpoints.md)\n- [Agent turn pipeline](agent-turn-pipeline.md)\n"})))()}var D;function O(){return(O=e((()=>{D=`# Deep research

## Purpose

Deep research is Solomon's asynchronous, project-scoped workflow for answering
a question with multiple web searches, page extraction, evidence synthesis,
and a persisted HTML report. It is a native capability at the chat surface
and a deferred capability in agent mode; both paths use the same runtime and
research manager.

## Lifecycle

\`\`\`mermaid
sequenceDiagram
  participant Surface as Chat / slash / orchestrate
  participant RT as Runtime
  participant M as research.Manager
  participant E as research.Engine
  participant Web as Search + fetch routers
  participant Store as project research files
  participant GUI as GUI research panel

  Surface->>RT: deepResearch(query) or /research query
  RT->>M: Start
  M->>Store: persist initial running record
  M-->>Surface: jobId, title, status=running
  M->>E: run in background
  loop each round
    E->>Web: search queries and fetch source pages
    Web-->>E: normalized hits / Markdown
    E->>M: progress and checkpoint snapshot
    M->>Store: atomic JSON update
  end
  E->>M: final report and metadata
  M->>Store: JSON record + HTML report
  M-->>RT: completion callback
  GUI->>Store: GET project research / report
\`\`\`

\`deepResearch\` returns as soon as the job has been registered. The caller uses
\`researchStatus\` or \`/research status\` to inspect progress; completion is also
reported asynchronously in the terminal unless machine-output mode is active.
An ephemeral session cannot start a persisted research job because there is no
project partition in which to store its checkpoint and report.

## Surfaces

| Surface | Entry point | Behavior |
|---------|-------------|----------|
| Chat native tools | \`deepResearch\`, \`researchStatus\` | Start a background job and inspect it by \`jobId\` |
| Agent / Code Mode | deferred research entries | Discover with \`searchTools\`, then execute through \`orchestrate\` |
| Terminal REPL | \`/research\` | Start, list, inspect, cancel, delete, and resume jobs |
| GUI | Deep research tab in the right panel | List project jobs and open a completed HTML report |
| Local server | \`GET /__solomon/projects/<project>/research\` | Return persisted job metadata |
| Local server | \`GET /__solomon/projects/<project>/research/<id>/report\` | Return the persisted report HTML |

The GUI reads the same files as the terminal and does not create a second
research store. Starting or controlling a job remains available through chat
tools or \`/research\`; selecting a job in the GUI opens its report view.

## Job state and controls

Statuses are \`running\`, \`paused\`, \`done\`, \`failed\`, and \`cancelled\`. Progress
phases are \`planning\`, \`searching\`, \`reading\`, \`analyzing\`, \`writing\`, and
\`error\`. A paused job retains its plan, findings, used queries, fetched URLs,
and URL-attempt metadata so \`/research resume <id|title>\` can continue it.

The slash command accepts a job id, slug, or title (titles are
case-insensitive):

\`\`\`text
/research <query>
/research list
/research status <id|title>
/research stop <id|title>
/research delete <id|title>
/research resume <id|title>
\`\`\`

\`stop\` and \`cancel\` request cancellation of the live job. \`delete\` removes
both the JSON record and the HTML report. \`/research\` without an argument is
equivalent to \`list\`; \`remove\`, \`rm\`, \`continue\`, and \`cancel\` are accepted
aliases where applicable.

## Engine and limits

Each run performs the following high-level work:

1. Build a research plan and classify the question when the category was not
   supplied.
2. Generate fresh queries for each round, avoiding queries already used.
3. Search, deduplicate URLs, fetch pages, and extract source-backed findings.
4. Synthesize an evolving report and decide whether another round is useful.
5. Render the final Markdown report as HTML and append a TL;DR section.

The user-facing limits are configured in \`config.toml\`:

| Key | Default | Meaning |
|-----|---------|---------|
| \`research_max_rounds\` | \`8\` | Maximum search/synthesis rounds |
| \`research_max_urls_per_round\` | \`3\` | Maximum new source URLs read per round |
| \`research_max_content_chars\` | \`15000\` | Maximum page Markdown sent to extraction per URL |
| \`subagent_timeout_minutes\` | \`20\` | Overall research time budget, in minutes |

The engine treats an empty result set as a failure when it cannot gather any
findings, and records URL-level failures instead of silently presenting a
successful-looking report. The final job record contains search/fetch
metadata, source findings, usage statistics, and the last error when a run
fails or pauses.

## Web backend routing

When \`web_search_engine = "internal"\`, the engine uses the runtime-injected
search and fetch routers. The routers read host-managed \`internal\` entries
from \`mcp.json\` and construct only the known \`exa\` and \`parallel\` adapters.
Those MCP tools stay behind the manager and are never exposed as generic model
tools. If both primary adapters fail, the native CloakBrowser adapter opens an
isolated tab for the single request, extracts the result, and closes the tab.

Search and fetch share the persisted balance file
\`~/.solomon/websearch-usage.json\`. A primary attempt is reserved before the
call, so failures count toward usage. The scheduler prefers the backend with
the lower count, remembers the backend that should be tried next after a
fallback, and clears counts and preference when the UTC month changes. If the
file cannot be updated, a process-local volatile store preserves routing for
the current process.

Every normalized result carries provider/adapter, fallback, and attempt
metadata where the backend supports it. The research engine also stores URL
attempt outcomes such as fetch failure, empty content, extraction failure,
low-quality content, and successful extraction.

## Persistence and concurrency

Project records are stored at:

\`\`\`text
~/.solomon/projects/<project-id>/research/<slug>.json
~/.solomon/projects/<project-id>/research/<slug>.html
\`\`\`

The manager owns the in-memory active-record map and protects it with a
mutex. The background engine never mutates a record that is visible to a
status caller. Each progress or terminal update clones the record and all
its slices while holding the lock, replaces the stored snapshot, unlocks,
and then persists the independent value. \`Get\`, \`Start\`, \`Resume\`, and
callbacks also receive independent snapshots.

This contract is required because the terminal and GUI can poll status while
the research goroutine is updating progress. It prevents the Linux race
detector failure that occurred when \`ResearchStatus\` read a \`JobRecord\` while
\`updateProgress\` wrote it.

## Code map

| Area | Entry point |
|------|-------------|
| Job lifecycle | [\`internal/research/job.go\`](../../internal/research/job.go) |
| Engine rounds and synthesis | [\`internal/research/engine.go\`](../../internal/research/engine.go) |
| Web routing | [\`internal/research/web.go\`](../../internal/research/web.go), [\`internal/search/router.go\`](../../internal/search/router.go), [\`internal/webfetch/router.go\`](../../internal/webfetch/router.go) |
| Runtime callbacks | [\`internal/agent/runtime/researchmanager.go\`](../../internal/agent/runtime/researchmanager.go) |
| Native tool handlers | [\`internal/agent/tools/deep_research.go\`](../../internal/agent/tools/deep_research.go), [\`internal/agent/tools/research_status.go\`](../../internal/agent/tools/research_status.go) |
| Slash command | [\`internal/agent/commands/research.go\`](../../internal/agent/commands/research.go) |
| HTTP project API | [\`internal/server/project_api.go\`](../../internal/server/project_api.go) |
| HTML renderer | [\`internal/research/html/\`](../../internal/research/html/) |
| Cross-surface regression | [\`test/web_surfaces_test.go\`](../../test/web_surfaces_test.go) |

## See also

- [Native tools](native-tools.md)
- [MCP integration](mcp-integration.md)
- [Runtime — orchestration](runtime-orchestration.md)
- [Data layout](../user-guide/data-layout.md)
- [Configuration — deep research](../user-guide/configuration.md#deep-research)
`})))()}var k;function A(){return(A=e((()=>{k=`# Runtime and REPL

This article was split for clarity. Use:

| Topic | Article |
|-------|---------|
| Package map, debug playbook, \`Runtime\` fields | [Runtime hub](runtime.md) |
| Editor, completion, \`@\` mentions, shell-first | [Runtime — REPL input](runtime-repl.md) |
| Turns, tools, MCP, nested subagent, CI mode | [Runtime — orchestration](runtime-orchestration.md) |

Legacy anchors:

- [REPL flow](runtime-repl.md#repl-flow)
- [Ephemeral session](runtime-repl.md#ephemeral-session)
- [Tab completion](runtime-repl.md#tab-completion-replcomplete)

## See also

- [Agent turn pipeline](agent-turn-pipeline.md)
- [Skills and slash](skills-and-slash.md)
`})))()}var j;function M(){return(M=e((()=>{j="# Runtime — orchestration\n\n## Purpose\n\nLLM turns, tool execution, persistence, MCP, checkpoints, nested subagents, and machine-output mode — everything in [`internal/agent/runtime/`](../../internal/agent/runtime/) that is **not** the REPL editor. REPL wiring: [Runtime — REPL input](runtime-repl.md). Index: [Runtime hub](runtime.md).\n\n## Lifecycle\n\n```mermaid\nsequenceDiagram\n  participant Main as cmd/main\n  participant RT as Runtime\n  participant REPL as repl.Loop\n  participant Turns as turns.go\n  participant LLM as llm\n  participant Tools as tools.Exec\n\n  Main->>RT: NewRuntime InitMCP\n  alt interactive\n    Main->>RT: Run\n    RT->>REPL: repl.Run\n    REPL->>Turns: onUserMessage\n  else exec\n    Main->>RT: RunPromptOnce\n    RT->>Turns: onUserMessage\n  end\n  loop until no tools\n    Turns->>LLM: StreamAssistantTurn\n    Turns->>Tools: execute tool batch (parallel where applicable)\n    Turns->>RT: persistSession\n  end\n```\n\n## Core and session I/O\n\n| File | Key symbols |\n|------|-------------|\n| [`core.go`](../../internal/agent/runtime/core.go) | `NewRuntime`, `RunPromptOnce`, `systemPrompt`, `persistSession`, `mutateSession` |\n| [`deferred_chat_title.go`](../../internal/agent/runtime/deferred_chat_title.go) | `scheduleDeferredChatTitleFinalize` after first turn with placeholder chat id |\n\n`systemPrompt` chooses plan vs build templates, injects instructions, rules, tool dumps, MCP dump, legacy syntax. See [Plan vs build](plan-vs-build.md).\n\n## Turn pipeline\n\n| File | Key symbols |\n|------|-------------|\n| [`turns.go`](../../internal/agent/runtime/turns.go) | `onUserMessage`, `onUserMessageWithAPIContent`, `runAgentTurns` |\n| [`legacy.go`](../../internal/agent/runtime/legacy.go) | `ResolveTurnInvocations`, legacy enable/force helpers |\n| [`tool_print.go`](../../internal/agent/runtime/tool_print.go) | Tool intent lines, legacy stream writer, model correction messages |\n| [`exec.go`](../../internal/agent/runtime/exec.go) | `execTool`, `toolEnv` |\n\nDeep sequence: [Agent turn pipeline](agent-turn-pipeline.md).\n\n### Nested subagent\n\n[`nested.go`](../../internal/agent/runtime/nested.go) runs an isolated stream for the `subagent` tool:\n\n| Function | Behavior |\n|----------|----------|\n| `runNested` | Build-mode system prompt + task string |\n| `runNestedWithSystem` | Custom `sysPromptPath` merged with inherited instructions |\n| `buildNestedToolDump` | Build tools + MCP dump for nested context |\n\nReturns consolidated text to the parent tool result. Background runs persist their subchat and can be stopped, cancelled, interrupted-and-resumed, or resumed later; see [Sessions and storage](sessions-and-storage.md). Wired from [`tools/subagent.go`](../../internal/agent/tools/subagent.go).\n\nOptional **`roleProvider`** / **`roleModel`** select a row from `[[roles.subagent]]` (discovered via `listSubAgents`); the nested stream uses that provider’s backend and model instead of the session defaults. Background subagents validate the role **before** persisting the subsession. See [Native tools — subagent roles](native-tools.md#subagent-roles).\n\n## Deep research\n\n[`researchmanager.go`](../../internal/agent/runtime/researchmanager.go) binds\nthe native and deferred research tools to the shared asynchronous\n`research.Manager`. It passes the runtime model, configuration, internal web\nrouters, and terminal output callbacks into each job. `deepResearch` returns a\njob id immediately; progress and completion are emitted as deferred system\nmessages in interactive terminal mode, while machine-output mode keeps them\nout of stdout. Status reads are snapshots and can safely run while the\nbackground engine is updating a job. Full lifecycle and persistence: [Deep\nresearch](research.md).\n\n## MCP\n\n| File | Key symbols |\n|------|-------------|\n| [`mcp.go`](../../internal/agent/runtime/mcp.go) | `InitMCP`, project-root roots, expose the MCP catalog to `searchTools` and `orchestrate` |\n\nStarted asynchronously from `Run`. Detail: [MCP integration](mcp-integration.md).\n\n## Checkpoints and instructions\n\n| File | Key symbols |\n|------|-------------|\n| [`checkpoint.go`](../../internal/agent/runtime/checkpoint.go) | `ApplyGotoCheckpoint`, coordinate edit staging restore |\n| [`instructions.go`](../../internal/agent/runtime/instructions.go) | `activateInstructionsFromAbsPath`, `activateInstructionsFromShellCommand` |\n\nCheckpoints: [Checkpoints](checkpoints.md). Instructions: [Project instructions](../user-guide/project-instructions.md).\n\n## CI / machine output\n\n| File | Key symbols |\n|------|-------------|\n| [`ci_run.go`](../../internal/agent/runtime/ci_run.go) | `runPromptOnceCI`, `ciEmit`, `streamOptsCI`, exit metadata |\n\nActive when `Runtime.EventSink` is set (`solomon exec --json` / `--jsonl`). Schema: [`internal/agent/cievents/`](../../internal/agent/cievents/). User guide: [Machine output](../user-guide/usage-and-commands.md#machine-readable-output---json---jsonl).\n\n## Cursor integration (runtime hooks)\n\n| File | Role |\n|------|------|\n| [`cursor_sidecar.go`](../../internal/agent/runtime/cursor_sidecar.go) | Ensure Node sidecar for Cursor API provider |\n| [`cursor_native_display.go`](../../internal/agent/runtime/cursor_native_display.go) | REPL lines for `solomon_cursor_tool_event` when native tools enabled |\n\nFull design, HTTP API, bridge table, debug playbook: **[Cursor integration](cursor-integration.md)**.\n\n## Updates and restart\n\n| File | Role |\n|------|------|\n| [`update.go`](../../internal/agent/runtime/update.go) | `refreshUpdateCheck`, `tryAutoUpdateInstall` (startup install + restart), `/update` |\n| [`restart.go`](../../internal/agent/runtime/restart.go) | `ErrRestartSolomon` — `/upgrade` triggers re-exec in `cmd` |\n\nBackend: [`internal/updater/`](../../internal/updater/).\n\n## `onUserMessage` vs visible text\n\n`onUserMessageWithAPIContent(visible, apiContent)` supports:\n\n- `@` mention expansion (visible tags vs expanded file bodies)\n- Forced `/skill:` (visible slash vs expanded skill body)\n\nBoth paths bump checkpoint, append user message, persist, then `runAgentTurns`.\n\n## Extension points\n\n| Change | Files |\n|--------|-------|\n| New native tool | `internal/agent/tools/` + [`exec.go`](../../internal/agent/runtime/exec.go) env |\n| Turn behavior | [`turns.go`](../../internal/agent/runtime/turns.go) |\n| Persist rules | [`core.go`](../../internal/agent/runtime/core.go) `persistSession` |\n| MCP wiring | [`mcp.go`](../../internal/agent/runtime/mcp.go) |\n\n## Related tests\n\n| Area | Tests |\n|------|-------|\n| Turn loop / legacy | [`test/legacy_runtime_test.go`](../../test/legacy_runtime_test.go), [`test/legacy_tools_test.go`](../../test/legacy_tools_test.go) |\n| Checkpoints | [`test/checkpoint_truncate_test.go`](../../test/checkpoint_truncate_test.go), [`test/checkpoint_staging_test.go`](../../test/checkpoint_staging_test.go) |\n| CI events | [`test/cievents_test.go`](../../test/cievents_test.go) |\n| Deep research surfaces | [`test/web_surfaces_test.go`](../../test/web_surfaces_test.go) |\n| Tool display | [`test/tool_display_checkpoint_test.go`](../../test/tool_display_checkpoint_test.go) |\n| Instructions | [`test/instructions_test.go`](../../test/instructions_test.go), [`test/instructions_prompt_test.go`](../../test/instructions_prompt_test.go) |\n\nFull map: [Runtime hub — Debug playbook](runtime.md#debug-playbook).\n\n## See also\n\n- [Agent turn pipeline](agent-turn-pipeline.md)\n- [LLM layer](llm-layer.md)\n- [Native tools](native-tools.md)\n- [Runtime hub](runtime.md)\n"})))()}var N;function P(){return(P=e((()=>{N="# Runtime — REPL input\n\n## Purpose\n\nInteractive input UX under [`internal/agent/runtime/repl/`](../../internal/agent/runtime/repl/) and related packages. Orchestration callbacks live in [`repl_run.go`](../../internal/agent/runtime/repl_run.go); turn execution is in [Runtime — orchestration](runtime-orchestration.md).\n\nIndex: [Runtime hub](runtime.md).\n\n## Entry and loop\n\n| File | Role |\n|------|------|\n| [`repl_run.go`](../../internal/agent/runtime/repl_run.go) | `Runtime.Run` — welcome banner, MCP prefetch, builds `repl.Loop` |\n| [`repl/loop.go`](../../internal/agent/runtime/repl/loop.go) | Main loop: read line → slash / shell / chat dispatch |\n| [`repl/readline.go`](../../internal/agent/runtime/repl/readline.go) | readline instance helpers (width, prompt writers) |\n| [`repl/banner.go`](../../internal/agent/runtime/repl/banner.go) | Welcome banner, update notice, git branch hint |\n| [`repl/imgtags.go`](../../internal/agent/runtime/repl/imgtags.go) | Colorize `[img-N]` tags and strip paste-image trigger |\n| [`repl/git_branch.go`](../../internal/agent/runtime/repl/git_branch.go) | Git branch name for banner |\n\n## Raw-mode multiline editor\n\n| File | Role |\n|------|------|\n| [`repl/editor/read.go`](../../internal/agent/runtime/repl/editor/read.go) | `multilineEditor` — buffer `[][]rune`, keys, history, completion, `@` picker hooks |\n| [`repl/editor/refresh.go`](../../internal/agent/runtime/repl/editor/refresh.go) | Redraw input block, cursor positioning |\n| [`repl/editor/stdin_unix.go`](../../internal/agent/runtime/repl/editor/stdin_unix.go) | Unix stdin for editor |\n| [`repl/editor/stdin_windows.go`](../../internal/agent/runtime/repl/editor/stdin_windows.go) | Windows stdin for editor |\n| [`repl/editor/editorhistory.go`](../../internal/agent/runtime/repl/editor/editorhistory.go) | Test exports for editor behavior (`test/repl_editor_test.go`) |\n| [`repl/editor/history.go`](../../internal/agent/runtime/repl/editor/history.go) | Per-session input history (Up/Down from first/last line) |\n| [`repl/editor/autosuggest.go`](../../internal/agent/runtime/repl/editor/autosuggest.go) | Ghost-text suggestions from history (disable: `SOLOMON_NO_AUTOSUGGEST=1`) |\n\nThe REPL does **not** use readline for the main prompt buffer. readline remains for terminal configuration and legacy prompt helpers.\n\n### Input model\n\n`multilineEditor` stores the draft as `[][]rune` with row/column cursor. Arrow keys edit the draft; history navigation only from the first or last line. Modified Enter (Alt/Ctrl+Enter) inserts newlines when the terminal sends a distinct sequence.\n\nText editing in the REPL should behave like a normal text editor wherever the terminal allows it. Do not add custom internal scrolling or hidden viewports for message text; if inline terminal editing cannot provide a standard editor-like behavior for a large draft, use an explicit fallback such as opening the configured editor instead.\n\n## REPL flow\n\n```mermaid\nflowchart TD\n  loop[readMultilineInput]\n  editor[multilineEditor]\n  slash{starts with /}\n  shell{shell-first or !prefix}\n  userMsg[onUserMessage]\n  slashCmd[handleSlash]\n  sh[runUserShellLine]\n  loop --> editor --> slash\n  slash -->|yes| slashCmd --> loop\n  slash -->|no| shell\n  shell -->|shell line| sh --> loop\n  shell -->|chat line| userMsg --> loop\n```\n\nForced `/skill:<name> [request]` keeps the visible transcript line; expanded body goes to `Message.APIContent` via orchestration — see [Skills and slash](skills-and-slash.md#forced-skill-slash).\n\n## Slash wiring\n\n| File | Role |\n|------|------|\n| [`slash_deps.go`](../../internal/agent/runtime/slash_deps.go) | Build `commands.Deps`, `handleSlash` → `slash.Dispatch` |\n| [`internal/agent/slash/dispatch.go`](../../internal/agent/slash/dispatch.go) | Parse slash line, registry lookup |\n\n## Shell lines\n\n| File | Role |\n|------|------|\n| [`usershell.go`](../../internal/agent/runtime/usershell.go) | Execute `!command` or shell-first plain lines in project root |\n| [`repl/shellhist/`](../../internal/agent/runtime/repl/shellhist/) | Persist shell command history |\n| [`repl/shelllex/`](../../internal/agent/runtime/repl/shelllex/) | Lex shell words for highlight and completion |\n\n## Tab completion (`replcomplete`)\n\n| File | Behavior |\n|------|----------|\n| [`replcomplete/slash_names.go`](../../internal/agent/runtime/replcomplete/slash_names.go) | Built-in and skill names after `/` |\n| [`replcomplete/slash_args.go`](../../internal/agent/runtime/replcomplete/slash_args.go) | First-arg hints (`/log`, `/add`, `/goto`, …) |\n| [`replcomplete/tabcompletions.go`](../../internal/agent/runtime/replcomplete/tabcompletions.go) | PATH binaries, pipes, operators |\n| [`replcomplete/go.go`](../../internal/agent/runtime/replcomplete/go.go) | `go` subcommands |\n| [`replcomplete/path.go`](../../internal/agent/runtime/replcomplete/path.go) | Workspace file paths |\n| [`replcomplete/atmention.go`](../../internal/agent/runtime/replcomplete/atmention.go) | Workspace index for `@` picker |\n| [`replcomplete/completer.go`](../../internal/agent/runtime/replcomplete/completer.go) | Shared completion merge |\n| [`replcomplete/suggest.go`](../../internal/agent/runtime/replcomplete/suggest.go) | Slash suggestion at cursor (`SlashSuggestAt`, `SlashContextAt`) |\n| [`replcomplete/slash_context.go`](../../internal/agent/runtime/replcomplete/slash_context.go) | Parse slash command at cursor; enumerate slash tokens in a line |\n| [`replcomplete/env.go`](../../internal/agent/runtime/replcomplete/env.go) | `ReplCompleteEnv` struct |\n| [`replcomplete_runtime.go`](../../internal/agent/runtime/replcomplete_runtime.go) | `EnvFrom(Runtime)` wiring |\n\nTab inserts the suffix into the editor buffer (not readline's renderer). Slash completion resolves the `/command` under the cursor (mid-line text before the cursor is preserved). Disable: `SOLOMON_NO_COMPLETE=1`.\n\n## `@` file and folder mentions\n\n| File | Role |\n|------|------|\n| [`repl/editor/at_picker.go`](../../internal/agent/runtime/repl/editor/at_picker.go) | Picker UI in editor when cursor inside `@` token |\n| [`internal/atmention/`](../../internal/atmention/) | Tag parsing, `ShortTag`, query scoring |\n\nOn send, runtime expands tags into `Message.APIContent`; visible transcript keeps short tags. Tests: [`test/atmention_test.go`](../../test/atmention_test.go), [`test/repl_complete_path_test.go`](../../test/repl_complete_path_test.go).\n\n## Input highlight (`replhl`)\n\n| File | Role |\n|------|------|\n| [`repl/replhl/classify.go`](../../internal/agent/runtime/repl/replhl/classify.go) | Classify line: slash, shell, `@`, chat |\n| [`repl/replhl/highlight.go`](../../internal/agent/runtime/repl/replhl/highlight.go) | Apply dim ANSI spans |\n| [`repl/replhl/syntaxhighlighting.go`](../../internal/agent/runtime/repl/replhl/syntaxhighlighting.go) | Shell lexical highlight |\n| [`repl/replhl/slash.go`](../../internal/agent/runtime/repl/replhl/slash.go) | Slash highlight (all slash tokens in line, cursor-aware args) |\n| [`repl/replhl/span.go`](../../internal/agent/runtime/repl/replhl/span.go) | Span utilities |\n\nTests: [`test/repl_highlight_test.go`](../../test/repl_highlight_test.go).\n\n## Multiline terminal modes\n\n| File | Role |\n|------|------|\n| [`multiline/translator.go`](../../internal/agent/runtime/multiline/translator.go) | Bracketed paste, soft newline, REPL input mode setup |\n| [`multiline/stdin_unix.go`](../../internal/agent/runtime/multiline/stdin_unix.go) | Unix console input restore |\n| [`multiline/stdin_windows.go`](../../internal/agent/runtime/multiline/stdin_windows.go) | Windows console input |\n\nClipboard images: **Ctrl+V** in the raw-mode editor → [`repl_run.go`](../../internal/agent/runtime/repl_run.go) `saveReplClipboardImage` → session `[img-n]` tags. See [Terminal setup — Multiline input](../user-guide/terminal-setup.md#multiline-input-interactive-repl).\n\n## REPL startup\n\n| Step | Behavior |\n| ---- | -------- |\n| Update check | GitHub release compare before the banner; with `autoupdate=true` and a newer tag, a published build installs immediately and Solomon exits to restart in the same terminal; a development build ahead of the latest release is not reported or replaced |\n| Welcome banner | Clamped to terminal width; omits inline update hint when autoupdate will install |\n| MCP | `InitMCP` in a background goroutine; connection summary goes to the log file, not the REPL transcript |\n| Model catalog | `PrefetchSlashModelCatalog` when onboarding is complete |\n| Connectivity | `BeginStartupConnectivityCheck` — HTTPS reachability probes; offline notice deferred until the prompt is ready (input can interrupt the wait); first `/models` after offline startup refetches catalogs |\n\nImplementation: [`repl_run.go`](../../internal/agent/runtime/repl_run.go), [`commands/testweb.go`](../../internal/agent/commands/testweb.go).\n\n## REPL-relevant `Runtime` fields\n\n| Field | Role |\n|-------|------|\n| `RL` | readline instance (writers/width) |\n| `Mode` | `plan` or `build` |\n| `Cfg.Tools` | Legacy XML flags (`/legacytools`); deprecated Cursor native tools (`/cursortools`, Cursor API configured) |\n| `replInputPrefill` | Deferred slash prefill applied on next prompt read ([`repl_input.go`](../../internal/agent/runtime/repl_input.go)) |\n| `ReplShellFirst` | Invert shell vs chat default |\n| `EphemeralSession` | In-memory transcript only |\n| `Out` | Assistant and tool stream |\n\n## Ephemeral session\n\nWhen `EphemeralSession` is true, `persistSession` skips disk writes ([Sessions and storage](sessions-and-storage.md)).\n\n| Entry | Behavior |\n| ----- | -------- |\n| `solomon temp exec` | Set at startup in [`cmd/solomon/main.go`](../../cmd/solomon/main.go) |\n| `/temp` | Only on empty chat — [`commands.TempChat`](../../internal/agent/commands/resume.go) |\n| `/new`, `/resume` | Return to persisted chats |\n| `/export` | Markdown transcript export — [`commands/export.go`](../../internal/agent/commands/export.go) |\n\n## Extension points\n\n- Keys: `multilineEditor.handle` / `handleSeq` in [`read.go`](../../internal/agent/runtime/repl/editor/read.go)\n- Redraw: [`refresh.go`](../../internal/agent/runtime/repl/editor/refresh.go)\n- Completion source: add candidate func under [`replcomplete/`](../../internal/agent/runtime/replcomplete/)\n\n## See also\n\n- [Runtime hub](runtime.md)\n- [Runtime — orchestration](runtime-orchestration.md)\n- [Skills and slash](skills-and-slash.md)\n- [Terminal setup](../user-guide/terminal-setup.md)\n"})))()}var F;function I(){return(I=e((()=>{F="# Runtime hub\n\n## Purpose\n\n[`internal/agent/runtime/`](../../internal/agent/runtime/) is Solomon's orchestration core: the `Runtime` type, REPL loop wiring, LLM turn execution, tool dispatch, MCP, checkpoints, and integrations. This page is the **index**; detail lives in linked articles.\n\n## Subpackages (shape)\n\n```mermaid\nflowchart TB\n  cmd[cmd/solomon]\n  repl_run[repl_run.go Run]\n  repl_pkg[repl/]\n  replcomplete[replcomplete/]\n  slash_deps[slash_deps.go]\n  turns[turns.go]\n  core[core.go]\n  exec[exec.go]\n  cmd --> repl_run\n  repl_run --> repl_pkg\n  repl_pkg --> slash_deps\n  repl_pkg --> turns\n  turns --> core\n  turns --> exec\n  repl_pkg --> replcomplete\n  repl_run --> core\n```\n\n**Flow:** `Runtime.Run` ([`repl_run.go`](../../internal/agent/runtime/repl_run.go)) builds a [`repl.Loop`](../../internal/agent/runtime/repl/loop.go). Chat lines call `onUserMessage` → [`runAgentTurns`](../../internal/agent/runtime/turns.go) in [`turns.go`](../../internal/agent/runtime/turns.go). Slash lines call [`slash_deps.handleSlash`](../../internal/agent/runtime/slash_deps.go) → [`slash.Dispatch`](../../internal/agent/slash/dispatch.go).\n\n## Articles\n\n| Article | Topics |\n|---------|--------|\n| [Runtime — REPL input](runtime-repl.md) | Raw-mode editor, completion, `@` mentions, highlight, shell history |\n| [Runtime — orchestration](runtime-orchestration.md) | Turns, tools, MCP, legacy XML, nested subagent, CI mode, checkpoints |\n| [Deep research](research.md) | Background research jobs, internal web adapters, persistence, and cross-surface status |\n| [Agent turn pipeline](agent-turn-pipeline.md) | Stream loop sequence, compaction, legacy XML rules |\n| [Checkpoints](checkpoints.md) | `/goto`, staging, file restore |\n\n## Root file map\n\n| File | Responsibility | Called from / calls |\n|------|----------------|---------------------|\n| [`core.go`](../../internal/agent/runtime/core.go) | `Runtime` struct, `NewRuntime`, `RunPromptOnce`, `systemPrompt`, `persistSession`, session mutation | `cmd`, REPL callbacks, `turns` |\n| [`repl_run.go`](../../internal/agent/runtime/repl_run.go) | `Run` — banner, MCP goroutine, `repl.Loop` wiring, clipboard hooks | `cmd` |\n| [`turns.go`](../../internal/agent/runtime/turns.go) | `onUserMessage`, `runAgentTurns`, stream + tool loop, SIGINT cancel | `repl/loop`, `RunPromptOnce` |\n| [`exec.go`](../../internal/agent/runtime/exec.go) | `execTool`, `toolEnv` → `tools.Exec` | `turns` |\n| [`legacy.go`](../../internal/agent/runtime/legacy.go) | `ResolveTurnInvocations`, legacy config helpers | `turns` |\n| [`tool_print.go`](../../internal/agent/runtime/tool_print.go) | Terminal tool lines, legacy stream writer setup, correction messages | `turns` |\n| [`nested.go`](../../internal/agent/runtime/nested.go) | `runNested`, subagent stream (build tools + optional custom prompt) | `tools/subagent` |\n| [`mcp.go`](../../internal/agent/runtime/mcp.go) | `InitMCP`, MCP tools in `toolParams` | `Run`, `turns` |\n| [`slash_deps.go`](../../internal/agent/runtime/slash_deps.go) | `slashDeps`, `handleSlash`, `commands.Deps` callbacks | `repl/loop` |\n| [`usershell.go`](../../internal/agent/runtime/usershell.go) | `runUserShellLine` for `!` / shell-first lines | `repl/loop` |\n| [`checkpoint.go`](../../internal/agent/runtime/checkpoint.go) | `ApplyGotoCheckpoint`, edit staging on rewind | slash `/goto`, `turns` |\n| [`instructions.go`](../../internal/agent/runtime/instructions.go) | Activate `AGENTS.md` dirs after tools/shell touch paths | `exec`, `shell` |\n| [`ci_run.go`](../../internal/agent/runtime/ci_run.go) | `exec --json` / `--jsonl` event emission, machine-mode stream opts | `RunPromptOnce`, `turns` |\n| [`deferred_chat_title.go`](../../internal/agent/runtime/deferred_chat_title.go) | Background chat title finalize after first turn | `turns` |\n| [`cursor_sidecar.go`](../../internal/agent/runtime/cursor_sidecar.go) | `ensureCursorSidecar` for Cursor API provider | `/connect`, tool env |\n| [`cursor_native_display.go`](../../internal/agent/runtime/cursor_native_display.go) | Legacy Cursor native tool event display (deprecated with `cursor_internal_tools`) | stream callbacks |\n| [`update.go`](../../internal/agent/runtime/update.go) | GitHub release check, startup autoupdate install, `/update` | `Run`, `/update` |\n| [`restart.go`](../../internal/agent/runtime/restart.go) | `ErrRestartSolomon` for in-process restart after upgrade | slash `/upgrade` → `cmd` |\n| [`replcomplete_runtime.go`](../../internal/agent/runtime/replcomplete_runtime.go) | Build `replcomplete.ReplCompleteEnv` from `Runtime` | `repl_run` |\n\n## Subpackage map\n\n| Path | Role | Detail |\n|------|------|--------|\n| [`repl/`](../../internal/agent/runtime/repl/) | Interactive input loop, editor, banner, display | [Runtime — REPL input](runtime-repl.md) |\n| [`replcomplete/`](../../internal/agent/runtime/replcomplete/) | Tab completion and `@` index | [Runtime — REPL input](runtime-repl.md#tab-completion-replcomplete) |\n| [`multiline/`](../../internal/agent/runtime/multiline/) | Bracketed paste, terminal raw mode, platform stdin | [Runtime — REPL input](runtime-repl.md#multiline-terminal-modes) |\n| [`repl/replhl/`](../../internal/agent/runtime/repl/replhl/) | Draft-line syntax highlight | [Runtime — REPL input](runtime-repl.md#input-highlight-replhl) |\n| [`repl/shellhist/`](../../internal/agent/runtime/repl/shellhist/) | History for shell/`!` lines | [Runtime — REPL input](runtime-repl.md) |\n| [`repl/shelllex/`](../../internal/agent/runtime/repl/shelllex/) | Shell tokenization for highlight/completion | [Runtime — REPL input](runtime-repl.md) |\n\n## `Runtime` fields (reference)\n\n| Field | Role |\n|-------|------|\n| `RL` | readline instance — terminal writers/width; prompt editing is in `repl` editor |\n| `Backend`, `Model`, `Cfg`, `Prov` | Active LLM provider |\n| `ProjHex`, `ProjRoot` | Canonical workspace |\n| `Mode` | `plan` or `build` |\n| `Session` | In-memory transcript |\n| `EphemeralSession` | Skip `chatstore` writes |\n| `ReplShellFirst` | Plain lines → shell; `!` → chat |\n| `MCP` | Connected MCP manager |\n| `ToolOut` | Tool result truncation/spill |\n| `Instructions` | Cached `AGENTS.md` loader |\n| `EventSink`, `FailOnToolError` | CI / machine output |\n| `CompactionThresholdTokens` | Auto `/summarize` threshold |\n| `stagingCache` | Checkpoint file snapshots for `/goto` |\n\nFull struct: [`core.go`](../../internal/agent/runtime/core.go).\n\n## Debug playbook\n\n| Symptom | Start here | Tests |\n|---------|------------|-------|\n| Tab completion wrong / missing | [`repl/editor/read.go`](../../internal/agent/runtime/repl/editor/read.go) `complete`, [`replcomplete/`](../../internal/agent/runtime/replcomplete/) | [`test/repl_complete_test.go`](../../test/repl_complete_test.go), [`test/repl_complete_path_test.go`](../../test/repl_complete_path_test.go), [`test/repl_complete_shell_test.go`](../../test/repl_complete_shell_test.go) |\n| `@` picker or expansion broken | [`repl/editor/at_picker.go`](../../internal/agent/runtime/repl/editor/at_picker.go), [`internal/atmention/`](../../internal/atmention/) | [`test/atmention_test.go`](../../test/atmention_test.go) |\n| Multiline / paste / image paste | [`repl/editor/read.go`](../../internal/agent/runtime/repl/editor/read.go), [`multiline/`](../../internal/agent/runtime/multiline/) | [`test/repl_editor_test.go`](../../test/repl_editor_test.go), [`test/session_images_test.go`](../../test/session_images_test.go) |\n| Slash unknown or `/skill:` wrong | [`slash/dispatch.go`](../../internal/agent/slash/dispatch.go), [`slash_deps.go`](../../internal/agent/runtime/slash_deps.go) | [`test/slash_dispatch_test.go`](../../test/slash_dispatch_test.go) |\n| Turn hangs / SIGINT odd | [`turns.go`](../../internal/agent/runtime/turns.go) `runAgentTurns` | [`test/legacy_runtime_test.go`](../../test/legacy_runtime_test.go) |\n| Legacy XML tools | [`legacy.go`](../../internal/agent/runtime/legacy.go), [`tool_print.go`](../../internal/agent/runtime/tool_print.go) | [`test/legacy_tools_test.go`](../../test/legacy_tools_test.go) |\n| Subagent timeout / nested prompt | [`nested.go`](../../internal/agent/runtime/nested.go) | — |\n| `/goto` transcript or files wrong | [`checkpoint.go`](../../internal/agent/runtime/checkpoint.go), [Checkpoints](checkpoints.md) | [`test/checkpoint_staging_test.go`](../../test/checkpoint_staging_test.go), [`test/checkpoint_truncate_test.go`](../../test/checkpoint_truncate_test.go) |\n| `exec --jsonl` events | [`ci_run.go`](../../internal/agent/runtime/ci_run.go) | [`test/cievents_test.go`](../../test/cievents_test.go) |\n| Cursor sidecar / native tools display | [`cursor_sidecar.go`](../../internal/agent/runtime/cursor_sidecar.go), [`cursor_native_display.go`](../../internal/agent/runtime/cursor_native_display.go) | [Cursor integration](cursor-integration.md#debug-playbook), [`test/cursor_native_display_test.go`](../../test/cursor_native_display_test.go), [`test/stream_cursor_tool_test.go`](../../test/stream_cursor_tool_test.go) |\n| Autoupdate / restart | [`update.go`](../../internal/agent/runtime/update.go), [`restart.go`](../../internal/agent/runtime/restart.go) | [`test/updater_test.go`](../../test/updater_test.go), [`test/commands_update_test.go`](../../test/commands_update_test.go) |\n\nDisable completion: `SOLOMON_NO_COMPLETE=1`. Disable autosuggest ghost text: `SOLOMON_NO_AUTOSUGGEST=1`.\n\n## Extension points\n\n| Change | Where |\n|--------|-------|\n| REPL keys / redraw | [`repl/editor/read.go`](../../internal/agent/runtime/repl/editor/read.go), [`repl/editor/refresh.go`](../../internal/agent/runtime/repl/editor/refresh.go) |\n| New slash command | [`commands/builtin_slash.go`](../../internal/agent/commands/builtin_slash.go) — not runtime, wired via `slash_deps` |\n| Turn loop / tools | [`turns.go`](../../internal/agent/runtime/turns.go), [`exec.go`](../../internal/agent/runtime/exec.go) |\n| System prompt sections | [`core.go`](../../internal/agent/runtime/core.go) `systemPrompt` |\n\nREPL tests can import editor helpers via [`repl/editor/editorhistory.go`](../../internal/agent/runtime/repl/editor/editorhistory.go) (test-only exports).\n\n## See also\n\n- [Overview](overview.md)\n- [Startup and CLI](startup-and-cli.md)\n- [Agent turn pipeline](agent-turn-pipeline.md)\n- [Skills and slash](skills-and-slash.md)\n"})))()}var L;function R(){return(R=e((()=>{L='# Local server\n\nThe `solomon server` process is a user-scoped, detached local service. It can be started manually or on demand by the desktop client; it is not tied to a workspace, a shell, or the current working directory.\n\n## Responsibilities\n\n- Serve the local web surface.\n- Provide a localhost API boundary for the GUI and machine interactions.\n- Own the GUI-facing project, chat, image and streaming endpoints.\n- Supervise child processes required by the active mode, including daemon-owned\n  PTY sessions.\n\nIn addition to `GET /health`, the server exposes the project, chat, customization,\nmodel and terminal APIs below. A chat run constructs the same\n`internal/agent/runtime.Runtime` used by `solomon exec --json`; the GUI receives\nits machine events over an SSE stream and reads the persisted session for the\nfinal snapshot. The run belongs to the daemon, not to an individual HTTP\nconnection: a browser reload only closes its SSE subscription, and a later\n`/events` subscription replays the buffered events. Only the explicit stop\nendpoint or daemon shutdown cancels the run. Distinct chats can run concurrently\nacross projects.\n\n## GUI chat API\n\n| Route | Purpose |\n|---|---|\n| `GET /__solomon/projects` | List registered projects, chat summaries and project stats. |\n| `POST /__solomon/projects` | Register a local folder as a project. |\n| `POST /__solomon/projects/<project>/chats` | Create an empty persisted chat. |\n| `GET /__solomon/projects/<project>/chats/<chat>` | Open a persisted chat and map its transcript for the GUI. |\n| `POST /__solomon/projects/<project>/chats/<chat>/messages` | Run a prompt and stream runtime events as SSE. |\n| `GET /__solomon/projects/<project>/chats/<chat>/events?starting_after=N` | Attach to an active run and replay events after sequence `N`; returns the persisted snapshot when no run is active. |\n| `DELETE /__solomon/projects/<project>/chats/<chat>/messages/<message>` | Delete a user turn and its following assistant/tool records. |\n| `POST /__solomon/projects/<project>/chats/<chat>/stop` | Interrupt the active chat run. |\n| `GET /__solomon/projects/<project>/chats/<chat>/images/<seq>` | Serve a validated persisted chat image. |\n| `GET/POST /__solomon/projects/<project>/subchats/<subchat>` | Read or control a persisted subagent chat. |\n| `GET /__solomon/projects/<project>/files?path=...` | List one directory level inside a registered project. |\n| `GET /__solomon/projects/<project>/{branches,history,status,worktrees}` | Read project Git state. |\n| `POST /__solomon/projects/<project>/checkout` | Checkout an existing project branch. |\n| `GET /__solomon/projects/<project>/research` | List persisted research jobs. |\n| `GET /__solomon/projects/<project>/research/<id>/report` | Return the persisted HTML report for a research job. |\n| `GET /__solomon/home-directories?path=...` | List one directory level under the user home. |\n| `GET /__solomon/filesystem-directories?path=...` | Browse the local filesystem for the new-project folder picker. |\n\nCustomization, model and terminal routes are also daemon-owned:\n\n| Route | Purpose |\n|---|---|\n| `/__solomon/rules`, `/__solomon/skills`, `/__solomon/mcps`, `/__solomon/subagents` | Read global customization catalogs. |\n| `/__solomon/rules/*`, `/__solomon/subagents/*`, `/__solomon/roles-table`, `/__solomon/promptTemplate*` | Mutate customization and prompt-template state. |\n| `GET /__solomon/models` | Read configured providers, models and visibility. |\n| `PUT /__solomon/current-model`, `PUT /__solomon/model-visibility`, `POST /__solomon/connect-provider` | Change model/provider configuration. |\n| `GET /__solomon/terminal?path=...` (WebSocket upgrade) | Attach to a daemon-owned shell PTY with replay and resize. Add `mode=tui` for the Solomon REPL. |\n\nThe browser and Wails GUI use these same daemon routes. The Vite middleware\ncontains a development fallback for opening the frontend directly, but it is not\nthe ownership boundary for a server-backed client; the Wails bridge exposes a private loopback gateway that forwards API requests,\nSSE streams and WebSockets to the current daemon. The gateway follows daemon\nstate after a restart and adapts native `wails://wails` origins for older daemons.\nClosing the desktop window closes this gateway, while daemon-owned work continues.\n\n## Lifecycle\n\n| Command | Behavior |\n|---|---|\n| `solomon server start` | Start the detached server in normal mode. |\n| `solomon server start dev <gui-directory>` | Start or switch to development mode. Reuse existing GUI sources, or initialize a base inside an empty/new chosen folder. |\n| `solomon server customize [gui-directory]` | Prepare GUI sources and dependencies, then switch the running daemon to hot reload without interrupting chats or terminals. Omit the directory to export sources from the installed binary. |\n| `solomon server start normal` | Start with the bundled frontend, or restore it on the running daemon without a restart. |\n| `solomon server status` | Print the PID, local and network URLs, mode, version, Vite status, development GUI source directory when in dev/HMR mode, and start time. |\n| `solomon server stop` | POST `/_solomon/stop`, wait for shutdown, then remove runtime state. If health fails or the process does not exit in time, the CLI force-stops the recorded server and Vite process groups and clears stale `state.json`. |\n| `solomon server restart` | Preserve the prior mode and development directory, then restart. |\n| `solomon server logs` | Print the recent server log. |\n| `solomon server logs interactive` | Continue streaming the server log until interrupted. |\n\n`make install`, `make hot-install` and `make desktop-install` prepare the CLI, frontend and native client before the coordinated runtime handoff. Deployment stops the daemon and clients, replaces the installation, then restarts the prior mode and reopens clients; preparation failures leave the existing runtime running.\n\n`solomon server status` reports `stopped` when `state.json` is missing or `/health` fails. After a crash or interrupted shutdown, the next `start`/`stop` reclaims the recorded server and Vite process groups before clearing stale state.\n\n## Networking and health\n\nThe server listens on the TCP port in `server_port` in `~/.solomon/config.toml`. An explicit `SOLOMON_SERVER_PORT` environment value takes precedence and is persisted back to that field; `.env` is loaded by both `server start` and `server run`. A missing value uses the deterministic default `64000`; the server never selects an ephemeral port. It listens on all IPv4 interfaces by default. `solomon server start` and `solomon server status` print the loopback URLs plus every discovered non-loopback IPv4 address. Addresses in the local network, or on another active IPv4 interface, are labelled `local`; Tailscale addresses in `100.64.0.0/10` are labelled `tailscale`. The same list is stored in `state.json` and returned by `GET /health`.\n\nThe server currently has no authentication layer. Binding to network interfaces\ntherefore makes the GUI, API and PTY reachable by other devices that can access\nthe host; use the host firewall and Tailscale ACLs to limit access to trusted\nclients. Browser API requests and terminal upgrades reject unrelated origins,\nbut this is not a substitute for authentication on an untrusted network.\n\n`GET /health` returns JSON with `ok`, server PID/version/mode/URLs, the discovered `addresses` list, start time, Go runtime details, Vite status, Vite process-group leader PID and development directory when present, plus the existing API, GUI and worker readiness fields. It is the readiness check used by the CLI.\n\n## Production frontend\n\n`make gui-build` stages the Vite output for embedding in the CLI and native\ndesktop client. In normal mode the server serves those assets and the React\nentry point for client-side routes. `/settings` opens the settings page.\nChat, models, and docs stay on that page. Missing static assets return 404. Health\nreports API and workers as `ready`, and GUI as `ready` when a compiled bundle\nor development frontend is available.\n\n## Development frontend\n\nWhen asked to personalize Solomon\'s interface in chat, the agent uses the native\n`customizeUI` tool with `action=dev`. It exports the installed version\'s frontend,\nshared welcome logo and documentation under `SOLOMON_HOME/customization`, installs\ndependencies with `npm ci --include=dev` (or `npm install --include=dev` when no\nlockfile exists), and starts Vite before replacing the frontend handler. Node.js\nand npm must be installed; a preparation failure leaves the working interface\nand saved startup preferences intact. Existing customization files are reused\nwithout overwriting them. The tool returns the source directory for subsequent\nfile edits and HMR.\n\n`GET /__solomon/development` reports the live frontend. `POST` accepts\n`{"mode":"dev","directory":"optional GUI path"}` or `{"mode":"normal"}`.\nAdvanced settings provide a folder browser and a **Use folder** action. An empty\nor new selected folder receives a complete base from the installed interface,\nwith `gui/`, shared logo inputs and documentation inside that folder. Existing\nGUI projects are reused; unrelated nonempty folders are rejected without writes.\n`POST {"mode":"prepare","directory":"chosen folder"}` prepares this base and\nreturns its GUI directory without changing the active frontend. Enabling the\ndev switch prepares dependencies and activates that directory immediately.\nTransitions are serialized and preserve the daemon PID, URL, active chat runs,\nand PTYs. The client lifecycle watcher reloads the frontend when the active GUI\nchanges; chats reconnect to the existing run. Successful transitions save the\nmode and source directory for future startups. `customizeUI(action=normal)`\nrestores the bundled frontend and retains the editable source files. Agents\nmust not stop or restart their own daemon to personalize its frontend.\n\nExplicit `server start dev <directory>` and `server start normal` also switch\nthe frontend of an already-running daemon. Plain `server start` keeps reusing\nthe active daemon.\n\nIn `dev` mode the server uses the configured Solomon port, then starts the local Vite entrypoint through Node in the supplied GUI directory. If the local dependency is unavailable, it falls back to `npm run dev -- --host 127.0.0.1 --port <free-port>` while dependencies are being prepared. The Vite process stays private on its own random loopback port; the Solomon server reverse-proxies it at the stable URL advertised in runtime state, including WebSocket traffic required by hot reload. The Vite process-group leader PID is persisted so a later lifecycle command can reclaim the complete frontend tree after an interrupted or forced shutdown.\n\nThe desktop development launcher reads the running server state, verifies its health endpoint, and passes its current local URL to Wails. Both a browser and the desktop WebView therefore consume the same GUI project, the same Vite process and the same daemon APIs even if the server port changes. When the server exits it terminates the complete Vite process group, avoiding an orphaned frontend process.\n\nThe terminal panel deliberately closes only its WebSocket subscription when a\ntab becomes hidden or the GUI reloads. The daemon keeps the shell or TUI process\nalive, retains a bounded output buffer, and accepts a later connection with the\nsession id and `after` cursor. A daemon restart invalidates those in-memory\nsessions; the client then starts a fresh session instead of retrying a dead id.\n\n## Runtime files\n\n| Path | Content |\n|---|---|\n| `~/.solomon/run/server/state.json` | Runtime state used by lifecycle commands and readiness checks, including the dev-mode Vite process-group leader PID. |\n| `~/.solomon/logs/server/server.log` | Detached server stdout and stderr. |\n\n## Code map and tests\n\n- [`cmd/solomon/server/`](../../cmd/solomon/server/) owns command parsing, detaching, logs, and lifecycle requests (including stale-state reclaim on `stop`).\n- [`internal/server/service.go`](../../internal/server/service.go) owns listening, state, health, Vite startup, proxying, and shutdown.\n- [`internal/server/chat_api.go`](../../internal/server/chat_api.go) owns daemon chat runs, SSE replay and persisted snapshots.\n- [`internal/server/project_api.go`](../../internal/server/project_api.go), [`customization/api.go`](../../internal/server/customization/api.go) and [`model_api.go`](../../internal/server/model_api.go) own the non-chat GUI surfaces.\n- [`internal/server/terminal/manager.go`](../../internal/server/terminal/manager.go) and [`terminal/api.go`](../../internal/server/terminal/api.go) own PTY sessions, output replay, resize and WebSocket attachment.\n- [`internal/server/process_windows.go`](../../internal/server/process_windows.go) / [`process_unix.go`](../../internal/server/process_unix.go) own child-process teardown and server/Vite force-stop cleanup.\n- [`scripts/desktop_dev.go`](../../scripts/desktop_dev.go) reads the server state and starts Wails with its current local server URL.\n- [`test/server_runtime_test.go`](../../test/server_runtime_test.go) starts real local server processes with a fake Vite command to verify health, proxying, stop, and child cleanup.\n\n## See also\n\n- [Startup and CLI](startup-and-cli.md)\n- [Usage and commands](../user-guide/usage-and-commands.md#local-server)\n- [Data layout](../user-guide/data-layout.md#local-server-runtime)\n'})))()}var z;function B(){return(B=e((()=>{z="# Sessions and storage\n\n## Purpose\n\nPersist chat transcripts as JSON per project, resolve storage paths from project id, and support listing, resume, images, subchat paths, and background-subagent lifecycle state.\n\n## Packages and files\n\n| Package / file | Responsibility |\n|----------------|----------------|\n| `internal/chatstore/store.go` | `Session`, `Message`, read/write, list |\n| `internal/chatstore/images.go` | Image path repair and storage |\n| `internal/chatstore/subchat.go` | Subagent chat paths and image helpers |\n| `internal/chatstore/subsession.go` | Subagent records, statuses, active registry, and atomic persistence |\n| `internal/chatstore/checkpoint_sync.go` | Git OID fields on session |\n| `internal/paths/paths.go` | `SolomonHome`, chats, subagents, and image dirs |\n| `internal/project/project.go` | `Resolve`, `projectsId.json` |\n\n## Key types\n\n| Type | Fields (high level) |\n|------|---------------------|\n| `Session` | `ID`, `Title`, `Messages`, checkpoint fields, `ImageFiles`, `ImageSeq`, usage metadata |\n| `Message` | `Role`, `Content`, tool call ids, checkpoint stamp fields |\n| `SubSession` | Stable subchat ID, title, messages, parent/tool-call linkage, status, role, reasoning, pending nested spawns |\n| `ActiveSubagentsFile` | Process-level registry of background subagents currently running or queued |\n\n## Key functions\n\n| Function | Behavior |\n|----------|----------|\n| `WriteSession` / `ReadSession` | Atomic JSON under `projects/<hex>/chats/<id>.json` |\n| `NewPlaceholderChatID` | Temporary id until title finalize |\n| `ChatIDHex` | Stable id from title slug + timestamp |\n| `ListRecent` / `SessionWithLatestUserMessage` | `/resume` and `/export last` helpers |\n| `ChatsDir`, `SubchatsDir`, `PlansDir`, `TempDir` | Path helpers per project |\n| `SubagentsDir`, `ScheduledSubagentPath`, `ActiveSubagentsPath` | Global scheduled-subagent records and active-run registry |\n| `project.Resolve` | Canonical root + 64-char hex |\n\n## Persistence rules (runtime)\n\n- `Runtime.persistSession` writes only when `sessionFileCreated` and non-empty `Session.ID` and not `EphemeralSession`.\n- Ephemeral mode: `solomon temp exec`, or `/temp` on an empty REPL chat (`commands.TempChat` sets `Runtime.EphemeralSession`). Transcript stays in memory; no `WriteSession` until the user starts a normal chat (`/new`, `/resume`, or first persisted message after leaving ephemeral mode). `/export current` can still archive an ephemeral transcript to markdown under `~/.solomon/exported/` (or `[export].path`).\n- Legacy tool settings (`[tools].legacy`, `legacy_force`) are global in `config.toml`, not per-session. Deprecated `legacy_tools` fields in old session JSON are ignored.\n- User/assistant/tool append paths call persist after mutation (see [Agent turn pipeline](agent-turn-pipeline.md)).\n\n## Subagent persistence and lifecycle\n\nEvery non-ephemeral nested run has a stable ID derived from its parent chat, tool call, and spawn time. Its `SubSession` is written atomically as JSON before the nested stream starts and updated as messages, tool results, usage metadata, and status change.\n\nProject-origin subagents are stored under:\n\n```text\n~/.solomon/projects/<project-id>/chats/subchats/<subchat-id>.json\n```\n\nScheduled-origin subagents use the global directory:\n\n```text\n~/.solomon/subagents/<subchat-id>.json\n```\n\nWhile a background run is live, `~/.solomon/subagents/activeSubagents.json` records its ID, origin, status, session path, project, and spawn time. The in-memory registry owns cancellation and completion handles; the file is coordination and recovery metadata, not a second transcript.\n\nSubsession statuses are:\n\n| Status | Meaning |\n|--------|---------|\n| `running` | The nested stream is active or has been resumed in the background |\n| `queued` | Work is waiting to be consumed by the runtime |\n| `paused` | The run stopped because of timeout, cancellation of the context, or a recoverable error; it can be resumed |\n| `done` | The nested stream completed without further tool calls |\n| `cancelled` | The user explicitly cancelled the run; its transcript remains available |\n\n`/subagent stop` cancels the live context and persists `paused`; `/subagent cancel` does the same with `cancelled`; `/subagent resume` starts a background continuation. The native tool can also resume with a new task. `interrupt: true` requires `resume` and cancels the active resumed context before appending the new task. Nested subagent requests made while the parent session is unavailable are stored as pending spawn metadata and consumed when a suitable parent session becomes available.\n\nEphemeral parent sessions do not create persistent subagent records. On process startup, stale `running` entries in the active-run registry are reconciled as paused coordination state; the transcript JSON remains the source of message and status data.\n\n## On-disk layout\n\nSee [Data layout](../user-guide/data-layout.md) for the full `~/.solomon` tree diagram.\n\n## Extension points\n\n- New session fields: extend `Session` struct and migration in `FinishSessionLoad` if needed.\n- Alternate storage: would replace `WriteSession`/`ReadSession` (not pluggable today).\n\n## Related code\n\n- [`internal/chatstore/store.go`](../../internal/chatstore/store.go)\n- [`internal/chatstore/subsession.go`](../../internal/chatstore/subsession.go)\n- [`internal/agent/subagent/registry.go`](../../internal/agent/subagent/registry.go)\n- [`internal/project/project.go`](../../internal/project/project.go)\n\n## See also\n\n- [Checkpoints](checkpoints.md)\n- [Runtime and REPL](runtime-and-repl.md)\n- [LLM layer](llm-layer.md)\n"})))()}var V;function H(){return(H=e((()=>{V='# Skills and slash\n\n## Purpose\n\nSlash commands for session control, mode, config, and skills; skill registry at global/project/workspace scope; CLI `add`/`remove` and in-REPL skill tools.\n\n## Packages and files\n\n| Area | Path |\n|------|------|\n| Slash dispatch | `internal/agent/slash/dispatch.go` |\n| Command registry | `internal/agent/commands/builtin_slash.go`, `help.go` |\n| Command impls | `internal/agent/commands/*.go` (including [`export.go`](../../internal/agent/commands/export.go) for `/export`) |\n| Skills registry | `internal/skills/registry.go`, `add.go`, `remove.go`, `locate.go` |\n| Skill tools | `internal/agent/tools/load_skill.go`, `search_skill.go` |\n| CLI add/remove | `commands/add.go`, `commands/remove.go` |\n\n## Slash dispatch\n\n| Function | Behavior |\n|----------|----------|\n| `SlashDispatch` / `slash.Dispatch` | Parse line, forced `/skill:`, builtin registry, dynamic skill slashes |\n| `splitSlashArgs` | Quote-aware slash argument split (`slash/dispatch.go`) |\n| `commands.Deps` | Context, IO, `ProjHex`, `ProjRoot`, runtime callbacks |\n\nSlash handlers live in `commands` package; the runtime bridge constructs `Deps` from `Runtime` state ([`slash_deps.go`](../../internal/agent/runtime/slash_deps.go)).\n\n## Registry\n\n`/help` prints the authoritative sorted list from [`commands.Registry`](../../internal/agent/commands/help.go).\n\nCommon commands: `/agent`, `/chat`, `/resume`, `/new`, `/temp`, `/export`, `/summarize`, `/connect`, `/models`, `/legacytools`, `/btw`, `/cursortools` (Cursor API configured only), `/skills`, forced `/skill:<name> [request]`, and MCP-related slashes in `mcp_slash.go`.\n\n`/export` writes a markdown transcript via [`export.go`](../../internal/agent/commands/export.go) and [`export_transcript.go`](../../internal/agent/commands/export_transcript.go). Default output root is `~/.solomon/exported/`; override with `[export].path` in `config.toml`. User guide: [Usage and commands — `/export`](../user-guide/usage-and-commands.md#export-chat-transcript).\n\n`/legacytools` persists `[tools].legacy` and `[tools].legacy_force` to `config.toml` (global). `/cursortools` forces `[tools].cursor_internal_tools = false` (deprecated) and restarts the Cursor sidecar; visibility is gated by `config.CursorAPIConfigured`. Both are implemented in [`thinking.go`](../../internal/agent/commands/thinking.go). User guide: [Usage and commands — `/legacytools`](../user-guide/usage-and-commands.md#legacytools), [`/cursortools`](../user-guide/usage-and-commands.md#cursortools).\n\n`/btw` is a builtin reserved slash name, but unlike normal slash commands it is meant for the active generation window. The idle handler only prints usage; the runtime listener intercepts `/` during streaming and queues a transient no-tools side question. User guide: [Usage and commands — `/btw` side questions](../user-guide/usage-and-commands.md#btw-side-questions).\n\n## Skills registry\n\n| Function | Behavior |\n|----------|----------|\n| `LoadRegistry` / `SaveRegistry` | `~/.solomon/skills.json` authoritative map |\n| `WithRegistryLock` | File lock around registry updates |\n| `commands.Add` / `commands.Remove` | CLI and slash-driven install paths |\n\nScopes (last `/add` argument; default `global`):\n\n| Scope | Path |\n|-------|------|\n| `global` | `~/.solomon/skills/` |\n| `project` | `~/.solomon/projects/<id>/skills/` |\n| `local` | `<workspace>/.solomon/skills/` |\n\nSee [Data layout](../user-guide/data-layout.md#skills).\n\n**skills.sh URLs** — `/add https://skills.sh/owner/repo/skill [scope]` (and `https://www.skills.sh/...`) are normalized and turned into `npx --yes skills add <repo> --skill <pkg> -y`. The npm `skills` CLI stages files under `~/.agents/skills/`; Solomon then copies into the scope above. Solomon stages npm installs globally with `-g -y -a cursor`; the final Solomon scope is controlled by the last `/add` argument.\n\nThe native agent tool `installSkill(args []string, intent string)` uses the same `skills.RunInstall` pipeline. Pass the arguments after `/add` as an array. Tool installs are noninteractive and require an explicit user installation request; slash installs retain their confirmation prompt. Installation errors include the skills CLI output, including unavailable upstream skills.\n\n## Install command validation\n\nSkill installation commands coming from `/add npx ...`, `npm exec ...`, or a generated `skills.sh` install line are validated against an allowlist before execution.\n\nBehavior:\n\n- Only the `skills` package with subcommand `add` is accepted.\n- Only the repository target plus `--skill`, optional `-g`/`--global`, and `-y`/`--yes` are accepted after `skills add`.\n- Shell syntax is rejected instead of passed to `sh -c` / `cmd /c`.\n- Execution uses direct argv dispatch (`exec.CommandContext`) after validation, not a general-purpose shell string.\n\n## Forced skill slash\n\n`/skill:<name> [request]` is a special slash path handled before builtin slash dispatch and before dynamic skill slash lookup.\n\nBehavior:\n\n- Resolve `<name>` against installed skills using the same registry ordering as `loadSkill` resolution.\n- Support names with spaces without quoting; when names overlap, prefer the longest matching installed skill name.\n- Build a structured user payload that embeds the chosen skill body plus the optional trailing request.\n- Preserve the visible transcript line as `/skill:<name> ...` while sending the expanded payload to the model via `chatstore.Message.APIContent`.\n\nThis path is distinct from dynamic skill slash bindings (such as `/dup` or `/skill-dup`), which still prefill or submit the skill body directly.\n\n## Flow\n\n```mermaid\nflowchart LR\n  line["/command args"]\n  dispatch[SlashDispatch]\n  reg[commands.Registry]\n  handler[command func]\n  line --> dispatch --> reg --> handler\n```\n\n## Extension points\n\n- Add slash: implement handler, register in `builtin_slash.go` and `help.go`.\n- Add skill source: extend `skills/add.go` install paths.\n\n## Related code\n\n- [`internal/agent/slash/dispatch.go`](../../internal/agent/slash/dispatch.go)\n- [`internal/skills/registry.go`](../../internal/skills/registry.go)\n\n## See also\n\n- [Usage and commands](../user-guide/usage-and-commands.md)\n- [Native tools](native-tools.md)\n- [Runtime and REPL](runtime-and-repl.md)\n'})))()}var U;function W(){return(W=e((()=>{U='# Startup and CLI\n\n## Purpose\n\nDocuments how the `solomon` binary boots, branches on subcommands, and constructs the interactive runtime.\n\n## Packages and files\n\n| Package / file | Responsibility |\n|----------------|----------------|\n| `cmd/solomon/main.go` | Entry: logging, CLI branches, daemon-backed TUI client |\n| `cmd/solomon/exec.go` | `exec` / `temp exec`, `--json` / `--jsonl`, headless config |\n| `cmd/solomon/server/` | Detached local server lifecycle (`start`/`status`/`stop`/`restart`/`logs`) |\n| `internal/server/` | Local HTTP host: health, Vite proxy, process lifecycle |\n| `internal/agent/cievents` | CI event schema, JSONL/collector sinks, exit codes |\n| `internal/config/exec_resolve.go` | TOML → env → env-file for machine exec |\n| `internal/prompt` | Embedded `.tmpl` defaults, disk store, startup SHA review |\n| `internal/paths` | `SolomonHome()` → `~/.solomon`, `PromptTemplatesDir()` |\n| `internal/config` | Load/save TOML, onboard setup, provider resolve, model pick |\n| `internal/project` | `Resolve(wd)` → canonical root + 64-char hex id |\n| `internal/logging` | File logs under `~/.solomon/logs` |\n| `internal/chatstore` | Empty or loaded `Session` passed into runtime |\n| `internal/agent/runtime` | `NewRuntime`, `InitMCP`, `Run`, `RunPromptOnce` |\n\n## Key functions\n\n| Function | File | Behavior |\n|----------|------|----------|\n| `main` | `cmd/solomon/main.go` | Init logging; maintenance commands; early `exec` path; daemon-backed interactive TUI |\n| `runExecCLI` | `cmd/solomon/exec.go` | One-shot exec with optional machine output |\n| `config.ResolveExecConfig` | `internal/config/exec_resolve.go` | Headless credentials for `--json`/`--jsonl` |\n| `prompt.InstallTemplates` | `internal/prompt/install.go` | SHA review + sync before writing `prompts/templates/` (`make install`) |\n| `paths.PromptTemplatesDir` | `internal/paths/paths.go` | `~/.solomon/prompts/templates/` |\n| `config.RunInitialSetup` | `internal/config/onboard_setup.go` | First-run / incomplete LLM setup (required provider) |\n| `config.RunOnboardWizard` | `internal/config/onboard.go` | Interactive `/onboard` wizard: OpenAI or Anthropic Compatible API (optional skips on re-run) |\n| `config.NeedsOnboard` | `internal/config/onboard.go` | True when provider, API key, or model is missing |\n| `config.ResolveProvider` | `internal/config/config.go` | Active provider from `current.*` |\n| `project.Resolve` | `internal/project/project.go` | Map cwd → `(root, hex)` |\n| `agentruntime.NewRuntime` | `runtime/core.go` | OpenAI client, default `Mode: "agent"` |\n| `Runtime.InitMCP` | `runtime/mcp.go` | Start MCP manager from config |\n| `Runtime.Run` | `runtime/repl_run.go` + `runtime/repl/` | Interactive loop |\n| `Runtime.RunPromptOnce` | `runtime/core.go` | Single user message + turns |\n\n## Startup flow\n\n```mermaid\nflowchart LR\n  start[Run solomon]\n  load[Load config]\n  ok{LLM setup complete}\n  setup[RunInitialSetup / onboard]\n  tpl[prompt.StartupTemplates]\n  warn[Warn if still incomplete]\n  proj[Resolve cwd]\n  mode{CLI mode}\n  client[daemon TUI client]\n  repl[daemon PTY child / REPL]\n  execOnce[exec]\n  start --> load --> ok\n  ok -->|no| setup --> ok\n  ok -->|yes| warn\n  setup --> tpl --> warn\n  warn --> proj --> mode\n  mode -->|default| client --> repl\n  mode -->|exec args| execOnce\n```\n\n## CLI branches (early exit)\n\nBefore initial setup, `main` handles:\n\n- `solomon server ...` → detached local server lifecycle; does not load provider configuration\n- `solomon add ...` → `commands.Add` with `project.Resolve` deps\n- `solomon remove skill <name>` → `commands.Remove`\n- `solomon exec` / `solomon temp exec` → `runExecCLI` (human or `--json` / `--jsonl`; readline skipped in machine mode; **no** `StartupTemplates` — use interactive REPL to accept template edits)\n\nAfter initial setup on the **interactive REPL path** (the daemon-launched\n`--daemon-tui` child), `prompt.StartupTemplates` runs before the session loop:\ncopies missing `.tmpl` files, then prompts only when on-disk content diverges\nfrom a saved `[prompt_templates]` SHA (tampering after accept). Template\nupgrades from a new binary are synced during `make install` via `solomon\ntemplates install` (SHA check before writing files). See [Configuration](../user-guide/configuration.md#prompt_templates-system-prompt-templates).\n\nAfter runtime construction (REPL path only):\n\n- default — `solomon` attaches to a daemon-owned PTY running `Runtime.Run`\n- `solomon tui [directory]` / `solomon attach [directory]` — explicit aliases for the same client\n- REPL `/temp` — ephemeral in-memory chat ([`commands.TempChat`](../../internal/agent/commands/resume.go))\n\n## Session construction at boot\n\n`main` allocates an empty `chatstore.Session` (placeholder checkpoint fields, empty messages). The REPL or `/resume` loads or assigns ids; see [Sessions and storage](sessions-and-storage.md).\n\n## Extension points\n\n- New global CLI subcommands: add branch in `main` before REPL setup (mirror `add`/`remove` pattern with `commands.Deps`).\n- Boot-time defaults: `NewRuntime` and `config.Root` fields.\n\n## Related code\n\n- [`cmd/solomon/main.go`](../../cmd/solomon/main.go)\n- [`internal/config/config.go`](../../internal/config/config.go)\n- [`internal/project/project.go`](../../internal/project/project.go)\n\n## See also\n\n- [Runtime and REPL](runtime-and-repl.md)\n- [Configuration](../user-guide/configuration.md)\n- [Building and releases](../development/building-and-releases.md)\n'})))()}var G;function K(){return(K=e((()=>{G="# Supporting packages\n\n## Purpose\n\nMap of `internal/` packages that support the REPL, tools, auth, and UX but are not the core turn loop. Core orchestration lives in [`internal/agent/runtime/`](../../internal/agent/runtime/) — see [Runtime hub](runtime.md) and [Agent turn pipeline](agent-turn-pipeline.md). Every package path: [Package index](package-index.md).\n\n## Packages\n\n| Package | Path | Role |\n|---------|------|------|\n| `tooling` | `internal/tooling/` | `Invocation` type; legacy `<tool_calls>` XML parse (`legacy_xml.go`) and stream writer (`legacy_stream.go`); tool name validation |\n| `tooloutput` | `internal/tooloutput/` | Truncate oversized tool JSON before the next LLM call; spill full payload to `projects/<id>/temp/` |\n| `search` | `internal/search/` | Legacy direct search engines plus the MCP Exa/Parallel router, monthly balance store, and native CloakBrowser fallback for `webSearch` |\n| `webfetch` | `internal/webfetch/` | Legacy HTTP fetcher plus MCP Exa/Parallel fetchers, native CloakBrowser fallback, and shared routing metadata for `fetchWeb` |\n| `research` | `internal/research/` | Asynchronous multi-round web research, evidence extraction, checkpointing, and HTML reports — see [Deep research](research.md) |\n| `cloak` | `internal/cloak/` | Go-owned lifecycle, JSON-lines process boundary, and DOM snapshot link extraction for the official CloakBrowser wrapper |\n| `logging` | `internal/logging/` | Level parsing, file rotation under `~/.solomon/logs` |\n| `termcolor` | `internal/termcolor/` | Terminal styling via lipgloss/termenv: dark palette, usage line, image tag colorization, `NO_COLOR` / pipe policy |\n| `clipboard` | `internal/clipboard/` | Cross-platform image paste for REPL |\n| `title` | `internal/title/` | Chat title slug and LLM title refinement |\n| `modelsapi` | `internal/modelsapi/` | List models from provider API (picker, `/models`) |\n| `logo` | `internal/logo/` | Embedded welcome crown; validated user logo/color overrides for the terminal banner |\n| `atmention` | `internal/atmention/` | `@` tag parsing, shortest unique tags, picker query scoring |\n| `instructions` | `internal/instructions/` | Load and cache `AGENTS.md`, `CLAUDE.md`, `GEMINI.md` (global + repo) |\n| `auth/openai/codex` | `internal/auth/openai/codex/` | ChatGPT Sub OAuth (PKCE), token refresh, JWT, Codex HTTP middleware |\n| `providersetup` | `internal/providersetup/` | Provider-specific setup during `/connect` and onboard wizard |\n| `integrations/cursor` | `internal/integrations/cursor/` | Cursor sidecar install dir, health, ensure configured |\n| `updater` | `internal/updater/` | GitHub release check, download/install, in-process restart |\n| `pathglob`, `gitignore` | `internal/pathglob/`, `internal/gitignore/` | Glob `**` matching and `.gitignore` for `find` |\n| `prompt` (shellutils) | `internal/prompt/shellutils/` | Platform-specific shell hints in templates |\n\n## Key entry points\n\n| Symbol | Package | Use |\n|--------|---------|-----|\n| `tooling.ExtractToolInvocations`, `LegacyStreamWriter` | `tooling` | Legacy XML tool blocks; early stop at `</tool_calls>` |\n| `tooloutput.Service`, `applyToolOutput` | `tooloutput` | Truncation and spill from agent turn pipeline |\n| `search.Engine` implementations | `search` | Called from `web_search.go`; `internal` resolves to the runtime MCP router |\n| `webfetch.Fetcher` implementations | `webfetch` | Called from `fetch_web.go`; `internal` resolves to the runtime MCP fetch router |\n| `logging.Log`, `Configure` | `logging` | Startup in `main`, tool errors |\n| `termcolor.Init`, `WrapUser`, `UsageTokensLine` | `termcolor` | Startup in `main` / `exec`; REPL prompt and footers |\n| `clipboard.PasteImage`, `HasImage` | `clipboard` | Ctrl+V image paste in REPL |\n| `title.NormalizeSlug`, gen helpers | `title` | Session titles |\n| `modelsapi` list helpers | `modelsapi` | `/connect` / wizard model pick |\n| `atmention.ShortTag`, `MatchQuery` | `atmention` | `@` picker and tag expansion |\n| `instructions.Loader` | `instructions` | System prompt instruction files |\n| `codex.OAuth`, `codex.Refresh` | `auth/openai/codex` | ChatGPT Sub login and token rotation |\n| `providersetup.RunProviderSetupByKind` | `providersetup` | `/connect` provider flows |\n| `cursor.InstallDir`, `EnsureConfigured` | `integrations/cursor` | Sidecar paths and install |\n| `updater.Check`, `updater.Install` | `updater` | `/update`, `/upgrade`, `/autoupdate` |\n\n## Tool output spill\n\nWhen a tool result exceeds `[tool_output]` limits, `tooloutput.Service` keeps a truncated summary for the model and writes the full body under `~/.solomon/projects/<id>/temp/`. Cross-process cleanup is coordinated via `~/.solomon/temp.txt`. User guide: [Data layout — Tool output spill](../user-guide/data-layout.md#tool-output-spill-temp). Tests: [`test/tooloutput_test.go`](../../test/tooloutput_test.go), [`test/tool_output_integration_test.go`](../../test/tool_output_integration_test.go).\n\n## ChatGPT Sub auth\n\nProviders with ChatGPT subscription OAuth store tokens in `config.toml` today. Flow: browser PKCE via [`oauth.go`](../../internal/auth/openai/codex/oauth.go) → refresh via [`Refresh`](../../internal/auth/openai/codex/oauth.go) → request shaping in [`chatgpt_middleware.go`](../../internal/auth/openai/codex/chatgpt_middleware.go). Wired from `/connect` through `providersetup` and `config`. Tests: [`test/provider_auth_test.go`](../../test/provider_auth_test.go), [`test/codex_chat_request_test.go`](../../test/codex_chat_request_test.go).\n\n## Cursor sidecar (Go side)\n\nFull architecture: [Cursor integration](cursor-integration.md). Install paths and process manager: [`internal/integrations/cursor/`](../../internal/integrations/cursor/). Runtime: [`cursor_sidecar.go`](../../internal/agent/runtime/cursor_sidecar.go). User TOML: [Configuration — Cursor integration](../user-guide/configuration.md#cursor-integration-tool-execution).\n\n## Extension points\n\n- New legacy web search engine: add file in `internal/search/`, register it and update config docs. Exa/Parallel MCP adapters are host-managed factories built from `mcp.json`; CloakBrowser is a native local fallback.\n- Logging: `log_level` in config TOML.\n- Terminal colors: env vars and TTY detection in `termcolor.Init` — see [Terminal setup](../user-guide/terminal-setup.md).\n- Instruction files: extend `instructions/discover.go` and prompt render — see [Project instructions](../user-guide/project-instructions.md).\n\n## Related code\n\n- [`internal/search/engine.go`](../../internal/search/engine.go)\n- [`internal/tooloutput/service.go`](../../internal/tooloutput/service.go)\n- [`internal/instructions/loader.go`](../../internal/instructions/loader.go)\n- [`internal/auth/openai/codex/oauth.go`](../../internal/auth/openai/codex/oauth.go)\n- [`internal/updater/check.go`](../../internal/updater/check.go)\n\n## See also\n\n- [Configuration](../user-guide/configuration.md)\n- [Native tools](native-tools.md)\n- [LLM layer](llm-layer.md)\n- [Runtime hub](runtime.md)\n"})))()}var q;function J(){return(J=e((()=>{q=`# Usage permissions and execution backends

The daemon applies Usage before executing a tool, including deferred SDK calls inside \`orchestrate\`. Files and Web remain separate policies. Changing protected defaults, maximums or the selected backend requires the installed administrator helper. The resulting preferences are also saved in \`config.toml\` under \`agent_permissions\`. Effective authorization comes from the protected revisioned state, rather than trusting editable preferences.

| Usage | File modifications | Shell commands | Host execution |
| --- | --- | --- | --- |
| Read only | Blocked | Blocked | Blocked |
| Ask first | Approval for each action | Approval, sandbox only | Blocked |
| Ask for execution | Allowed within Files | Allowed in the sandbox | Approval for the exact command |
| Full access | Allowed within Files | Uses the execution target permitted by Web | No additional Usage approval |

Unknown external tools are treated as potentially mutating. Read-only inspection tools remain available. Skill installation is a host operation and requires host authorization outside Full access. User-issued slash commands are distinct from agent tool execution.

## Shell and orchestration

The shell JSON schema accepts an optional boolean \`trueshell\`, defaulting to false. The SDK exposes it as an optional final argument, for example \`sdk.Shell(command, intent, true)\`. The timeout and structured-result variants accept the same argument.

Approvals contain the exact tool name, arguments, execution target and parent \`orchestrate\` call ID. Approval of one command does not approve later commands from the script. Decisions are single use, bound to the chat, canceled with the originating request and checked against the current protected maximum before execution.

Native file tools continue checking Files boundaries. On Windows, restrictive managed Web permissions keep ordinary shell commands in the selected sandbox even with Full access. Explicit host execution is refused under those Web permissions because an unrestricted process can ignore proxy settings. When allowed, explicit host execution leaves the filesystem sandbox and uses the host account's permissions. Protected-configuration argument checks and managed Web handling remain active.

Use \`sdk.HTTPRequest\` for local and remote HTTP APIs. It applies the same Web approvals as browser tools and returns the endpoint's status and body even for HTTP errors. Windows AppContainer also makes \`solomon web-request\` available for shell scripts. Local privileged services such as the Docker engine pipe remain outside the AppContainer boundary.

## Backends

- Internal uses Bubblewrap on Linux, Seatbelt on macOS and an AppContainer token plus a kill-on-close Job Object on Windows.
- Docker and Podman use the same OCI command construction, a read-only container root, scoped writable mounts, separate process and network namespaces, dropped capabilities and no privilege escalation. Linux runtime directories are mounted read only so host development commands remain available.
- The current OCI implementation targets a local Linux engine and a locally generated empty \`solomon-sandbox:local\` image. It imports the empty filesystem through the selected engine and never pulls a third-party image. Host runtime mounts provide the executables and libraries. Native host binaries and the Unix Web gateway are mounted into the container. Non-Linux OCI hosts still require a packaged Linux gateway and filesystem mapping before they can provide equivalent execution.
- An unavailable backend produces an error. There is no automatic switch to host execution or another backend.

Linux sandboxes expose the selected Files roots and individually approved attachments. Solomon's private state is masked; attachments are mounted individually without revealing neighboring private files. Runtime files under standard system directories are readable, and temporary files use isolated storage. Direct IP networking is disabled; \`solomon web-request\` uses the daemon gateway and its existing Web approvals.

Windows AppContainer preparation grants its unique SID scoped filesystem access, denies private state, launches suspended, assigns the child to its Job Object and resumes it. Token creation uses the system-exported \`CreateAppContainerToken\` API to initialize the AppContainer object namespace; this export is undocumented and backend availability is checked before use. SSH service desktops receive temporary permissions for the unique sandbox SID, without changing the active interactive window station. Cleanup terminates the job and revokes temporary SID entries. The Windows native path was exercised on Beast, including a medium-integrity token with administrator membership disabled. PowerShell \`-Command\` starts in a \`Solomon:\` filesystem drive rooted at the allowed working directory, avoiding enumeration of denied ancestor directories. Exact attachment reads are supported; commands such as \`cmd.exe type\` that enumerate a private parent directory can still fail. The native macOS implementation was exercised in a Sonoma recovery VM on an AMD host, both as root and under UID 501, then verified again under UID 501 on the fully installed Sonoma 14.8.9 desktop (23J631).

The native Linux, macOS and Windows backends expose the daemon's authenticated SOCKS5 proxy on a per-command Unix socket. Linux-hosted Docker and Podman use the same proxy. HTTP and HTTPS clients with Unix socket proxy support, including compatible builds of curl and Git, use it through the command environment. The daemon checks each HTTP request against the chat's Web policy and uses a temporary CA for client-side TLS. Requests needing approval appear in the same Web access card as requests made by Solomon's Web tools. Other clients can use \`solomon web-request\` for HTTP requests. On Windows, the proxy socket is on the command's starting drive because Windows resolves its URL path relative to the client's current drive.

When a Windows Files scope includes Solomon's own state directory, AppContainer setup protects that directory from inherited ACL changes. Solomon initializes a persistent deny entry for its AppContainers there. Routine commands reuse the exclusion and continue to use a unique SID for temporary filesystem grants. The remaining authorized directories still use NTFS ACL inheritance. Shell diagnostics report slow preparation and cleanup separately from the child process runtime.

Windows AppContainer shell calls start with workspace access when permitted by Files. For additional access, declare existing files or directories with \`filePaths\` or \`sdk.ShellWithPaths(command, intent, paths)\`. Solomon resolves each path, checks the Files policy and grants approved paths for the command without a separate approval. For a new file, declare its existing parent directory. Protected paths remain excluded. Declaring a large directory can still incur ACL propagation. Usage and Web approvals remain separate.

An \`orchestrate\` invocation prepares one Windows AppContainer and one workspace grant for its shell calls. Each call still has its own process job, timeout, temporary directory, Web gateway and additional file grants. Solomon releases the workspace grant when the orchestration ends.

## Surfaces and persistence

Access → Permissions contains Files, Web and Usage default/maximum controls. The backend selector belongs to Usage and lists available runtimes. The composer stores per-chat Usage choices in the daemon database, bounded by the protected maximum. Rate-limit resumption retains the interrupted Usage choice and applies a subsequently lowered chat limit.

The terminal command is \`/agent-permissions\`:

\`\`\`text
files default|maximum [none|workspace|user|system]
web default|maximum [none|ask|ask-new-links|open]
web approved list
web approved search <text>
web approved revoke <link-or-section>
usage default|maximum [read-only|ask|ask-execution|full]
usage backend [internal|docker|podman]
\`\`\`

Without a value, a command reports its current setting. Protected changes use the same system elevation path as Desktop. The daemon approval API is shared by the GUI and Mission terminal, and the interactive REPL also supports exact-action confirmation. No remote execution-environment selector is introduced.

## Verification

The \`test/usage_*_test.go\` and Windows-only \`test/windows/\` suites cover policy ordering, protected revision chaining, per-chat persistence, schema upgrades, cancellation, single-use approvals, SDK orchestration, Files scopes, attachments and Web gateway behavior. Linux integration exercises real Bubblewrap and Docker when available. Podman runtime tests skip when it is absent. GUI browser tests cover Usage approval and the default/maximum/backend controls.

Validation of this checkout passed the complete root Go suite, focused Usage race tests, \`go vet\`, the GUI production build, all 308 GUI tests, four browser permission tests, TUI library tests and the Mission daemon/approval client tests. Real Linux runs covered Bubblewrap and Docker, all four Files scopes, explicit environment forwarding, attachments, direct-network rejection, broker approvals and container removal after timeout. Windows native tests ran on Beast and covered cmd.exe workspace writes, Windows PowerShell and PowerShell 7 writes in paths containing spaces and apostrophes, Files none, exact attachment reads without access to neighboring files, external-file denial, direct-network denial, Web approval and child-process termination. They also ran under a restricted medium-integrity token. Native macOS tests passed in the Sonoma recovery VM under root and UID 501, covering all four Files scopes, private-state masking across symlinks, attachments, direct-network denial, Web approval, external-signal denial and process-group cancellation. The \`test/darwin/\` suite preserves these checks. The same suite and CLI startup also passed on the fully installed Sonoma 14.8.9 desktop. Apple Silicon runtime validation remains outstanding.

The legacy Mission presentation suite is not green: it still expects removed prototype executables such as \`paper\` and historical layouts. Those failures are separate from the passing daemon/approval client tests. Podman was not installed on the test machine. Non-Linux OCI execution remains unfinished as described above; a packaged gateway and platform runtime tests are required before claiming equivalent support. macOS cancellation terminates the command process group and bounds output-pipe waiting; descendants that deliberately create independent sessions require additional lifecycle handling.
`})))()}var oe;function se(){return(se=e((()=>{oe=`# Portal: Building & releasing

How to build, test, and tag Solomon from source.

## Articles

| Article | Summary |
|---------|---------|
| [wiki.md](wiki.md) | Single-source documentation: GitHub Wiki and Pages publishing |
| [contributing.md](contributing.md) | First contribution, local setup and pre-PR checks |
| [building-and-releases.md](building-and-releases.md) | \`go vet\`, build, release workflow, CI |
| [testing.md](testing.md) | Test layout, pyramid, helpers, when to mock |
| [chat-performance.md](chat-performance.md) | In-app thread timings and reproducible navigation benchmark |
| [cookbook.md](cookbook.md) | Recipes: slash, tools, REPL, providers, Cursor |
| [ci-github-actions.example.yml](ci-github-actions.example.yml) | Example workflow: \`--jsonl\` stream and \`--json\` report |

## Suggested order

**Contributor**

1. [Contributing](contributing.md)
2. [Building and releases — Development checks](building-and-releases.md#development-checks)
3. [Testing](testing.md)
4. [Cookbook](cookbook.md) — for the kind of change you are making
5. [Overview](../architecture/overview.md) — package map
6. Architecture article for the area (see [architecture portal](../architecture/README.md))

## See also

- [Main documentation index](../README.md)
- [Startup and CLI](../architecture/startup-and-cli.md)
`})))()}var ce;function le(){return(le=e((()=>{ce=`# Building and releases

## Development checks

From the repository root:

\`\`\`bash
go vet ./...
go test ./... -count=1
CGO_ENABLED=1 go test ./... -count=1 -race -timeout 20m  # Linux CI parity
go build ./cmd/solomon
\`\`\`

Same checks as [.github/workflows/release.yml](../../.github/workflows/release.yml), including \`make check-docs\`. The Linux matrix job enables CGO and the race detector; macOS and Windows run the non-race suite:

\`\`\`bash
CGO_ENABLED=1 go test ./... -count=1 -race -timeout 20m
\`\`\`

The workflow also runs:

- \`check_doc_paths.go\` — markdown links between docs, \`#\` anchors, and cited code paths
- \`check_package_index.go\` — every Go package under \`internal/\` and \`cmd/\` listed in [Package index](../architecture/package-index.md)

Strategy, helpers, and when to mock: **[Testing](testing.md)**. Feature recipes: **[Cookbook](cookbook.md)**.

## Tests (quick reference)

All tests live in [\`test/\`](../../test/), package \`test\`. Full guide: [Testing](testing.md).

\`\`\`bash
go test ./... -count=1
CGO_ENABLED=1 go test ./... -count=1 -race -timeout 20m  # Linux CI parity
go test ./test -run TestSlashDispatch -count=1
\`\`\`

### Coverage map (summary)

| Area | Example test files |
|------|-------------------|
| Slash dispatch | \`slash_dispatch_test.go\` |
| Legacy XML tools | \`legacy_tools_test.go\`, \`legacy_runtime_test.go\` |
| REPL editor / completion | \`repl_editor_test.go\`, \`repl_complete_test.go\`, \`repl_complete_path_test.go\` |
| Checkpoints | \`checkpoint_truncate_test.go\`, \`checkpoint_staging_test.go\` |
| LLM / stream | \`stream_integrity_test.go\`, \`api_resilience_test.go\`, \`anthropic_test.go\` |
| Tools | \`edit_file_test.go\`, \`find_test.go\`, \`tooloutput_test.go\` |
| Skills | \`skills_test.go\`, \`skills_search_test.go\` |
| MCP | \`mcp_config_test.go\`, \`mcp_adapter_test.go\` |
| Deep research / web surfaces | \`web_surfaces_test.go\`, \`research_store_test.go\` |
| Auth / Codex | \`provider_auth_test.go\`, \`codex_chat_request_test.go\` |
| CI events | \`cievents_test.go\` |
| Cursor integration | \`cursor_paths_test.go\`, \`stream_cursor_tool_test.go\` — [Cursor integration](../architecture/cursor-integration.md#debug-playbook) |
| Updater | \`updater_test.go\`, \`commands_update_test.go\` |

Prefer regression tests in \`test/\` when fixing REPL, turn pipeline, or tool behavior.

## Local build via Makefile

\`\`\`bash
make build
\`\`\`

Produces \`solomon\` (Unix/macOS) or \`solomon.exe\` (Windows). \`CGO_ENABLED=0\` per [Makefile](../../Makefile).
Builds from a non-tagged or dirty checkout carry a \`<base>-dev-<commit>\` version
and are compared against the latest release commit before startup auto-update.
Replacement requires two checks: the release must be proven to descend from the
local commit, and the pre-build source tree must match that commit's committed
tree. Dirty builds, missing source snapshots, divergent commits, and unavailable
ancestry checks prevent replacement. Commit timestamps can protect a newer local
build, but never authorize replacement on their own.
A release version can be supplied
explicitly with \`make VERSION=vYYYY.MDD.N build\` when needed. A \`VERSION\`
inherited from the shell is ignored unless it was resolved by a parent Make
invocation, so a stale environment value cannot pin subsequent installations.
Every Make build reads tags from Git remote \`origin\` using \`git ls-remote\`
and selects the newest release tag. If origin is unreachable or has no valid
release tags, it uses local tags. This does not fetch or modify local tags and
does not call the GitHub API. No release number is hardcoded.
The resolver runs once and shares its
result with recursive Make invocations, keeping CLI and desktop versions aligned.
Development builds retain their source commit and \`-dirty\` marker even when the
release baseline advances.

Makefile and release builds also embed the Git source-tree hash captured before
compilation and version stamping. The update check displays the release tag only
when both the full current commit and this input tree match the release's source
commit. Uncommitted source changes retain \`-dirty\`; a newer commit retains \`-dev\`.
Generated outputs ignored by Git do not change this source fingerprint. The
release workflow creates a tag on the source commit, so that commit is the
pre-release baseline; its parent would omit the last actual code change.
Executable checksums still verify downloads, but do not determine development
status. Builds made directly with \`go build\` lack this source snapshot and cannot
be promoted to a release by the source-tree comparison.

An explicit \`solomon upgrade\` checks the installed binary's version and replaces
development builds with the latest published release, including dirty builds or
builds at the same or a newer source commit. Source ancestry checks apply to
automatic updates; they do not block this explicit request.

The running daemon is the version authority for the desktop app, TUI and
\`solomon version\`. Use \`solomon version --binary\` only to inspect the installed
binary independently of the daemon. If no daemon is available, the normal
version command reports that fact instead of substituting a binary version.

On Linux, Windows and macOS, \`solomon upgrade\` and TUI updates use a detached coordinator. It
downloads and verifies the release before interrupting work, closes the native
Solomon clients, stops the daemon and its PTYs/workers, replaces the binary, and
starts the daemon in its previous mode. In normal mode it serves the release's
bundled UI; in dev mode it restarts Vite in the previous GUI directory. Desktop windows are
reopened and attached TUIs re-enter through the installed CLI. The desktop shell
loads UI assets and API data from the daemon, so it does not retain a separate
frontend version. A failed installation restores the previous binary and restarts
the runtime. Progress and errors are written to \`~/.solomon/logs/update/update.log\`
(under \`SOLOMON_HOME\` when configured). Native clients register a graceful shutdown handshake on all three platforms.
Windows runs the coordinator from a separate executable copy to release installation
locks, and reopens TUI transports in a new console. Unix TUI transports resume in
their existing terminal. CI runs the runtime handoff tests on all three platforms.

## Application icon

The shared icon is generated from the terminal and GUI Braille art in
[\`internal/logo/logo.txt\`](../../internal/logo/logo.txt) and its color map in
[\`internal/logo/colors.txt\`](../../internal/logo/colors.txt). The Go renderer is
[\`internal/logo/icon.go\`](../../internal/logo/icon.go). After editing either
source file, run:

\`\`\`bash
go generate ./internal/logo
\`\`\`

This updates the root \`icon.svg\` and \`icon.png\`, plus the desktop app assets.
The GUI's Vite configuration runs the generator before serving or building, so
the favicon and Wails platform icons stay in sync. Treat generated icon files as
outputs; edit the two source maps instead.

## Install from module path

Module path: \`github.com/SAPPHIR3-ROS3/Solomon/v2026\`

\`\`\`bash
go install github.com/SAPPHIR3-ROS3/Solomon/v2026/cmd/solomon@latest
go install github.com/SAPPHIR3-ROS3/Solomon/v2026/cmd/solomon@v2026.527.2
\`\`\`

Release tags use calendar semver \`vYYYY.MDD.N\` (month×100+day in the middle component, e.g. \`v2026.527.2\` = 2026, May 27, revision 2).

## Yearly module path updates

When the calendar year advances, create a new major module path (e.g. \`.../Solomon/v2027\`) and update imports. Older paths remain installable via their existing tags (\`@v2026.527.2\` on \`/v2026\`, etc.).

## Releases

### CI and calendar tags

Push and pull requests run vet, test, and build ([release.yml](../../.github/workflows/release.yml)).

**Actions → Release → Run workflow** creates tag \`vYYYY.MDD.N\`, GitHub release assets, and a GitHub release.

Prebuilt binaries are attached per platform; the install scripts download those assets by default.

The release workflow also builds Wails desktop assets on native Windows,
Linux, and macOS runners for amd64 and arm64. macOS assets contain a
\`Solomon.app\` bundle; Linux and Windows assets contain the desktop executable.
All desktop artifacts must build successfully before the release tag and
checksums are published. The first CLI launch completes GUI installation using
these assets, including when the CLI was built with plain \`go install\`.

The release tag points to a commit containing the generated Cursor and frontend
bundles. These assets stay out of the development branch. Before pushing the tag,
CI compiles an archive of that commit for Linux, Windows and macOS without running
the bundlers, so missing embedded files fail before publication. Upgrade smoke
tests give older Unix releases a controlling terminal for their restart scripts.
They check the installed binary with \`version --binary\` and wait for both the
binary and daemon to reach the target version. To recheck a published release
without creating another tag, run the workflow with \`smoke_release_tag\` set to
that release tag.
Windows upgrade checks start the CLI through WMI with the runner user's environment,
because the Actions job forbids the process breakaway requested by older updaters.

## See also

- [Installation and PATH](../user-guide/installation.md)
- [Overview](../architecture/overview.md)
- [Testing](testing.md)
- [Startup and CLI](../architecture/startup-and-cli.md)

## Native desktop client (Linux)

The desktop client embeds the production React UI. It connects to the same
Solomon daemon used by the web client and starts that daemon when needed.
Closing the window leaves daemon-owned chats and terminals running.

Install the GTK 3 and WebKitGTK 4.1 development packages first. On Debian:

\`\`\`bash
sudo apt install libgtk-3-dev libwebkit2gtk-4.1-dev
make desktop-install
\`\`\`

For a local development-package installation, Make also checks
\`\${XDG_DATA_HOME:-~/.local/share}/solomon/desktop-devlibs\` (override with
\`DESKTOP_DEVLIBS\`). Its \`usr/lib/<multiarch>/pkgconfig\` files must point to the
local headers and libraries, and library symlinks must resolve to installed
runtime libraries. Keep this directory outside \`/tmp\` so cleanup does not break
later builds. The local include path also invalidates stale CGO cache entries.

This installs \`solomon\` and \`solomon-desktop\` in \`BIN_DIR\` (the Go binary
directory by default), plus the Solomon icon and launcher under
\`\${XDG_DATA_HOME:-~/.local/share}\`. Open **Solomon** from **Show Applications**.
\`desktop-install\` uses the coordinated runtime handoff and preserves the daemon's prior mode after restart.
The desktop gateway adapts native WebView requests for older running daemons.

On Linux, \`make hot-install\` updates the CLI, web frontend, integrations and
native desktop client, including its icon and application-menu entry, then
closes the running native clients, then restarts the daemon in its previous mode
and reopens those clients using the installed binaries. The command verifies the
daemon's build and waits for each reopened client to register before reporting
success. Chat history and settings remain saved. It builds the native client before
stopping the daemon; missing GTK/WebKit development packages abort the command
while the existing daemon keeps running. \`make desktop-install\` uses the same coordinated restart rather than preserving
the running daemon process.

The progress output retains the original nine numbered steps, reordered so
compilation and dependency preparation finish before shutdown. Staged CLI
compilation, Cursor dependency preparation, and restart with verification are
shown as unnumbered status messages. An already installed CloakBrowser still
appears as a skipped step.

For separate builds:

\`\`\`bash
make gui-build       # compile and stage the shared embedded frontend
make desktop-build   # build gui/desktop/build/bin/solomon-desktop
\`\`\`

\`make build\` and \`make install\` also compile the web frontend. Direct \`go build\`
uses the last staged frontend; run \`make gui-build\` first to refresh it.
\`SOLOMON_BINARY\` can point the desktop client at a CLI outside its own directory.
`})))()}var ue;function de(){return(de=e((()=>{ue=`# Measuring thread navigation

Thread switches automatically record a bounded history of 100 samples on the
device. Open **Settings → Advanced → Chat performance**, switch between threads,
then return and choose **Refresh measurements**. **Copy report** and **Export JSON**
include every phase; the report survives reloads and hot installations in the
same browser profile. **Clear measurements** starts a fresh measurement session.
The report includes IDs and timings, but no message text, titles, project paths,
or attachment data. The GUI build timestamp appears in the panel and in each
sample, so exports distinguish measurements taken before and after a hot install.

The browser console also exposes \`window.solomonPerformance.report()\`, \`.clear()\`
and \`.download()\` after the first navigation or opening the diagnostics panel.

| Metric | Meaning |
| --- | --- |
| \`cached\` | The requested transcript was already in frontend memory |
| \`selectedMs\` | Time from navigation handler entry to selecting the transcript |
| \`commitMs\` | Time until ChatView's layout effect, including React and Markdown rendering |
| \`paintOpportunityMs\` | Time to the second animation frame after commit; a paint opportunity proxy |
| \`chat.endpoint\` | Resolving the desktop daemon URL |
| \`chat.headers\` | Fetch until response headers; includes browser scheduling and network/server time |
| \`chat.body\` / \`chat.json\` | Reading the response body / synchronous JSON parsing |
| \`chat.normalize\` / \`cache.save\` | Payload conversion / saving the frontend snapshot |
| \`chat.total\` | Entire transcript request and conversion |
| \`git.branches\` / \`git.worktrees\` | Concurrent Git metadata requests |
| \`longTasks\` | Browser tasks longer than 50 ms overlapping navigation through 500 ms after the paint opportunity |
| \`highlighting\` | Aggregate elapsed highlighting promises, including grammar loading; not pure CPU time |

Ready does **not** mean every asynchronous syntax highlight or image has finished.
Spans overlap and must not be added together. Long tasks are unavailable in some
WebViews and include other work on the same browser main thread. Hidden windows
throttle animation frames; measure while the app is visible. Counts and character
size help compare equally sized histories. Errors and cancelled samples are kept
but excluded from latency percentiles. Capture both cold first opens and repeated
switches: a fast cache selection with a slow commit points to rendering rather than
a missing prefetch.

## Reproducible benchmark

From \`gui\`:

\`\`\`sh
npm run benchmark:chat -- --messages 20,100,300 --repeats 6 --output /tmp/chat-performance.json
\`\`\`

This builds a separate, optimized production fixture, runs the actual ChatView
and useChatRuntime in headless Chromium, and reports first-load and cached median,
p95 and maximum latency. Histories contain Markdown, tables and code blocks. The
server is simulated with a declared delay (default 50 ms; change with
\`--server-delay\`). The first two switches populate the cache, followed by the
requested number of repeated switches. It does not contact the user's daemon or
change conversations. Temporary bundles are removed after the run. Set
\`SOLOMON_TEST_BROWSER\` to select a Chromium executable.

Synthetic results expose size-dependent rendering costs; they are not measurements
of the installed desktop WebView or the user's real transcripts. Use the exported
in-app report to validate the actual regression before choosing an optimization.

## Linux desktop engine and interactions

The native Wails client on Linux uses WebKitGTK, which can behave differently
from Chromium. Run the production fixture in an isolated GTK WebView under Xvfb:

\`\`\`sh
node gui/scripts/benchmark-chat-navigation.mjs --engine webkitgtk --floating-letters --tools --interactions --messages 100,300,1000 --repeats 6 --max-cached-ms 750 --output /tmp/desktop-chat-performance.json
\`\`\`

Requires \`xvfb-run\`, \`/usr/bin/python3\`, PyGObject and the WebKit2 4.1 GI bindings.
It uses the installed WebKitGTK engine and a desktop \`ServerBridge\` fixture;
it does not attach to or restart the live Wails app and never writes real chats.
The JSON report identifies the engine/version and includes cold and cached
navigation timings. \`--tools\` adds tool cards; \`--interactions\` exercises draft
restoration, tool expansion/collapse, scrolling during transcript updates,
prepending older history without moving the reading anchor, returning to the
bottom, returning from Editor, and rapid thread switches. It counts card geometry
reads after the interface settles and fails if idle decoration repeatedly
measures historical cards. Uncaught errors and rejected promises fail the run.
\`--engine chromium\` runs the same fixture and assertions in Chromium.

Only the recent 60 messages (extended to a complete turn) mount initially.
Earlier history appears in pages when scrolling to the start or selecting
**Load earlier messages**. The window and reading position survive
thread and Editor switches, and are stored in session storage for reloads. Parsed Markdown trees use a bounded memory cache;
no rendered DOM or component interaction state is shared between messages.

\`npm run test:desktop:linux\` runs the WebKitGTK interaction checks with a 750 ms
cached p95 budget. Reports are written before timing-budget failures are raised.

\`npm run test:animation:desktop\` measures actual canvas draw cadence in isolated
WebKitGTK at high letter density, with 100- and 300-message histories and tool
cards. Each streaming sample lasts at least five seconds. It reports idle and
streaming FPS, frame-gap p95/p99/maximum, frames exceeding 25/50 ms, draw-time p95
and range measurements per frame. It fails below 55 average FPS or above a 50 ms
maximum frame gap; the JSON report is written before a budget failure. These
numbers describe the test host, not a guarantee for every desktop/GPU. Keep this
timing run isolated from builds and other test workloads.

Flight targets are cached until content, scrolling, fonts or layout changes.
Highlights remain registered between frames and are removed as letters land;
they are still rebound synchronously when Markdown replaces text nodes.
Historical indexed entries retain identity through tail updates, including
fallback checkpoint context, so unchanged user/assistant turns can skip React
renders during token presentation. A browser regression verifies zero range
measurements and zero highlight rebuilds across unchanged in-flight frames.

\`npm run test:composer\` and \`npm run test:composer:desktop\` check the real ChatView
in Chromium and isolated WebKitGTK. Sending a follow-up must leave the preceding
answer's completed duration intact, with no live counter until the new assistant
turn begins. Composer checks cover the final character moving a complete word
to the next line, editing inside that word, deletion moving it back, explicit
newlines, long unbroken input and width changes without another keystroke. They
also reject page errors, including ResizeObserver feedback loops.

These interaction checks also cover reasoning availability: first-token timings
without reasoning text show a static "thought briefly" label with no expansion
control, including collapsed tool activity. Actual reasoning remains expandable with or without a duration and
appears when its streamed text arrives. Collapsed tool summaries aggregate only
the durations of messages containing reasoning text.

Floating-letter presentation has a separate queue: a visual token contains up to
four Unicode graphemes and advances every 60 ms. Fast network chunks and dropped
frames never reveal a full line to catch up. A finished stream drains its queue;
disabling the effect or reduced-motion preference reveals the stored text
immediately. Navigating away cancels the queue and reopening a thread does not
replay its history. Native interaction checks include burst pacing, stream
completion with queued tokens, and leaving the view during a queued response.

Presentation identifies a response by its role and checkpoint sequence. The
temporary streaming ID becomes a server ID in the final snapshot; treating that
as a new response used to reset the visual queue and replay the settled text.
The queue and canvas now share the checkpoint identity while message actions
continue using the server ID. Browser and native checks replace IDs with a real
\`chat_snapshot\` event during the queue and after landing, checking monotonic
progress, small token steps and zero flights for already settled letters. A
separate checkpoint containing identical text must still animate normally.

The native checks also finish an incomplete bold span after its letters have
landed and count subsequent flight paints. Closing Markdown syntax must produce
zero new flights for existing glyphs. Text reconciliation keeps each response's
rendered baseline, preserves retained glyph positions across formatting changes,
and bounds the detailed diff so long rewrites cannot create quadratic work.

Inline delimiter tests also close \`**\`, \`*\`, \`__\`, \`_\`, \`~~\` and backticks while
letters are still flying. A MutationObserver samples highlight bindings in the
same commit, before the next animation frame: each range must already reference
the new formatted text. This catches a one-frame reveal/hide flash that checking
only completed animations cannot detect. Rebound flights retain their original
start time and update their font without restarting their trajectory.
`})))()}var fe;function pe(){return(pe=e((()=>{fe=`# Contributing

Use this guide for a first local change. Keep the change focused, include a regression test for behavior changes, and update the affected documentation in the same patch. Never commit credentials, personal configuration, session data or logs.

## Prerequisites and checkout

Install Git, Go at the version required by [go.mod](../../go.mod), Node.js 22+ with npm, and GNU Make. Native desktop development additionally requires the platform toolchain: GTK3/WebKitGTK 4.1 development packages on Linux, Xcode Command Line Tools on macOS, or the Windows desktop build prerequisites and WebView2. The CLI build does not require the Linux desktop headers.

\`\`\`bash
git clone https://github.com/SAPPHIR3-ROS3/Solomon.git
cd Solomon
make build
\`\`\`

\`make build\` prepares the Cursor integration, builds/stages the shared GUI, and compiles the CLI with version metadata. It can download existing locked dependencies. Do not add or update dependencies as an incidental part of a fix; discuss such changes separately with the maintainer.

Avoid \`make install\` or \`make hot-install\` just to compile a patch: these modify the installed application and coordinate a runtime restart. See [Building and releases](building-and-releases.md) for deployment and desktop requirements.

## Find the relevant code

| Area | Location | Guide |
|---|---|---|
| CLI and daemon commands | \`cmd/solomon/\` | [Startup and CLI](../architecture/startup-and-cli.md) |
| Agent turns and tools | \`internal/agent/\` | [Agent turn pipeline](../architecture/agent-turn-pipeline.md) |
| Providers and streaming | \`internal/llm/\` | [LLM layer](../architecture/llm-layer.md) |
| Daemon HTTP, SSE and PTYs | \`internal/server/\` | [Local server](../architecture/server.md) |
| Shared React frontend | \`gui/src/\` | [GUI side panels](gui-side-panels.md) |
| Native Wails client | \`gui/desktop/\` | [Building and releases](building-and-releases.md) |
| Documentation | \`docs/\` | [Documentation index](../README.md) |

Use the [package index](../architecture/package-index.md) for the complete Go package map and the [cookbook](cookbook.md) for feature-specific recipes.

## Local development

For frontend dependencies and a development daemon, from the repository root:

\`\`\`bash
make gui-deps
solomon server status
\`\`\`

If no daemon is running, start \`solomon server start dev /absolute/path/to/Solomon/gui\`. If one is running, the same explicit command switches its frontend at runtime while preserving chats and terminal processes. Missing frontend dependencies are installed automatically before activation. Open the URL printed by \`solomon server status\`. \`make desktop-dev\` connects Wails to the running development server.

For interface personalization from an installed binary, ask Solomon in chat to
customize its interface. The \`customizeUI\` tool prepares version-matched sources
under \`SOLOMON_HOME/customization/gui\`, installs dependencies, and enables hot
reload without restarting the daemon. The equivalent CLI command is
\`solomon server customize\`. Existing source edits are preserved. Node.js and npm
are prerequisites. Use \`solomon server start normal\` to restore the bundled UI;
the editable sources remain on disk.

For a production frontend check, run \`make gui-build\`; direct \`go build\` does not refresh staged frontend assets. Use \`make desktop-build\` when changing the native client.

## Checks before a pull request

After preparing the build assets with \`make build\`, run:

\`\`\`bash
go vet ./...
go test ./... -count=1
make check-docs
npm --prefix gui test
npm --prefix gui run build
git diff --check
\`\`\`

For Linux CI parity, also run \`CGO_ENABLED=1 go test ./... -count=1 -race\` with a working C compiler. If the Cursor sidecar changed, run \`make cursor-proxy-test\`. Browser/device suites have separate prerequisites; see [Testing](testing.md). Do not use live paid model calls as ordinary regression tests.

Place Go tests in top-level \`test/\`, GUI tests in \`gui/tests/\`, browser checks in \`gui/e2e/\`, and sidecar tests in \`integrations/cursor/test/\`. Prefer existing helpers, temporary directories and local HTTP fixtures. Keep files at or below 500 lines and split by responsibility when necessary.

## Documentation-only changes

\`\`\`bash
make check-docs
git diff --check
\`\`\`

The existing checker verifies local Markdown links, heading anchors and cited code paths; the package checker verifies coverage of Go packages in the index. Both already run in the release CI matrix. They do not verify remote URL availability or prove that prose matches runtime behavior. Review documented commands against source and preview Markdown manually, including fenced examples and tables. No new documentation framework is required.

## Pull request checklist

- Explain the problem, chosen scope and observable behavior in English.
- List checks actually run, their results, and any platform or environment limitations.
- Include regression coverage and relevant documentation links.
- Review the diff for unrelated changes, generated assets and sensitive data.
- Keep release/tag creation separate from ordinary contribution checks.

## See also

- [Testing](testing.md)
- [Building and releases](building-and-releases.md)
- [Troubleshooting](../user-guide/troubleshooting.md)
`})))()}var me;function he(){return(he=e((()=>{me="# Cookbook\n\nStep-by-step recipes for common changes. Each lists files, order, tests, and docs. Testing detail: [Testing](testing.md). Package context: [architecture portal](../architecture/README.md).\n\n## Add a slash command\n\n1. Implement handler in [`internal/agent/commands/`](../../internal/agent/commands/) (new file or existing).\n2. Register in [`builtin_slash.go`](../../internal/agent/commands/builtin_slash.go) (`Registry` entry with names + help text).\n3. Ensure [`help.go`](../../internal/agent/commands/help.go) lists it (sorted catalogue for `/help`).\n4. Wire callbacks on [`commands.Deps`](../../internal/agent/commands/deps.go) if the command needs runtime state — set in [`slash_deps.go`](../../internal/agent/runtime/slash_deps.go).\n5. Optional: first-arg completion in [`replcomplete/slash_args.go`](../../internal/agent/runtime/replcomplete/slash_args.go).\n6. Test: [`test/slash_dispatch_test.go`](../../test/slash_dispatch_test.go) using [`testDeps`](../../test/helpers_test.go).\n7. Docs: [Usage and commands](../user-guide/usage-and-commands.md) if user-facing.\n\n**Do not** parse slash lines outside [`slash/dispatch.go`](../../internal/agent/slash/dispatch.go).\n\n## Add a native tool (plan or build)\n\n1. Implement tool in [`internal/agent/tools/`](../../internal/agent/tools/) (handler func).\n2. Register OpenAI schema in [`params.go`](../../internal/agent/tools/params.go) for the right `Mode`(s).\n3. Route execution in [`exec.go`](../../internal/agent/tools/exec.go) (mode guards, `switch` on tool name).\n4. If the tool needs env/context, extend [`toolenv/env.go`](../../internal/agent/toolenv/env.go), wire fields in [`runtime/exec.go`](../../internal/agent/runtime/exec.go) `toolEnv()`, read from handler via `tools.Env` alias ([`tools/env.go`](../../internal/agent/tools/env.go)).\n5. Optional: plan/build dump strings in `dump_*.go` if the tool should appear in system prompt listings.\n6. Test: new or extended file in [`test/`](../../test/) with `t.TempDir()` for filesystem tools.\n7. Docs: [Native tools](../architecture/native-tools.md), [Plan vs build](../architecture/plan-vs-build.md) if mode-specific.\n\nMCP tools are separate — configure `mcp.json`, not this path ([MCP integration](../architecture/mcp-integration.md)).\n\n## Change the agent turn loop or legacy XML\n\n1. Stream loop: [`internal/agent/runtime/turns.go`](../../internal/agent/runtime/turns.go).\n2. Native vs legacy resolution: [`legacy.go`](../../internal/agent/runtime/legacy.go).\n3. Terminal tool lines / legacy stream writer: [`tool_print.go`](../../internal/agent/runtime/tool_print.go).\n4. XML parse/stream: [`internal/tooling/`](../../internal/tooling/).\n5. Test: [`legacy_runtime_test.go`](../../test/legacy_runtime_test.go), [`legacy_tools_test.go`](../../test/legacy_tools_test.go).\n6. Docs: [Agent turn pipeline](../architecture/agent-turn-pipeline.md).\n\nPreserve: fail-closed stream integrity ([`llm/stream/completion.go`](../../internal/llm/stream/completion.go)), SIGINT cancel via `WithCancelCause`.\n\n## Modify REPL input or tab completion\n\n1. Keys/buffer: [`repl/editor/read.go`](../../internal/agent/runtime/repl/editor/read.go).\n2. Redraw: [`repl/editor/refresh.go`](../../internal/agent/runtime/repl/editor/refresh.go).\n3. Loop dispatch: [`repl/loop.go`](../../internal/agent/runtime/repl/loop.go).\n4. Completion: [`replcomplete/`](../../internal/agent/runtime/replcomplete/) + wiring [`replcomplete_runtime.go`](../../internal/agent/runtime/replcomplete_runtime.go).\n5. Add test exports in [`editor/editorhistory.go`](../../internal/agent/runtime/repl/editor/editorhistory.go) if needed.\n6. Test: [`repl_editor_test.go`](../../test/repl_editor_test.go), [`repl_complete_*_test.go`](../../test/).\n7. Docs: [Runtime — REPL input](../architecture/runtime-repl.md).\n\n## Add a web search engine\n\n1. Implement [`search.Engine`](../../internal/search/engine.go) in new file under [`internal/search/`](../../internal/search/).\n2. Register in [`web_search.go`](../../internal/agent/tools/web_search.go) and config keys.\n3. Test: focused test with HTTP stub if the engine calls the network.\n4. Docs: [Configuration — web search](../user-guide/configuration.md), [Supporting packages](../architecture/supporting-packages.md).\n\n## Change deep research\n\n1. Job lifecycle and record snapshots: [`internal/research/job.go`](../../internal/research/job.go) and [`types.go`](../../internal/research/types.go).\n2. Engine rounds, extraction, and report rendering: [`internal/research/engine.go`](../../internal/research/engine.go) and [`html/`](../../internal/research/html/).\n3. Runtime/native/slash surfaces: [`researchmanager.go`](../../internal/agent/runtime/researchmanager.go), [`deep_research.go`](../../internal/agent/tools/deep_research.go), and [`research.go`](../../internal/agent/commands/research.go).\n4. Keep status reads independent from background mutations; test the runtime and web adapters through [`test/web_surfaces_test.go`](../../test/web_surfaces_test.go) and run the Linux `-race` command before committing.\n5. Docs: [Deep research](../architecture/research.md), [Usage — `/research`](../user-guide/usage-and-commands.md#research), [Configuration](../user-guide/configuration.md#deep-research), and [Data layout](../user-guide/data-layout.md#deep-research-files).\n\n## Add or change an LLM provider path\n\n1. Provider config: [`internal/config/`](../../internal/config/), wizard [`commands/connect/`](../../internal/agent/commands/connect/).\n2. Backend factory: [`internal/llm/factory.go`](../../internal/llm/factory.go).\n3. Protocol adapter: `openai_backend.go` or `anthropic_*.go`.\n4. OAuth (ChatGPT Sub): [`internal/auth/openai/codex/`](../../internal/auth/openai/codex/), [`providersetup/`](../../internal/providersetup/).\n5. Test: `httptest` — see [`api_resilience_*_test.go`](../../test/), [`provider_auth_test.go`](../../test/provider_auth_test.go).\n6. Docs: [Configuration](../user-guide/configuration.md), [LLM layer](../architecture/llm-layer.md).\n\n## Cursor sidecar / bridge change\n\n1. Go process/install: [`internal/integrations/cursor/`](../../internal/integrations/cursor/).\n2. Node proxy: [`integrations/cursor/src/`](../../integrations/cursor/src/) — especially [`legacy.ts`](../../integrations/cursor/src/legacy.ts), [`chat.ts`](../../integrations/cursor/src/chat.ts).\n3. Runtime hooks: [`cursor_sidecar.go`](../../internal/agent/runtime/cursor_sidecar.go), [`cursor_native_display.go`](../../internal/agent/runtime/cursor_native_display.go).\n4. Rebuild embed: `go run scripts/cursor_bundler.go build && bundle` (or `make build`).\n5. Test: Go [`stream_cursor_tool_test.go`](../../test/stream_cursor_tool_test.go); TS `make cursor-proxy-test`.\n6. Docs: [Cursor integration](../architecture/cursor-integration.md) — update tool bridge table if aliases change.\n\n## Docs change checklist\n\n1. Update the architecture or user article for the behavior change.\n2. Add or link tests in the article if non-obvious.\n3. Run `make check-docs` (markdown links, anchors, cited paths, package index).\n\nDesign rationale stays in **architecture** articles; there is no separate ADR folder.\n\n## See also\n\n- [Testing](testing.md)\n- [Building and releases](building-and-releases.md)\n- [Runtime hub](../architecture/runtime.md)\n"})))()}var ge;function _e(){return(_e=e((()=>{ge=`# GUI side panels

The desktop GUI has a project sidebar on the left and a file explorer on the
right. Both panels can be opened independently from their always-visible title
bar controls.

## Resizing

Each panel is resized from its inner edge and stores its preferred width in
browser local storage. The visible width is constrained by two rules:

1. It grows only as far as needed to show the longest currently visible row,
   including icons, indentation, padding, and a chat's relative-time label.
2. The welcome composer remains centered and has priority. A panel stops before
   its configured gap to the composer, even when a row would otherwise require
   more room.

The width calculation uses the rendered rows rather than string-length
estimates, so ellipsized labels can request the correct available width.

## Scroll fades

Both panels fade their scrollable lists at the top and bottom edges. Opacity
ramps with scroll position over a short distance so the fade appears only when
content is clipped in that direction.

## File explorer

The right panel lists directory entries one level at a time and expands folders
on demand. Expanded folders and scroll position are restored per project from
browser local storage.

A filter field above the file list matches entry names with a case-insensitive
substring. While filtering, only matching files and ancestor folders remain
visible; folders that contain loaded matches stay expanded so results stay
reachable. The filter only sees entries already loaded into the tree.

Selected filenames and folders use dedicated icons from \`gui/public/vscode-icons\`,
including Makefile, \`go.mod\` / \`go.sum\`, LICENSE variants, and the \`.git\`
folder.

## File explorer data

The editor stores its open tabs, drafts, expanded folders, and root collapse
state separately for each project. Each tab also restores its cursor, selection,
and scroll viewport when switching views or reopening the page. Enter keeps
the current indentation, and bracket/quote pairs close automatically without
a language server. Edits autosave after 500 ms of inactivity
and flush when the editor unmounts or the page is hidden. Writes to the same
file run in order, including across Editor / Agent navigation. Failed saves
retain a local draft; restored clean tabs read their current contents from disk.

The web development endpoint and the Wails desktop bridge both take a
registered project ID plus a relative directory path. They reject paths that
escape the registered project root.

## Chat navigation

Each project/chat has its own composer draft. Unsent text and terminal clips
are saved in browser local storage; attached images remain available while
navigating within the current page. A completed send clears only its original
draft, and leaves newer edits and other chats untouched. Chat reading positions
are retained in browser session storage, including whether the view was
following the latest message or scrolled up to read earlier content.
`})))()}var ve;function ye(){return(ye=e((()=>{ve=`# Diagnostic logging

Solomon writes operational diagnostics to the existing daily files under
\`~/.solomon/logs/\`. Entries use \`[DIAGNOSTIC]\` and include their severity in
\`severity\`, a precise timestamp, and the emitting \`source_pid\`. They respect the configured log level and do not create GUI
notifications. The existing seven-day retention remains in effect.

## Investigation fields

- HTTP failures include a generated \`request_id\`, method, registered route,
  operation, status, elapsed time, response size, and available error context.
  \`X-Solomon-Request-ID\` returns the same identifier to the client. Request
  query strings, headers, bodies, and response bodies are not recorded.
- Failed, canceled, timed-out, or slow subprocesses include their operation,
  executable name, PID, exit code, process state, duration, and context error.
  Arguments, shell scripts, environment variables, and command output are
  excluded. Successful subprocesses shorter than one second remain quiet.
- Git baseline subprocesses inherit the HTTP request identifier. This connects
  an editor request to a specific Git PID and distinguishes cancellation from
  the five-second baseline deadline. Files absent from the committed tree,
  repositories without commits, and ordinary non-repository probes are normal
  results. Canceled editor requests do not create error notifications; actual
  Git failures still retain process diagnostics.
- On Linux, signal exits also record available system memory, parent RSS and
  swap, and cumulative kernel and cgroup OOM counters when readable. Counters
  are evidence to correlate with the event; a nonzero historical counter alone
  does not establish the cause of a particular exit.
- Managed process shutdown paths record the PID and requested termination
  reason before signaling the process.
- HTTP server failures include the latest available profiler RSS and Go heap
  sample and the observed RSS peak. These are sampled values, not a heap dump
  captured at the instant of failure.
- Outbound HTTP diagnostics include method, host, status, duration, error type,
  cancellation, and route-change context. URLs, credentials, headers, bodies,
  and error messages that could embed a URL are excluded.
- Chat lifecycle, stream write failures, rejected chat cache entries,
  configuration persistence stages, ACP protocol/output failures, sidecar
  exits, and desktop proxy fallback have explicit diagnostic events.

## GUI and protocol coverage

The desktop and ACP entry points initialize persistent logging independently
of the interactive CLI. GUI runtime exceptions, unhandled promise rejections,
React root errors, and selected background failures send metadata to the local
daemon. The payload contains an error class, stage, asset basename and numeric
location, never an exception message or document content.

GUI delivery is limited to ten events per minute per client and twenty per
minute at the daemon. Payloads are limited to 1 KiB. Delivery uses a three-second
timeout and does not retry recursively. If the daemon is unavailable, the
browser console receives the same metadata. Expected aborts remain quiet.
Healthy HTTP polling remains quiet; mutations and requests taking at least one
second are logged. Diagnostic strings are bounded, made single-line, and
passed through credential and personal-data redaction.

Logging storage failures have a rate-limited stderr fallback, without calling
the logger recursively. This covers directory creation, opening and writing
the notification journal, and writing or rotating daily logs.

## Repository audit

Run \`go run ./scripts/logging\` from the repository. It scans owned Go,
TypeScript, JavaScript, Python, shell and PowerShell sources, including the CLI,
backend, desktop, GUI, integrations, TUI, prototype, site and build scripts.
Generated code, bundled assets, dependencies and tests are excluded. It reports
per-directory inventory and candidates involving subprocesses without local
logging, ignored results, or empty exception handlers.

The initial audit covered approximately 1,100 files. Candidates were reviewed
by their observation boundary: HTTP handlers, tool dispatch, provider retry
loops, persistence entry points, subprocess supervision, and standalone command
stderr. Pure transformations do not need their own logs when their callers
already record the failure. Hash writes, normal EOF, optional availability
probes, best-effort response-body closes, and cleanup after an already reported
failure intentionally remain quiet. Promise handlers that settle a queue after
the original caller receives its rejection are not independent error losses.

The inventory is heuristic and remains useful after this pass; a reported
candidate is not automatically a defect, and its absence does not prove that
every possible failure is observable. Diagnostic changes require a new build
and normal application restart to affect already running binaries.
`})))()}var be;function xe(){return(xe=e((()=>{be=`# Memory diagnostics

The daemon samples its Go heap and owned Linux processes every ten seconds. It
keeps the latest 60 samples in memory (about ten minutes) and an observed RSS peak
for the lifetime of the collector. \`GET /__solomon/memory\` returns this bounded
history through the existing daemon API. Nothing is persisted; external transmission occurs only through report submission.
Anonymous reports include the metrics as a JSON string in the \`memory\` field.
The complete serialized HTTP payload is limited to 48 KiB. Logs retain their
32 KiB raw allowance; the encoded memory string is limited to 16 KiB. Oldest
samples are removed as needed, preserving the observed peak and newest samples.
If JSON escaping and metadata overflow the total budget, the oldest log text is
trimmed on Unicode boundaries. Local diagnostics retain the full 60 samples.

The process groups are the daemon itself, desktop clients registered in this
Solomon home's lifecycle registry, and WebKit helpers descended from those
clients. Desktop registration must match the process creation identity and the
actual executable file; executable basenames are restricted to Solomon binaries.
Only processes belonging to the current OS user are measured. PID reuse, stale
registrations, and mismatched executables are rejected. The collector follows
WebKit and sandbox wrapper children, not arbitrary applications launched by the
desktop. It never selects all WebKit processes by name. Discovery is bounded to
256 processes and 16 descendant levels per scan.

This scope excludes external browsers, tool commands, provider CLIs, MCP servers,
Vite, and independent terminal clients. Only registered desktop clients are
included; an unregistered client is omitted rather than guessed. On non-Linux
systems the Go heap remains available and \`processMetricsAvailable\` is false.
Incomplete access to desktop helpers can undercount their usage. RSS is resident
memory, not virtual address space; summed RSS can count shared pages more than
once. Swap is reported separately. The peak is sampled, not an OS high-water mark.
This is footprint monitoring, not an allocation stack profiler or a heap dump.

The output schema contains only fixed group names, counts, byte values, GC
counts, and elapsed seconds. It contains no PIDs, process arguments, filesystem
paths, environment variables, user identifiers, chat content, or memory contents.

## Report budget

The approved serialized report budget is 48 KiB, including all fields and JSON
escaping. Memory metrics receive at most 16 KiB of encoded JSON string data.
Tests cover populated maximum counters, sample trimming, Unicode logs, and
escaping expansion. The remote receiver is outside this repository; its schema
and body limit have not been verified or changed. Local tests use a mock receiver
and never send diagnostic data to the production endpoint.

## Snapshot recursion fix

File change capture excludes every \`solomon-changes-*\` path component, including
explicit targets and resolved symlink aliases. Directory traversal prunes these
folders and Git discovery also filters them. Session loading removes contaminated
internal snapshot entries from ledgers and saved turn summaries, including branch
and archived messages, without deleting legitimate project changes. Existing
transcript files are not rewritten by inspection; the ordinary save lifecycle
persists the cleaned session when it next saves.

Sidebar listing streams only session metadata and message times, rather than
retaining complete transcripts and ledgers for every chat. A bounded metadata
cache is invalidated by file identity, size, or modification time. The first read still scans
the complete JSON file and may allocate individual large strings while skipping
values. Opening an old bloated transcript still needs its initial full decode;
this change does not perform an on-disk migration of the user's saved chats.
Subagent polling waits for each response and aborts requests on selection changes.
`})))()}var Se;function Ce(){return(Ce=e((()=>{Se=`# Memory measurements

Measured on 2026-10-15 with Node 20.19.2, Vite 8.1.5, Linux and 16 available
logical CPUs. Values describe these local runs, rather than memory limits.

The baseline already has selective dependency prebundling in \`vite.config.ts\`.
Each measurement uses a separate Vite process and an isolated headless browser.
Cold runs use a new temporary dependency cache; warm runs reuse that cache in a
new process. Browser JavaScript heap values come from \`Runtime.getHeapUsage\`;
they are not the total RAM used by Chrome. Server values are RSS from Node.

| Measurement | Before these changes | After |
| --- | ---: | ---: |
| Vite RSS, cold cache, home loaded | 831 MiB | 597 MiB |
| Vite RSS, cold cache, five languages loaded | 853 MiB | 632 MiB |
| Modules registered by Vite on home | 347 | 267 |
| Modules registered after a plain code fence | 589 | 267 |
| Browser JS heap added by a plain code fence | about 10 MiB | below 0.1 MiB |
| Engine requests caused by a plain code fence | 2 | 0 |

The cold-start reduction comes primarily from limiting Rolldown's Rayon worker
pool to two threads. The development daemon and \`npm run dev\` set this default
before loading the compiler. A nonempty \`RAYON_NUM_THREADS\` setting is preserved.
Production builds retain their normal parallelism.

Plain code fences and unknown file types no longer initialize Shiki or its
Oniguruma WASM engine. Real languages still initialize the engine when needed.
The editor keeps its default foreground color without allocating per-token
decorations for plain files. The embedded documentation is imported only when
the Docs section is opened.

Warm-cache RSS varied by tens of MiB between runs, including due to garbage
collection and retained native allocator memory. Do not infer a fixed percentage
reduction or an upper bound from one RSS sample. Loading real languages and
opening documentation will still consume additional memory.

Disabling development source maps or removing the inline WASM module from
prebundling did not produce a consistent overall saving in the trials and was
not retained. The backend remained around 70 MiB at rest; no forced garbage
collection or backend memory cap was introduced.

Relevant checks:

\`\`\`sh
go test ./test -run TestViteWorkerBudgetAndArgumentForwarding -count=1
cd gui
node --test e2e/syntaxMemory.test.mjs tests/settingsLocation.test.mjs
npm run build
SOLOMON_TEST_BINARY=/path/to/a/newly-built/solomon node --test e2e/mobile.test.mjs
\`\`\`

The syntax browser checks verify that plain text does not request an engine,
that LF/CRLF content and token offsets are preserved, that real grammars still
work, and that the embedded manual loads only after opening Docs.
`})))()}var we;function Te(){return(Te=e((()=>{we=`# Recent workspace and runtime improvements

This page summarizes the user-visible behavior introduced across the desktop GUI, server runtime, model management, integrations, and developer tooling.

## Chat and images

- The chat view is split into focused renderers for messages, tool activity, tool results, footers, subagent panels, and scrolling behavior.
- Composer image attachments are preserved when a message is sent and restored when a chat is reopened.
- Visible \`[img-N]\` references are rendered consistently in Markdown while code blocks, links, and malformed tags remain unchanged.
- The image lightbox supports drawing, shapes, text, erasing, moving, resizing, and cropping before an attachment is sent.
- Compact Go snippets returned by tools can be formatted by the server for display without changing invalid source.

## Active agents

The side panel includes an Active Agents view backed by the server's active-agent tree. Root chats and nested subagents are grouped by project, expose their current status, and can be opened from the tree. The view polls while open so completed and interrupted work is reflected without reloading the application.

## Integrated terminal

Terminal sessions are managed by the extracted integrated-shell component and persist per project. Selected terminal output can be captured as a clip and referenced from the composer. Clip references use the same safe Markdown decoration path as image references.

## Settings

Opening settings from the side panel navigates to \`/settings\`. Chat, Models, and Docs stay on that page. A direct visit or reload keeps the settings page open, and the browser back button returns toward home.

## Models and providers

- Model catalog loading is shared consistently across server and desktop clients.
- Providers can be connected from Settings and the catalog can be refreshed without replacing unrelated configuration changes.
- Current model and reasoning-effort updates use targeted configuration writes.
- Model visibility is stored independently in \`model-visibility.json\`; legacy \`hidden_models\` values are migrated on the first visibility update.
- Cursor flagship selection handles additional Grok version and reasoning-tier forms.

See [Configuration](../user-guide/configuration.md) for persistence details.

## ChatGPT Sub compatibility

Solomon resolves the stable \`@openai/codex\` client version from the npm registry, caches it under \`SOLOMON_HOME\`, and falls back safely when the registry is unavailable. Upstream Codex errors are decoded into actionable messages, including unsupported-model responses.

## Runtime reliability

- Stream completion preserves backend metadata and normalizes oversized inline reasoning whitespace.
- Automatic compaction can complete ephemerally without corrupting the turn loop.
- Recent chats use the last user-message time, keeping project ordering and statistics current.
- \`@\` expansion rejects binary files, and nested \`.gitignore\` matching handles path boundaries correctly.
- Server status reports the active GUI source in development mode and clears stale runtime state when the recorded process is unhealthy.

See [Server architecture](../architecture/server.md) and [Usage and commands](../user-guide/usage-and-commands.md) for operational details.

## Validation

Run the repository-wide suite with:

    make test
    make check-docs

The suite builds and tests the Cursor integration, runs all Go tests, and validates documentation links and package indexes.
`})))()}var Ee;function De(){return(De=e((()=>{Ee="# Testing\n\nHow Solomon tests are organized, which style to use, and shared helpers. Commands and CI: [Building and releases](building-and-releases.md).\n\n## Layout\n\n| Rule | Detail |\n|------|--------|\n| Location | All Go tests in top-level [`test/`](../../test/), package name `test` |\n| Colocation | Do **not** add `*_test.go` next to `internal/` sources |\n| Enforcement | [`test/test_layout_test.go`](../../test/test_layout_test.go) checks Go's `go list -test ./...` metadata and fails when Go detects tests outside `test/` |\n| Init | [`test/init_test.go`](../../test/init_test.go) — `TestMain` sets logging for the suite |\n| CI | `go vet ./...`, documentation/package checks, and tests; Linux runs `CGO_ENABLED=1 go test ./... -count=1 -race -timeout 20m`, while macOS/Windows run `go test ./... -count=1` ([`release.yml`](../../.github/workflows/release.yml)) |\n\nRun everything:\n\n```bash\ngo test ./... -count=1\nCGO_ENABLED=1 go test ./... -count=1 -race -timeout 20m  # Linux CI parity\n```\n\nFocused:\n\n```bash\ngo test ./test -run TestSlashDispatch -count=1\ngo test ./test -run TestLegacy -count=1\ngo test ./test -run TestRepl -count=1\n```\n\nThe Linux race suite uses a 20-minute package timeout because the shared `test/` package includes integration tests that compile and run sandbox scripts. The race detector and all assertions remain enabled.\n\n## Test pyramid (Solomon)\n\n| Level | Use when | Typical setup |\n|-------|----------|---------------|\n| **Pure unit** | Parsers, labels, glob, legacy XML, atmention scoring | Call `internal/` directly; no disk/network |\n| **Component** | Slash handlers, editor keys, completion | [`testDeps`](../../test/helpers_test.go), [`*ForTest`](../../internal/agent/runtime/repl/editor/editorhistory.go) |\n| **HTTP stub** | LLM resilience, Anthropic/OpenAI streams, Codex request shape | [`httptest.Server`](../../test/api_resilience_anthropic_test.go), mock OpenAI client |\n| **Filesystem** | `editFile`, skills registry, chatstore paths | [`t.TempDir()`](../../test/edit_file_test.go), temp project root |\n| **Minimal runtime** | Turn resolution, legacy force, tool routing | `&agentruntime.Runtime{...}` with fields set — no full REPL ([`legacy_runtime_test.go`](../../test/legacy_runtime_test.go)) |\n\nThere is **no** project-wide mock framework. Prefer real temp dirs and small structs over heavy interfaces.\n\n## When to mock vs integrate\n\n### Prefer real / local\n\n- File tools (`readFile`, `editFile`, `find`) — real files under `t.TempDir()`\n- Slash dispatch — real handler funcs via `testDeps`, capture `bytes.Buffer` on `Out`\n- REPL editor — `NewMultilineEditorForTest` with real completion env where needed\n- Checkpoint staging — temp session dirs ([`checkpoint_staging_test.go`](../../test/checkpoint_staging_test.go))\n- Config load/save — temp `~/.solomon` home when tests override paths\n\n### Prefer stub / fake\n\n- **LLM HTTP** — `httptest` servers; never call live provider APIs in CI\n- **Provider client in slash tests** — dummy base URL in `testDeps` (`http://127.0.0.1:9`)\n- **`SaveCfg` / MCP connect** — no-op callbacks in `testDeps` unless the test targets persistence\n- **Cursor sidecar process** — test Go install paths and stream bridge without starting Node when possible ([`cursor_paths_test.go`](../../test/cursor_paths_test.go))\n\n### Avoid\n\n- Asserting exact ANSI escape sequences — test classification, substrings, or plain `termcolor` helpers\n- Network to GitHub/releases in unit tests (updater tests stub HTTP)\n- Full interactive REPL driving a real TTY\n\n## Shared helpers\n\n| Helper | File | Purpose |\n|--------|------|---------|\n| `testDeps(sess)` | [`helpers_test.go`](../../test/helpers_test.go) | Minimal [`commands.Deps`](../../internal/agent/commands/deps.go) for slash tests |\n| `NewMultilineEditorForTest` | [`editor/editorhistory.go`](../../internal/agent/runtime/repl/editor/editorhistory.go) | Editor buffer, keys, completion without a terminal |\n| `NewInputHistoryForTest` | same | Input/shell history |\n| `ReplCompleteResetGoCacheForTest` | [`replcomplete/go.go`](../../internal/agent/runtime/replcomplete/go.go) | Reset `go` subcommand cache between tests |\n| `testToolOutputService` | [`tooloutput_test.go`](../../test/tooloutput_test.go) | Tool spill limits |\n\nWhen REPL behavior needs new assertions, add **`ForTest` exports** in `editor/editorhistory.go` rather than exporting production APIs.\n\n## Conventions\n\n- **Naming:** `TestArea_behavior` or `TestFunction_scenario` — match the file you extend (`TestSlashDispatch_*`, `TestResolveTurnInvocations_*`)\n- **Regression:** bug fix should include a test that fails without the fix\n- **Table-driven:** use when the file already does; not mandatory everywhere\n- **Parallel:** rare; default sequential is fine\n- **Cursor bundle:** `make test` / CI run `cursor_bundler` before tests ([`Makefile`](../../Makefile))\n\n## Mobile browser checks\n\nAfter `make gui-deps`, run:\n\n```bash\nnpm --prefix gui test\nSOLOMON_TEST_BINARY=\"$(command -v solomon)\" npm --prefix gui run test:mobile\n```\n\nThe mobile suite uses `playwright-core` with an installed Chromium browser.\nSet `SOLOMON_TEST_BROWSER` to the browser executable when it is outside the\nusual Linux paths. It starts its own daemon and Vite instance with a temporary\nSolomon home, workspace and dependency cache; it does not restart the user's\nrunning daemon. Model catalog and chat replies are fixtures, so the suite does\nnot make paid inference requests. File saving and terminal PTYs use real APIs.\n\nBy default it serves the source frontend in development mode. To check a binary\ncontaining the compiled frontend, set `SOLOMON_TEST_MODE=normal` and point\n`SOLOMON_TEST_BINARY` at that binary after `make gui-build` and a Go build.\n\nThe suite covers phone portrait/landscape sizes, touch navigation, model menus,\nphoto attachments, IME confirmation, keyboard resizing without losing drafts,\nSSE replies, file saving, terminal WebSockets and desktop navigation. When a LAN\ninterface is available, it also verifies API/WebSocket access from that host and\nclipboard copying over HTTP. Device emulation does not replace testing Safari\nand Android browsers on physical phones.\n\n## Coverage map\n\n| Area | Test files | Architecture / debug |\n|------|------------|----------------------|\n| Slash | `slash_dispatch_test.go` | [Skills and slash](../architecture/skills-and-slash.md) |\n| Legacy XML | `legacy_tools_test.go`, `legacy_runtime_test.go` | [Agent turn pipeline](../architecture/agent-turn-pipeline.md) |\n| REPL / completion | `repl_editor_test.go`, `repl_complete_*.go`, `repl_highlight_test.go` | [Runtime — REPL](../architecture/runtime-repl.md) |\n| Checkpoints | `checkpoint_truncate_test.go`, `checkpoint_staging_test.go` | [Checkpoints](../architecture/checkpoints.md) |\n| LLM / stream | `stream_integrity_test.go`, `api_resilience_*.go`, `anthropic_*.go` | [LLM layer](../architecture/llm-layer.md) |\n| Tools | `edit_file_test.go`, `find_test.go`, `read_file_pagination_test.go` | [Native tools](../architecture/native-tools.md) |\n| Tool output | `tooloutput_test.go`, `tool_output_integration_test.go` | [Supporting packages](../architecture/supporting-packages.md) |\n| Skills | `skills_test.go`, `skills_search_test.go` | [Skills and slash](../architecture/skills-and-slash.md) |\n| MCP | `mcp_config_test.go`, `mcp_adapter_test.go` | [MCP integration](../architecture/mcp-integration.md) |\n| Deep research / web surfaces | `web_surfaces_test.go`, `research_store_test.go` | [Deep research](../architecture/research.md) |\n| Auth / Codex | `provider_auth_test.go`, `codex_*_test.go` | [LLM layer — ChatGPT Sub](../architecture/llm-layer.md) |\n| CI events | `cievents_test.go` | [Runtime orchestration](../architecture/runtime-orchestration.md) |\n| Cursor | `cursor_paths_test.go`, `stream_cursor_tool_test.go`, `cursor_native_display_test.go` | [Cursor integration](../architecture/cursor-integration.md) |\n| Local server | `server_runtime_test.go`, `desktop_config_test.go` | [Local server](../architecture/server.md) |\n| Updater | `updater_test.go`, `commands_update_test.go` | [Supporting packages](../architecture/supporting-packages.md) |\n\n## Runtime-specific notes\n\nWhen testing turn/cancel behavior:\n\n- User stop uses `context.WithCancelCause` and `errUserStopGeneration` ([`turns.go`](../../internal/agent/runtime/turns.go)) — assert on `errors.Is(context.Cause(ctx), ...)` if you add cancel tests\n- Stream integrity rejection must **not** persist partial assistant content ([`stream_integrity_test.go`](../../test/stream_integrity_test.go))\n- Session mutation should go through runtime helpers / `mutateSession`, not raw races on `Session` in production code\n- Research status may be polled while its background engine is running; `JobRecord` values must be updated and returned as independent snapshots. Keep the regression covered by `TestDeepResearchRuntimeUsesInternalWebAdapters` and run it under `-race`.\n\n## Node sidecar tests\n\nTypeScript unit tests live under [`integrations/cursor/test/`](../../integrations/cursor/test/). Run:\n\n```bash\nmake cursor-proxy-test\n```\n\nGo tests cover the bridge and install paths; full Cursor SDK runs are not required in CI for most Go changes.\n\n## See also\n\n- [Cookbook](cookbook.md) — what to test when adding features\n- [Building and releases](building-and-releases.md)\n- [Runtime hub — Debug playbook](../architecture/runtime.md#debug-playbook)\n"})))()}var Oe;function ke(){return(ke=e((()=>{Oe=`# Upgrade verification

Audit performed on 2026-10-24 with Go 1.27.3. All runtime tests use temporary
installations, isolated \`SOLOMON_HOME\` directories and fixture release servers.
The installed application and its active daemon were not updated or restarted.

## Entry points and recovery

- **App update:** \`test/update_api_test.go\` exercises release discovery,
  download, explicit restart, duplicate actions, checksum/download failures,
  coordinator failure, retries and origin validation. \`gui/e2e/updateButton.test.mjs\`
  exercises the real React hook and button in Chromium, including progress,
  panel remounts, double clicks, retries and daemon disconnection/reconnection.
- **CLI and TUI:** command tests cover \`solomon upgrade\`, \`/upgrade\`, \`/update\`
  and \`/autoupdate\`. \`test/tui_upgrade_integration_unix_test.go\` runs actual
  fixture binaries, a daemon and a PTY. It verifies that explicit upgrade and
  startup autoupdate preserve the terminal identity and active chat.
- **Older coordinator:** the PTY fixture also simulates the older CLI-only
  replacement path. The new CLI repairs a stale desktop before starting its
  daemon. This checks protocol compatibility with that handoff, rather than
  claiming that every historical published binary was executed.
- **Split release transaction:** CLI and desktop are downloaded and checksummed
  before shutdown. Both executables and the desktop version marker participate
  in rollback. Tests cover unavailable network, invalid CLI/desktop checksum,
  missing desktop asset, cancellation, registration failure and startup failure.
  A release update also passes with an empty \`PATH\`, demonstrating that it needs
  no Go toolchain.
- **Standalone:** tests cover release asset inference, explicit layout selection,
  registered process discovery and desktop restart arguments. A saved layout
  survives modern and legacy TOML configuration round trips. Layout changes
  dispatch the common coordinator rather than replacing live files directly.
- **Source/hot install:** tests cover preparation before shutdown, Windows dev
  dependency locks, concurrent update rejection, cancellation, client restart
  and rollback. Rollback includes the standalone companion executable. Built
  desktop installation restores its previous files if registration fails.
- **Install scripts:** Unix fixtures cover older/current/forced Go toolchains,
  installation failures, checksums, cleanup, profiles and dependency setup.
  PowerShell fixtures run in a temporary portable PowerShell installation and
  check parsing, environment restoration and installer failure handling. Local
  Go detection disables automatic toolchain selection only for the probe.

## Verification and limits

The complete Go run passes 1,072 top-level tests and 347 subtests, with 12
platform-dependent tests skipped. Final focused regression runs also pass,
including built-desktop registration rollback. All 123 GUI unit tests and both
Chromium update interaction tests pass. The portable PowerShell subset passes
33 tests/subtests, skipping three tests that require Windows itself.

CLI and native desktop builds, \`go vet\`, module verification, documentation
checks, \`actionlint\`, GUI production build and the GUI unit tests pass on Linux.
Windows amd64 and macOS arm64 test executables cross-compile. The app upgrade
browser tests are also registered as \`npm run test:update\` and run on the Linux
release CI job.

The complete Go suite is run excluding only
\`TestGoTestsLiveInTopLevelTestDirectory\`: an unrelated, uncommitted test under an
internal package violates that repository layout rule. That local file is
preserved. Platform-specific tests still skip when their required
native operating system is unavailable.

Windows file locking, COM shortcuts, WebView2 and macOS LaunchServices/native
window behavior require native runner execution. Cross-compilation and portable
PowerShell do not certify those OS integrations. Likewise, OS application-menu
behavior after a live split/standalone conversion needs native validation.
The existing release CI matrix runs Go tests on Linux, Windows and macOS; it has
not been triggered remotely as part of this local audit. No claim of zero
possible failures under all networks, disk conditions or historical releases is
made. \`govulncheck\` reports no vulnerabilities with Go 1.27.3.
`})))()}var Ae;function je(){return(je=e((()=>{Ae="# Documentation publishing: GitHub Wiki and Pages\n\nThe source of truth is `docs/`. The [Wiki workflow](../../.github/workflows/wiki.yml) validates pull requests and publishes changes on `main`. Generator, test and workflow changes also trigger it. Manual dispatch supports retries.\n\nThe [Pages workflow](../../.github/workflows/pages.yml) independently builds the website and a responsive, JavaScript-free Wiki from the same source. Neither workflow waits for or calls the other; Pages does not require `WIKI_TOKEN`.\n\n## GitHub Wiki initial setup\n\n1. Enable Wiki in repository settings and create its first page through GitHub. Enabling Wiki alone does not initialize its separate Git repository.\n2. Add an Actions repository secret named `WIKI_TOKEN`. Its owner must have repository write access; a classic PAT needs `public_repo` for a public repository or `repo` for a private one. Authorize organization SSO if required.\n3. Run **Actions → Wiki → Run workflow** on `main`.\n\nThe default Actions token is not used to push to the separate wiki repository. Never put tokens in source or clone URLs. PR validation does not use the publishing secret. Missing credentials or an uninitialized wiki produce explicit errors.\n\n## GitHub Wiki mapping and ownership\n\nEvery file under `docs/` is mirrored, including assets and supporting files. Article content is preserved except for navigation links required by GitHub Wiki.\n\n- `README.md` becomes `Home.md`.\n- Other Markdown paths are joined with `--`: `user-guide/installation.md` becomes `user-guide--installation.md`. Portal indexes remain distinct.\n- Non-Markdown files retain their relative paths and bytes.\n- Relative article links become wiki links; anchors are retained. Source links outside `docs/` point to the published source commit. Remote links and fenced examples stay unchanged.\n\nThis is a one-to-one content mirror, not a byte-identical folder layout. Deletions and renames remove obsolete pages. **Wiki-only files are removed during synchronization**; edit `docs/` rather than the published mirror. Git metadata and history are preserved; publication never force-pushes.\n\n## Pages rendering and CI\n\n`scripts/build_site/` invokes the local Go renderer in `scripts/site/`. It uses Goldmark with GitHub Flavored Markdown (GFM), an existing dependency pinned in `go.mod`; no new dependencies are needed.\n\n- At every directory level, `README.md` becomes `index.html`; other `.md` files become `.html`, preserving directories under `/wiki/`.\n- All non-Markdown assets and supporting files are copied with their relative paths and bytes unchanged.\n- Relative article and asset links are rewritten for the generated layout, preserving queries and anchors. Links outside `docs/` point to GitHub source at the supplied commit revision. Remote links and fenced examples remain unchanged.\n- Mermaid fences remain readable code only: no diagram JavaScript is loaded. Navigation and article layouts are responsive and work without JavaScript.\n\nPages validates pushes to `main` and pull requests touching `docs/**`, `site/**`, `scripts/build_site/**`, `scripts/site/**`, `test/site_test.go`, `go.mod`, `go.sum`, or its workflow; manual dispatch is also available. The build job has read-only repository permissions, uses checkout with `persist-credentials: false`, and needs no publishing secrets. Only the separate deploy job on `main` receives `pages: write` and `id-token: write`.\n\nCI uses `actions/setup-go` with `go-version-file: go.mod` and explicitly runs `go mod download github.com/yuin/goldmark golang.org/x/net` before testing or building, so a cold module cache works. This provisions the existing pinned renderer and test parser dependencies. The Go builder forces `GOPROXY=off GOTOOLCHAIN=local GOSUMDB=off` and invokes Go with `-mod=readonly`, preventing autonomous module or toolchain downloads during rendering.\n\n## Local checks\n\n```bash\ngo test -mod=readonly ./test/wiki_test.go\ngo run -mod=readonly ./scripts/wiki --output /tmp/solomon-wiki-preview --repository SAPPHIR3-ROS3/Solomon --revision main\ngo mod download github.com/yuin/goldmark golang.org/x/net\nGOPROXY=off GOTOOLCHAIN=local GOSUMDB=off go test -mod=readonly ./test/site_test.go\nGOPROXY=off GOTOOLCHAIN=local GOSUMDB=off go run -mod=readonly ./scripts/build_site --output /tmp/solomon-pages-preview\nmake check-docs\n```\n\nThe output directory is disposable: existing files are removed. Never choose an unrelated directory. The generator rejects overlapping source/output directories and colliding page names before cleanup. The GitHub Wiki generator uses only the Go standard library; Pages additionally requires a compatible local Go toolchain and the pinned Goldmark dependency already cached. Pages regenerates its disposable `wiki/` output, removing stale pages and assets.\n\n## See also\n\n- [Contributing](contributing.md)\n- [Documentation index](../README.md)\n"})))()}var Me;function Ne(){return(Ne=e((()=>{Me='# Feature catalog\n\nSolomon features listed by **fame**: how often the same capability appears across terminal coding agents (Claude Code, OpenAI Codex, OpenCode, OpenClaw, Pi, Hermes-style agents, Cursor CLI, and similar). Higher rank means more agents ship something comparable. Ties break **alphabetically** by title.\n\nEach entry is a short title plus a brief description. Items marked **(in the future)** are tracked in [`TODO.md`](../TODO.md) but not fully delivered yet. Implemented behavior links to the wiki where it exists. Code map: [Package index](architecture/package-index.md) · change recipes: [Cookbook](development/cookbook.md).\n\nCapabilities that are rare or combined in ways other terminal agents do not match are listed separately under [Solomon-only and distinctive features](#solomon-only-and-distinctive-features).\n\n---\n\n## Features\n\n### Edit file in the workspace\n\nSolomon exposes an `editFile` native tool in build mode that applies search-and-replace patches to project files, creates or overwrites files when `oldString` is empty, deletes files when `delete` is true, and renames or moves files via `renameTo` (same tool, with `path` and `intent`). Optional `intent` metadata is echoed in the REPL. Mutations are recorded for checkpoint file restore on `/goto`. The same capability is the default way Claude Code, Codex, and OpenCode modify source trees, usually under names like `Edit` or `write`; delete and rename are often separate tools elsewhere. Solomon validates paths relative to the project root but does not yet enforce a strict workspace jail; see [Security (in the future)](#security-sandbox-and-path-policy-in-the-future). Details: [Native tools — `editFile`](architecture/native-tools.md#editfile-semantics-build), [Plan vs build](architecture/plan-vs-build.md).\n\n### MCP server integration\n\nOptional MCP clients are configured in `~/.solomon/mcp.json` and wired at runtime so remote tools appear in Solomon\'s deferred tool catalog. Claude Code, Codex, OpenCode, and OpenClaw treat MCP as the standard extension plane for databases, GitHub, browsers, and custom servers. Use `/mcp` in the REPL to inspect configured servers (URLs redacted). Background connect status is written to the log file, not the REPL transcript. Architecture: [MCP integration](architecture/mcp-integration.md).\n\n### Model and provider selection\n\nSwitch models and backends with `/models`, add providers with `/connect`, or rerun setup via `/onboard` and first-run wizard. `/connect` supports **ChatGPT Sub**, **Claude Sub**, and **Cursor Sub** (browser sign-in), OpenAI-compatible API keys, Anthropic API keys, and Cursor API. Cursor Sub uses the subscription\'s direct Agent endpoint and supports streaming, images, and Solomon tool calls without the Cursor app or CLI. Every major terminal agent exposes equivalent controls (`/model`, provider pickers, or config files). Solomon stores providers in `config.toml` with OpenAI-compatible or native Anthropic Messages API modes. See [Configuration](user-guide/configuration.md).\n\n`/models` discovers model ids from each configured provider instead of relying on a single static catalog. The picker shows the current model, recent models, and provider names; selecting a provider loads or refreshes that provider’s live catalog. Large catalogs are paginated with `>`, and a model can also be selected by pasting its exact id. A failure to list one provider is reported without hiding successful catalogs from the others; when no provider returns models, the command reports the listing error.\n\n### Read project files\n\nThe `readFile` tool returns file contents (with line ranges) from the resolved project tree. Read-before-edit is a shared convention across Claude Code, Codex, OpenCode, and Hermes-style harnesses. Plan mode restricts writes but still allows reads for research. Reading a path under the repo can activate subdirectory `AGENTS.md` instruction files. Implementation: [Native tools](architecture/native-tools.md).\n\n### Search project files (find)\n\nThe `find` tool lists paths by glob (`files=true`, sorted by mtime) or searches file contents with a Go regexp (`files=false`), with optional path scope, `.gitignore` respect, context lines, output modes, and timeouts. Claude Code and Codex expose the same capability as separate Grep/Glob tools; Solomon combines both in one native tool. The Cursor sidecar maps `Grep`, `Glob`, and `SemanticSearch` to `find` (semantic search is regexp fallback today — see [Semantic code search (in the future)](#semantic-code-search-in-the-future)). Details: [Native tools — `find`](architecture/native-tools.md#find-semantics-build), [Cursor integration — tool bridge](architecture/cursor-integration.md#tool-name-bridge).\n\n### Run shell commands\n\nThe `shell` tool executes real commands in the project working directory, with optional timeouts and `intent` metadata for display. Terminal agents universally rely on shell access for builds, tests, and git. Solomon also supports `!command` and shell-first REPL lines via `/terminal`. See [Usage and commands](user-guide/usage-and-commands.md) and [Runtime — REPL](architecture/runtime-repl.md).\n\n### AGENTS.md and repository instructions\n\nSolomon loads `AGENTS.md` (and `CLAUDE.md` / `GEMINI.md` fallbacks) from the global home dir and from the repository, including subdirectory files after tools touch paths under them. `/instructions` prints the global instruction block currently merged into the system prompt. Codex, Cursor, Claude Code, and OpenCode follow the same cross-tool convention for persistent project context. Custom slash rules are separate; see [Project instructions](user-guide/project-instructions.md).\n\n### Bring your own API endpoint\n\nOne binary talks to any HTTPS **OpenAI Chat Completions-compatible** `base_url` with your API key, or to Anthropic’s Messages API when `api_protocol = anthropic`. Local-first agents (Aider-style tools, OpenCode, Solomon) emphasize BYO keys; subscription CLIs often hide the endpoint but still sit on the same pattern. Configure via TOML or `/connect`. See [Configuration — LLM providers](user-guide/configuration.md#llm-providers).\n\n### Web search\n\nThe `webSearch` tool queries configured engines (DuckDuckGo remains the compatibility default; SearxNG, Google PSE, Brave, Bing, or the internal Exa/Parallel MCP router with native CloakBrowser fallback are available) so the model can fetch fresh web context. Codex, Claude Code, and OpenCode ship first-party or MCP-backed search. Engine keys in [Configuration](user-guide/configuration.md#web-search-websearch); smoke-test in the REPL with `/testweb`.\n\n### Fetch URL content\n\n`fetchWeb` retrieves a URL and returns markdown-friendly content for the model (HTML conversion, fenced snippets). With `web_search_engine = "internal"`, it uses Exa/Parallel MCP extraction and falls back to an isolated native CloakBrowser tab; otherwise it uses the legacy HTTP fetcher. Web fetch complements search and appears in multiple agent stacks under similar names. Chat exposes it natively; agent mode runs it through the deferred `orchestrate` path. See [Native tools](architecture/native-tools.md).\n\n### Deep research\n\n`deepResearch` starts an asynchronous, project-scoped investigation that combines iterative search, page extraction, evidence quality checks, LLM synthesis, and a persisted HTML report with a TL;DR. `researchStatus` reports progress by job id. Chat exposes both as native tools; agent mode discovers the deferred versions through `searchTools` and runs them through `orchestrate`; the terminal also provides `/research` for listing, status, cancellation, deletion, and resume. The GUI\'s Deep research panel lists project jobs and opens their reports. See [Deep research](architecture/research.md).\n\n### Embedded documentation search\n\nThe `docsRetrieval` build tool and `/docs <query>` slash command search the embedded Solomon docs corpus (BM25 snippets or full articles by path). The visible chat line stays `/docs …` while the expanded article text goes to the API. Thresholds: `doc_search_min_normalized_score` and `doc_search_full_article_score` in [Configuration](user-guide/configuration.md). See [Native tools — `docsRetrieval`](architecture/native-tools.md).\n\n### Headless one-shot execution\n\nRun `solomon exec <prompt>` or `solomon temp exec <prompt>` without entering the REPL, with shell-style tokenization for the prompt. Claude Code (`-p`), Codex (`exec`), and OpenCode support non-interactive runs for scripts and automation. Entry: [`cmd/solomon/exec.go`](../cmd/solomon/exec.go), [Startup and CLI](architecture/startup-and-cli.md).\n\n### Local server (`solomon server`) **(implemented)**\n\n`solomon server` runs a detached local service for the web GUI and future local APIs (`start`/`status`/`stop`/`restart`/`logs`). It advertises its loopback, local-network and Tailscale URLs. See [Local server](architecture/server.md), [Usage — Local server](user-guide/usage-and-commands.md).\n\n### Interactive terminal REPL\n\nDefault `solomon` starts an interactive REPL with a raw-mode multiline editor, checkpoint-aware prompts, slash commands, and streaming assistant output. This is the core UX shared with Codex, Claude Code, and OpenCode TUIs. REPL behavior: [Runtime — REPL](architecture/runtime-repl.md).\n\n### Multiline REPL input\n\nPaste and author multi-line prompts without premature send. Solomon owns the REPL input buffer in raw mode, supports vertical cursor movement within the draft, bracketed paste, and enters history only from the first/last line. Modified Enter (Alt+Enter / Ctrl+Enter) inserts newlines when the terminal sends a distinguishable sequence. Details: [Terminal setup — Multiline input](user-guide/terminal-setup.md#multiline-input-interactive-repl).\n\n### In-REPL one-shot prompt\n\n`/exec <prompt>` or `/exec "prompt with spaces"` sends one user message and runs a full agent turn without leaving the REPL — the REPL counterpart to headless `solomon exec`. Useful when you want a single automated turn while keeping session context and checkpoint tags.\n\n### Streaming side questions\n\nDuring an assistant stream, press `/` to open `/btw ` and ask a temporary side question without stopping or saving the main turn. Solomon buffers main output, answers the side question with a no-tools prompt, waits briefly after the side answer finishes, then dumps buffered output and resumes live streaming. The `/btw` exchange is not saved in transcripts. See [Usage and commands — `/btw` side questions](user-guide/usage-and-commands.md#btw-side-questions).\n\n### Agent vs chat mode\n\n**Agent** (default) uses `searchTools`, `orchestrate`, and deferred filesystem/shell tools. **Chat** exposes web, deep-research, and docs tools natively. Planning tools appear natively when `PlanningActive`. See [Plan vs build](architecture/plan-vs-build.md).\n\n### Project-scoped sessions and data\n\nThe canonical workspace root yields a stable 64-char project id; chats, plans, skills, and logs live under `~/.solomon/projects/<id>/`. Multi-root awareness is standard for repo-local agents so state does not leak between trees. Layout: [Data layout](user-guide/data-layout.md), [Sessions and storage](architecture/sessions-and-storage.md).\n\n### Resume and manage chat sessions\n\n`/new`, `/resume`, and `/resume last|<id|title>` switch persisted transcripts on disk. Codex `resume` and Claude’s session history pursue the same “continue yesterday’s thread” goal. Ephemeral mode is separate; see [Ephemeral sessions](#ephemeral-sessions). Commands: [Usage and commands](user-guide/usage-and-commands.md).\n\n### Export chat to markdown\n\n`/export current | /export last | /export <id|title>` writes a readable markdown transcript under `~/.solomon/exported/{date}/` (or `[export].path` in config). Useful for archiving, sharing, or saving ephemeral `/temp` sessions outside the JSON chat store. Re-exports on the same day suffix `-1`, `-2`, …; `/export last` refuses when that chat was already exported today. See [Usage and commands — `/export`](user-guide/usage-and-commands.md#export-chat-transcript).\n\n### Subagent delegation\n\nThe `subagent` tool spawns a nested agent turn with its own system prompt file and task string, subject to `subagent_timeout_minutes` (REPL: `/timeout`). Role scores are assigned manually in `[[roles.subagent]]`; automatic benchmark refresh and score fill are temporarily disabled. It is a **native** tool in **agent** mode and legacy **build** mode only — not in the deferred `searchTools` catalog, not callable from orchestrate WASM scripts. Runs can be synchronous or background (`run_in_background: true`); background runs are persisted and can be managed with `/agents stop|cancel|resume`. `interrupt: true` cancels an active resumed run before applying a new task. `reasoningEffort` (or `subagent_reasoning_effort`) controls the nested request independently of the main chat. Claude Code, Codex, and Cursor Task-style flows parallelize work similarly.\n\nOptional **`[[roles.subagent]]`** entries in `config.toml` define an economical model pool: the primary agent calls **`listSubAgents`** to inspect `description` and the scores assigned by the user, then passes **`roleProvider`** and **`roleModel`** to **`subagent`**. Omit both role fields to keep the session model. Rows are validated against live provider model lists on config load/save (network required when roles are configured). Config: [Configuration — subagent roles](user-guide/configuration.md#subagent-roles).\n\nSubagent transcripts are persisted under the project’s `SubchatsDir` with stable IDs, messages, parent linkage, status, role selection, and reasoning effort. Background runs stay registered while active; `/agents stop` and `/agents cancel` interrupt the live context and write `paused` or `cancelled`. `/agents resume`, or the native tool with `resume`, continues the stored transcript. See [Subagent persistence and lifecycle](architecture/sessions-and-storage.md#subagent-persistence-and-lifecycle) and [Usage and commands — `/agents`](user-guide/usage-and-commands.md#agents--global-active-agent-tree).\n\n### Agent skills\n\nInstall skills with `/add` (skills.sh URL, `npx skills add …`, or local `SKILL.md`) into `global` (default), `project`, or `local` scope; list with `/skills`, load via `loadSkill` / `searchSkill` tools or dynamic `/skill` slashes. Cursor Skills and Claude Code skills directories follow the same “packaged expertise” idea. Forced invocation: `/skill:<name> [request]`. See [Installing skills](user-guide/usage-and-commands.md#installing-skills) and [Skills and slash](architecture/skills-and-slash.md).\n\n### Context compaction and summarization\n\n`/summarize` and `/compact` rewrite long chats into a summary plus the last eight messages; `/threshold` configures automatic compaction when prompt tokens exceed a limit. Claude `/compact` and Codex long-thread hygiene target the same context-window pressure. Pipeline: [Agent turn pipeline](architecture/agent-turn-pipeline.md).\n\n### Custom rules (global and project)\n\n`/add rule`, `/add projectrule`, `/rules`, and `/remove` maintain numbered one-liners injected into the system prompt separately from `AGENTS.md`. The split between “short habits” and architecture docs matches how Claude Code rules and OpenCode project context are often kept separate from long instruction files. See [Project instructions](user-guide/project-instructions.md).\n\n### Machine-readable CI output\n\n`solomon exec --json` emits one JSON report; `--jsonl` streams events for pipelines, with documented exit codes and `--fail-on-tool-error`. Event schema: [`internal/agent/cievents/`](../internal/agent/cievents/). Codex `exec` and similar flags support automation without a TTY. Example workflow: [ci-github-actions.example.yml](development/ci-github-actions.example.yml).\n\n### Reasoning and thinking display\n\n`/reasoning` sets main-chat effort (`none|low|med|medium|high|xhigh|max`; `xhigh` is shown as **Extra high**); `/thinking` toggles streamed reasoning preview (dim) and tool echo styling. Use `/reasoning subagent` to show the subagent default, `/reasoning subagent high` to save a level, and `/reasoning subagent reset` to restore the built-in default (`none`). An explicit `reasoningEffort` on a tool call takes precedence. Extended thinking blocks on Anthropic are **(in the future)** in [TODO.md](../TODO.md). Codex and Claude Code expose comparable effort controls.\n\n### Clipboard images in the REPL\n\nCtrl+V in the raw-mode REPL editor pastes a clipboard image into the session as `[img-n]` plus an on-disk PNG under the chat images directory, sent to vision-capable models. `/cleansessioncache` drops broken pasted PNG paths and strips orphaned `[img-*]` tokens from the transcript. Codex and Claude Code accept image inputs; macOS `Cmd+V` for images only is **(in the future)**. REPL: [Runtime — REPL flow](architecture/runtime-repl.md#repl-flow).\n\n### @ file and folder mentions in the REPL\n\nType `@` in the prompt to cite workspace files or directories: a path picker lists matches (full project-relative paths); selection inserts the shortest unique `@tag` (plain path text, no digest). Tags move as atomic units with the arrow keys; on send, Solomon expands file text or a folder tree into `api_content` while the visible transcript keeps the short tags. Codex-style `@` file search is the closest peer. Details: [Terminal setup — Multiline input](user-guide/terminal-setup.md#multiline-input-interactive-repl).\n\n### OAuth ChatGPT subscription provider\n\n`/connect` can add **ChatGPT Sub** with browser OAuth and Codex-oriented request middleware for OpenAI’s subscription endpoint. Codex CLI’s “Sign in with ChatGPT” is the closest peer. Tokens today live in config TOML; secure vault storage is **(in the future)**.\n\n### OAuth Claude subscription provider\n\n`/connect` can add **Claude Sub** with browser OAuth PKCE (`internal/auth/anthropic/claude/`), native Anthropic Messages API, and request shaping aligned with Claude Code for subscription models. Tokens today live in config TOML; secure vault storage is **(in the future)**.\n\n### Anthropic Messages API provider\n\nProviders may set `api_protocol = anthropic` for native Messages API calls instead of Chat Completions shims. Claude Code uses Anthropic directly; Solomon shares the same protocol option for compatible hosts. See [Configuration — LLM providers](user-guide/configuration.md#llm-providers).\n\n### Checkpoints and transcript rewind\n\nEach user message advances a checkpoint sequence; `/goto` rewinds or forks the transcript, with tags like `[#012]` in the prompt. `/checkpoint` prints the current checkpoint tag. `editFile` mutations are staged per session; `/goto` also restores workspace files touched by those edits (byte snapshots, not git). Fewer agents expose first-class checkpoint ids; Solomon’s model is documented in [Checkpoints](architecture/checkpoints.md).\n\n### Ephemeral sessions\n\n`solomon temp exec` and `/temp` (empty chat only) keep the transcript in memory without writing `chatstore` JSON. Useful for throwaway experiments analogous to temporary threads in other CLIs. See [Runtime — Ephemeral session](architecture/runtime-repl.md#ephemeral-session).\n\n### Legacy XML tool calling\n\n`[tools].legacy` and `/legacytools` enable `<tool_calls>` XML in assistant text when native function calling is missing or unreliable, with optional `legacy_force`. Niche but valuable for text-only backends; see [Configuration — `[tools]`](user-guide/configuration.md#tools-legacy-xml-tool-calling).\n\n### Partial tab completion\n\nTab completes slash commands, skill names, slash arguments (including `/add` and `/remove` subcommands), PATH binaries and `go` subcommands on shell lines, and workspace file paths. Generic shell flags and full host-shell parity are **(in the future)**. Disable with `SOLOMON_NO_COMPLETE=1`. See [Usage and commands](user-guide/usage-and-commands.md#slash-commands).\n\n### API resilience and retries\n\nOptional `[api_resilience]` configures retries, backoff, jitter, timeouts, and circuit breaking per provider host. Most vendor CLIs hide retries inside the client; Solomon exposes knobs in TOML for self-hosted or flaky endpoints. Defaults: [Configuration — `[api_resilience]`](user-guide/configuration.md#api_resilience-optional).\n\n### Cursor integration sidecar\n\n`/integrations` reports the optional Cursor API sidecar URL, health, and install path. Requires Node when enabled. Solomon registers native tools with the Cursor SDK and executes them in Go; Cursor built-ins are blocked. **`cursor_internal_tools` is deprecated** (always off). Proxy observability JSON is written to `cursor-sidecar.log` automatically. Details: [Configuration — Cursor integration](user-guide/configuration.md#cursor-integration-tool-execution), [Cursor integration (architecture)](architecture/cursor-integration.md).\n\n### Shell-first REPL mode\n\n`/terminal on` flips input so plain lines run as shell and `!` prefixes send text to the model (inverse of the default). Handy for operator-heavy sessions; rare among coding agents. See `/terminal` in [Usage and commands](user-guide/usage-and-commands.md).\n\n### Stream integrity (fail-closed SSE)\n\nIf the SSE accumulator detects inconsistent completion chunks (e.g. mismatched `id`), the turn aborts without persisting partial assistant content. Reduces forgery/jailbreak surfaces on streamed completions. Implementation: [`internal/llm/stream/completion.go`](../internal/llm/stream/completion.go), tests in [`test/stream_integrity_test.go`](../test/stream_integrity_test.go).\n\n### Tool output limits\n\n`tool_output.max_bytes` and `tool_output.max_lines` truncate large tool results before the next LLM call. Shared problem across agents with verbose `shell` or `readFile` output; Solomon makes limits explicit in config.\n\n### REPL display and session preferences\n\nPersisted REPL settings map to `config.toml` and slash commands: `/name` and `/language` inject user name and reply language into the system prompt (custom rules and instruction files may use another language — the model follows their intent but replies in the configured language); `/stats` toggles token usage after assistant turns; `/max_response` caps assistant output tokens; `/timeout` sets subagent segment minutes; `/log` sets visible log verbosity; `/fast` toggles Cursor fast mode when the active provider supports it; `/cursortools` confirms deprecated Cursor native tools stay off when Cursor API is configured. See [Configuration](user-guide/configuration.md) and `/help`.\n\n### Release updates and config backup\n\n`/version` prints the installed build; `/update` checks GitHub releases and refreshes the welcome banner; `/autoupdate` toggles startup auto-install (when enabled and a newer release exists, Solomon installs before the prompt and restarts in the same terminal; a development build ahead of the latest release is neither replaced nor reported as needing an update); `/upgrade` runs the OS install command for the available release; `/configbackup` copies `config.toml` to a dated file under `~/.solomon/backup/`. `/onboard` reruns the setup wizard (overwrites first-setup fields).\n\n---\n\n## Solomon-only and distinctive features\n\nThese entries are **not** ranked by fame. They describe behavior that is implemented today and either has no close equivalent among Claude Code, Codex, OpenCode, OpenClaw, Pi, Hermes-style agents, and Cursor CLI, or stitches together workflows that elsewhere live in separate products. If a capability also appears in the [Features](#features) list above, this section explains what is different about Solomon’s version.\n\n### Checkpoint rewind with branch suffixes\n\nEvery user turn advances a numbered checkpoint; the REPL prompt and echoed lines show tags such as `[#012]` or `[#012b]` when a branch suffix is active. `/goto` rewinds or forks the on-disk transcript to a checkpoint id instead of only starting a new chat. Optional `LastCommitOID` on the session correlates checkpoints with git state. Other agents offer “undo” or new threads, but rarely expose stable checkpoint ids in the prompt and a first-class `/goto` rewind. See [Checkpoints](architecture/checkpoints.md).\n\n### Cursor sidecar with Solomon harness\n\nThe optional Cursor integration runs a Node sidecar (OpenAI-compatible HTTP) while Solomon remains the tool executor on disk. Solomon tools are registered as Cursor SDK `customTools` and bridged to Go; Cursor built-ins are blocked with orchestrate-first corrections. **`cursor_internal_tools` is deprecated** (always off). Full design: [Cursor integration](architecture/cursor-integration.md). User setup: [Configuration](user-guide/configuration.md#cursor-integration-tool-execution).\n\n### Dual transcript for forced skills\n\n`/skill:<name> [request]` resolves an installed skill, expands its body for the model, and still stores the **visible** user line as `/skill:…` in the JSON transcript. The expanded payload travels in `Message.APIContent`, so resumes and logs stay readable without losing what the API actually saw. Dynamic skill slashes and `loadSkill` exist elsewhere; keeping the slash visible while sending a different API payload is Solomon-specific. See [Skills and slash — Forced skill slash](architecture/skills-and-slash.md#forced-skill-slash).\n\n### Legacy XML with optional native bypass\n\n`[tools].legacy` lets models fall back to `<tool_calls>` XML while native function calling stays available; `legacy_force` removes native tool schemas entirely so only XML invocations are accepted. Persisted globally via `/legacytools` and honored in both plan and build modes. Some stacks support text tools or native tools; Solomon documents and tests a **dual** path with an explicit force switch for unreliable backends. See [Configuration — `[tools]`](user-guide/configuration.md#tools-legacy-xml-tool-calling).\n\n### On-disk plan artifacts and buildPlan handoff\n\nPlan mode is not only read-only exploration: `createPlan` and `editPlan` write plan files under `~/.solomon/projects/<id>/plans/`, and `buildPlan` loads a named plan, switches to build mode, and starts an implementation pass. Claude Code and OpenCode expose plan **modes**, but Solomon treats plans as durable artifacts with a native tool that promotes a plan into build work. See [Plan vs build](architecture/plan-vs-build.md).\n\n### Shell-first REPL inversion\n\n`/terminal on` swaps the default line semantics: plain input runs as shell, and `!` prefixes send text to the model (the inverse of the default `!` = shell pattern). Useful when you mostly operate the repo from the REPL and only occasionally ask the model. Terminal agents assume “type to chat”; inverted shell-first input is not a standard mode elsewhere.\n\n### Skills install argv allowlist\n\n`solomon add`, `/add npx … skills add …`, and related paths validate the command shape, reject shell metacharacters, and execute via direct `argv`—never `sh -c`. Only the `skills` package `add` subcommand with a small flag set is permitted. Other agents either bundle their own skill marketplaces or accept broader install commands; Solomon’s restricted installer is a deliberate safety choice. See [Usage and commands — Skill install safety](user-guide/usage-and-commands.md#skill-install-safety-checks).\n\n### Stream integrity fail-closed on SSE\n\nSame behavior as [Stream integrity (fail-closed SSE)](#stream-integrity-fail-closed-sse) above. Distinctive angle: vendor CLIs typically trust provider SSE streams; Solomon rejects inconsistent completion chunks at the harness and keeps the on-disk transcript consistent even when terminal output was already painted.\n\n### Tool output spill under project temp\n\nWhen a tool result exceeds configured byte or line caps, Solomon keeps a truncated summary for the model and writes the full payload to `projects/<project-id>/temp/`, with cross-process cleanup coordinated via `~/.solomon/temp.txt`. Agents that truncate usually drop the tail silently; Solomon preserves a local path you can `readFile` in a follow-up turn. See [Data layout — Tool output spill](user-guide/data-layout.md#tool-output-spill-temp).\n\n### Markdown export with image registry\n\n`/export` archives chats as markdown under `~/.solomon/exported/{date}/` (or `[export].path`). Placeholders stay in the transcript body; a trailing `## Images` section maps each `[img-N]` to a base64 data URI so the file stays self-contained. Re-exports on the same day use `-1`, `-2` suffixes; `/export last` refuses when that chat was already exported today. See [Usage and commands — `/export`](user-guide/usage-and-commands.md#export-chat-transcript).\n\n### User-visible custom rules vs AGENTS.md\n\nNumbered **custom rules** (`/add rule`, `/add projectrule`, `/rules`, renumber on remove) inject a separate system-prompt section from repository `AGENTS.md` / `CLAUDE.md` / `GEMINI.md` instruction files. The split between “short habits” and “architecture docs” is documented and enforced in Solomon’s loader; other tools merge rules and instructions under one mechanism. See [Project instructions](user-guide/project-instructions.md).\n\n---\n\n## Planned features (in the future)\n\nThe following are listed in [`TODO.md`](../TODO.md) only. They are ordered by the same fame heuristic where applicable; all titles include **(in the future)**.\n\n### Autosuggest from session history **(in the future)**\n\nModern shells show ghost-text suggestions from local history; coding-agent REPLs rarely do. Solomon would suggest prior prompts from session or project history without breaking slash dispatch or multiline input in the REPL editor.\n\n### Code mode (`/agent`, `/chat`, orchestrate) **(implemented)**\n\n**Agent mode** (default) exposes `searchTools`, `orchestrate`, and `switchMode`. Deferred tools (shell, readFile, editFile, plan tools, …) are discovered via `searchTools` and invoked from Go scripts run by `orchestrate`. **Chat mode** exposes web/docs tools plus `switchMode`.\n\n### Full file-operation surface **(in the future)**\n\n`readFile`, `editFile` (create/overwrite, patch, delete via `delete: true`, rename/move via `renameTo`), and `find` (glob + regexp) cover filesystem work in build mode today. What remains **(in the future)** is a unified **sandbox** (path jail, symlink/`..` policy) and optional confirmations — not a separate rename tool. See [Security sandbox and path policy (in the future)](#security-sandbox-and-path-policy-in-the-future).\n\n### LSP-backed code intelligence **(initial GUI support)**\n\nThe GUI editor connects to installed language servers for document synchronization, diagnostics, completion, and hover. **Programming Languages** settings persist per-language server selection and options in `config.toml`; the editor status bar also offers server selection. Internal syntax highlighting remains available when no server is installed or a connection fails. See [Programming Languages](user-guide/programming-languages.md).\n\nAgent-context integration without an open GUI editor, symbols, definitions, references, refactoring, and shared workspace sessions/caching remain future work. The LSP item in [TODO](../TODO.md#3--lsp) therefore remains open.\n\n### macOS Cmd+V image paste **(in the future)**\n\nCtrl+V image paste works today; universal `Cmd+V` would need a macOS event-tap helper and Accessibility permission, documented as opt-in. Terminal emulators often swallow `Cmd` before the PTY sees it.\n\n### MemPalace / Obsidian memory layer **(in the future)**\n\nExternal memory (MemPalace or similar) plus Obsidian vault conventions would extend chat + repo context with durable notes and links. No agent standard exists yet; ranking is speculative.\n\n### Semantic code search **(in the future)**\n\nToday `find` with `files=false` is deterministic regexp search; the Cursor sidecar maps `SemanticSearch` to that fallback. A dedicated semantic or embedding-backed code search tool (or MCP-backed index) would answer concept queries (“where is auth handled?”) without known symbol strings.\n\n### Reinforced image placeholder syntax **(in the future)**\n\nReplace visible `[img-n]` tokens with robust invisible Unicode delimiters to avoid collisions and ambiguous stripping, then align prompts in [Template and images (in the future)](#template-and-image-prompts-in-the-future).\n\n### Secure credential vault **(in the future)**\n\nAPI keys and OAuth tokens would move from plain `config.toml` into OS keychains (Keychain, Credential Manager, libsecret) with migration and headless/CI guidance.\n\n### Security sandbox and path policy **(in the future)**\n\nStronger workspace path jail, command allowlists, and optional confirmations would narrow today’s full-power `shell` and permissive path resolution. `intent` on tools remains display-only until policy enforces it.\n\n### Shell command tab completion **(partial)**\n\n[Partial tab completion](#partial-tab-completion) already completes PATH binaries, `go` subcommands (`go help`), and workspace paths on `!` / shell-first lines. **(in the future):** generic flags, arbitrary subcommands, and optional delegation to the host shell (bash/zsh/PowerShell parity).\n\n### Syntax highlighting in the terminal **(in the future)**\n\nHighlight code blocks in assistant output and optionally while typing, without breaking copy-paste or accessibility—aligned with `termcolor` usage today.\n\n### Template and image prompts **(in the future)**\n\nSystem templates in `internal/prompt` would document image placeholders and attachment flow after reinforced image parsing lands.\n\n### Anthropic extended thinking blocks **(in the future)**\n\nPersist `ThinkingBlocks` and enable API `thinking` budgets once the Anthropic backend path is complete—beyond today’s `ReasoningText` display-only path.\n\n---\n\n## See also\n\n- [Package index](architecture/package-index.md)\n- [Usage and commands](user-guide/usage-and-commands.md)\n- [Overview](architecture/overview.md)\n- [TODO.md](../TODO.md) — backlog and priorities\n'})))()}var Pe;function Fe(){return(Fe=e((()=>{Pe=`# Portal: Using Solomon

Practical guides for running Solomon, configuring providers, and understanding where data lives on disk.

## Articles

| Article | Summary |
|---------|---------|
| [troubleshooting.md](troubleshooting.md) | Startup, GUI, authentication, MCP, updates and safe diagnostics |
| [installation.md](installation.md) | Install script, \`go install\`, \`make build\`, PATH setup |
| [configuration.md](configuration.md) | \`~/.solomon/config.toml\`, web search engines, logs, \`[tools]\` legacy XML |
| [usage-and-commands.md](usage-and-commands.md) | CLI modes, features, slash commands (incl. \`/research\`, \`/export\`, \`/legacytools\`, \`/cursortools\`) |
| [interface-and-terminal.md](interface-and-terminal.md) | Mappa delle funzioni disponibili nella GUI, nella REPL o su entrambe |
| [image-previews.md](image-previews.md) | Visual media artifacts, fractional previews, color settings and video posters |
| [terminal-setup.md](terminal-setup.md) | Monospace font, ligatures, colors, pipes |
| [data-layout.md](data-layout.md) | \`~/.solomon\` and workspace \`.solomon\` trees |
| [project-instructions.md](project-instructions.md) | \`AGENTS.md\`, custom rules, system prompt injection |

## Suggested order

Read **configuration** first if you are setting up a provider or web search. Then **usage and commands** for REPL, CLI modes, and \`/research\`. Use **project instructions** if you rely on \`AGENTS.md\` or custom rules. Use **terminal setup** if output looks misaligned or you need plain/colorless logs. Finish with **data layout** when you need to find chats, plans, skills, research reports, or rules on disk.

## See also

- [Main documentation index](../README.md)
- [Architecture overview](../architecture/overview.md)
- [MCP integration](../architecture/mcp-integration.md)
`})))()}var Ie;function Le(){return(Le=e((()=>{Ie="# Agent Client Protocol\n\nRun `solomon acp` to serve stable ACP v1 over stdio. Messages use newline-delimited JSON-RPC 2.0; stdout is reserved for the protocol and diagnostics go to stderr. No new dependency is needed. Configure T3 Code with executable `solomon` and arguments `[\"acp\"]`.\n\n## Supported agent methods\n\n| Method | Behavior |\n| --- | --- |\n| `initialize` | Negotiate v1 and advertise implemented capabilities |\n| `session/new` | Initialize a provider and an independent conversation at the requested absolute working directory |\n| `session/prompt` | Process text, images, resource links, and embedded resources; stream messages, thoughts, tool calls and results |\n| `session/cancel` | Cancel processing |\n| `$/cancel_request` | Cancel an in-flight request by its request ID |\n| `session/load` | Restore saved context and replay user messages and agent updates before responding |\n| `session/resume` | Restore saved context without replaying updates |\n| `session/list` | List saved sessions, optionally filtered by working directory, with pagination |\n| `session/close` | Cancel active work and release runtime resources while preserving saved history |\n| `session/delete` | Remove a saved conversation from the session history |\n| `session/set_mode` | Select Code or Chat mode |\n| `session/set_model` | Select a provider/model without changing global configuration |\n| `session/set_config_option` | Select a model or reasoning effort for this conversation |\n\nThe initial session response includes modes and configuration selectors. The adapter discovers the catalogues of configured providers during session setup, with a five-second discovery budget. The active model and configured recent models remain available if a provider cannot be queried. Models are exposed through both `configOptions` and the legacy `models` session field; explicit model selection accepts `provider/model`. Reasoning values are `default`, `none`, `low`, `medium`, `high`, `xhigh`, and `max`; individual providers may impose narrower limits. `/help` and `/compact` are advertised as available commands. Model finish reasons are mapped to ACP completion, token-limit, and refusal stop reasons.\n\n## Tools and MCP\n\nCode mode uses Solomon's agent tool set. Command execution is available through `sdk.Shell` inside `orchestrate`, with results in the orchestration result. When Web or Usage requires a decision, ACP sends `session/request_permission` to the client. A declined or unanswered request does not authorize the action. Chat mode selects Solomon's chat tool set. Mode changes require client requests.\n\nClient-supplied MCP servers support stdio, streamable HTTP, and SSE. Their environment variables and headers are forwarded. Client definitions replace local definitions with the same name. Invalid definitions or client servers that fail to connect fail session creation instead of being silently ignored.\n\nFilesystem access and command execution use Solomon's native tools. ACP's `fs/*` and `terminal/*` methods belong to the client API and are not agent methods that Solomon must expose. The adapter does not require these optional client capabilities.\n\n## Persistence and boundaries\n\nConversations, provider/model selection, reasoning settings, mode, and replay history are stored under `$SOLOMON_HOME/acp/sessions` (normally `~/.solomon/acp/sessions`). Images and binary attachments are stored under `acp/attachments`. Session files are written atomically with owner-only permissions. Authentication uses existing Solomon provider credentials; missing configuration returns ACP's authentication-required error. No separate ACP login/logout method is advertised.\n\nPrompt execution is serialized because existing Solomon tools use the process working directory. Each conversation retains independent context and cancellation remains responsive while another session is running. Transport errors are reported and disconnecting cancels active work.\n\nAudio prompts are not advertised because Solomon's completion backend has no audio input path. Additional workspace roots and elicitation are likewise not advertised. Unknown methods return method-not-found; malformed requests, unsupported content, and invalid configuration values return protocol errors. ACP v2 is a draft and is not negotiated.\n\nSpecification: https://agentclientprotocol.com/protocol/v1/overview\n\n## Branding\n\nThe classic Solomon crown is supplied without a background in `initialize.result.agentInfo._meta[\"solomon/branding\"].icons`. The icon descriptor includes a self-contained PNG data URI, MIME type, and size; it needs no server or local path on the client. This is an implementation extension through ACP v1's `_meta` mechanism, not a standard icon field. Clients must explicitly support this extension to display it.\n\n`solomon acp --icon` exports the transparent SVG to stdout. The same vector asset is available at `site/assets/mark.svg`. The existing application icons retain their backgrounds. T3 Code currently ignores branding supplied by local ACP agents, so these Solomon-side changes alone do not replace its generic ACP icon.\n\nACP reasoning changes update Solomon's saved preference for the selected provider/model, preserving other models and fast-mode settings. Switching models restores that model's saved preference and updates the client selector. The globally selected model is not changed by an ACP model switch. Environment-only providers retain preferences in the ACP session snapshot. ACP exposes per-model reasoning levels when known, otherwise the classic fallback; an unset effort resolves to an allowed level.\n\nReasoning capabilities are discovered automatically from model catalogue responses without a per-provider opt-in. The shared decoder accepts Codex supported_reasoning_levels, Anthropic capabilities.effort, OpenRouter reasoning.supported_efforts, and Cursor parameter definitions. Claude subscription discovery preserves the official SDK supportedEffortLevels; Cursor subscription discovery also reads declared level variants. Missing or unusable metadata remains unknown rather than implying support for every effort.\n\nACP and the GUI expose only declared levels for known models, including minimal where supported. Models explicitly lacking configurable effort have no reasoning slider or ACP effort option. Unknown models retain none, low, medium, high, xhigh, and max; their label includes (reasoning levels unknown), highlighted in red in Solomon's GUI. ACP clients control their own label styling. Switching models resolves an incompatible saved selection to an allowed provider default, medium when allowed, or the first available level. Provider default remains absent from the selector.\n"})))()}var Re;function ze(){return(ze=e((()=>{Re='# Configuration\n\nSolomon stores user settings in `~/.solomon/config.toml`. MCP servers use a separate file (see [MCP integration](../architecture/mcp-integration.md)).\n\n## Main file\n\nThe terminal welcome logo can be customized with `~/.solomon/banner/ascii/logo.txt`\nand an optional `~/.solomon/banner/colors/colors.txt`, without changing the\nconfiguration or recompiling.\nSee [Custom welcome logo](terminal-setup.md#custom-welcome-logo) for the format,\nsize limits, and fallback behavior.\n\nPath: `~/.solomon/config.toml`. Schema: [`config.Root`](../../internal/config/config.go).\n\n### Agent permissions\n\n```toml\n[agent_permissions]\nfiles = "workspace"\nweb = "ask-new-sites"\nusage = "ask-execution"\n```\n\n- `files` accepts `none`, `workspace`, `user`, or `system`. The composer can request a level up to the daemon maximum for the next turn. The daemon rejects unknown levels and requests above the maximum.\n- `web` accepts `none`, `ask`, `ask-new-links`, or `open`. The stored value `ask-new-sites` is read as `ask-new-links`.\n- `usage` accepts `read-only`, `ask`, `ask-execution`, or `full`.\n\nFiles, Web and Usage defaults and maximums live in the machine-wide policy. Without a trusted revision the daemon uses the compiled defaults and maximums (Files `workspace`, Web `ask` with maximum `ask-new-links`, Usage `ask-execution`). The composer can choose a level within that maximum for one turn. Shell and MCP calls retain their existing pre-execution checks on recognized paths to the protected configuration.\n\nThe installers and `make hot-install` try to install the signed `solomonh` asset from the current public release. They request administrator authorization only after verifying the download. If the release has no helper or authorization is declined, Solomon installation can finish and the existing permission policy stays in effect. The helper is installed at the following protected location:\n\n| Platform | Installed helper | Protected policy |\n| --- | --- | --- |\n| Linux | `/usr/local/libexec/solomon/solomonh` | `/etc/solomon-agent-permissions/policy.json` |\n| macOS | `/Library/PrivilegedHelperTools/org.solomon.solomonh` | `/private/var/db/solomon-agent-permissions/policy.json` |\n| Windows | `Program Files\\Solomon\\solomonh.exe` | `HKLM\\SOFTWARE\\SolomonAgentPermissions` |\n\nOn Linux and macOS the binary and parent directories must be root-owned and non-writable by groups and other users. On Windows the binary and its parent directories must use administrator-owned ACLs that permit writes only to Administrators, SYSTEM or TrustedInstaller. Keep the installation protected from ordinary user processes.\n\nFrom an interactive elevated terminal, run the installed helper with `permission files user` to change the maximum or `permission files workspace default` to change the default. Lowering the maximum also lowers the default if needed. The helper displays both values before asking for confirmation and requires the signed current release online before saving. An interrupted or rejected change keeps the previous revision.\n\nTo test permission changes with a local unsigned helper, run `SOLOMON_TEST_UNSIGNED_HELPER=1 make hot-install` on Linux. On Windows, run `make hot-install SOLOMON_TEST_UNSIGNED_HELPER=1` from PowerShell. This builds the helper from the current checkout and installs it with administrator authorization. Only that installed build can use the protected, digest-bound test marker to skip online release verification. Installing a signed helper removes the marker.\n\nSolomon Desktop uses the same helper from **Settings → Access → Permissions**, with a native confirmation followed by system elevation. Linux desktop elevation requires a system polkit agent and `pkexec`. The browser settings view can display the policy; use the installed helper from an elevated administrator terminal if desktop elevation is unavailable. The approval assumes the system requires real user authorization for elevation and does not grant passwordless elevation to agent processes.\n\n\n| Field | Role |\n| ----- | ---- |\n| `current.provider`, `current.model` | Active backend |\n| `providers.<name>` | Named provider blocks (`base_url`, `api_key`, `api_protocol`, …) |\n| `recent_models.<name>` | Recent model ids per provider |\n| `[gui.chat]`, `[gui.models]`, `[gui.docs]` | GUI preferences grouped like the Settings page |\n| `user_name` | Shown / used in-session |\n| `subagent_timeout_minutes` | Subagent slices (wizard default 20) |\n| `[api_resilience]` | LLM HTTP retry, backoff, circuit breaker, timeouts (optional; defaults in code) |\n| `reasoning_effort` | Main chat reasoning profile (`none`, `low`, `medium`, `high`, `xhigh`/Extra high, or `max`) |\n| `subagent_reasoning_effort` | Default reasoning profile for nested runs; tool calls may override it |\n| `log_level`, `max_response_tokens` | Verbosity and cap |\n| `show_thinking`, `show_usage_stats` | Streams / footer |\n| `[tools].legacy`, `[tools].legacy_force` | Legacy XML tool calling (global); see below |\n| `[tools].cursor_internal_tools` | **Deprecated** — always normalized to `false`; `/cursortools off` confirms; see [Cursor integration](#cursor-integration-tool-execution) |\n| `response_language` | Default reply language |\n| `compaction_threshold_tokens` | Auto compaction threshold |\n| `tool_output.max_bytes`, `tool_output.max_lines` | Tool result truncation before LLM (defaults 65536 / 2048) |\n| `web_search_engine` | Default engine for the **`webSearch`** tool and native `fetchWeb` backend selection (omit for `duckduckgo`) |\n| `research_max_rounds`, `research_max_urls_per_round`, `research_max_content_chars` | Deep-research limits; defaults `8`, `3`, and `15000` |\n| `[web_fetch]` | HTTP fetch headers, blocked domains, and redirect cap (optional) |\n| `[server].dev_mode`, `[server].dev_directory` | Default server development mode and GUI source directory; editable in Advanced, applied at the next server start/restart |\n| `server_port` | Stable TCP port for the local Solomon server (default `64000`; `SOLOMON_SERVER_PORT` overrides and is persisted) |\n| `fast_mode` | Cursor fast mode when the active provider supports it (default on; toggle with `/fast`) |\n| `autoupdate` | At REPL startup, auto-install a newer release when the GitHub check finds one, then restart in the same terminal (toggle with `/autoupdate`). A development build whose commit is ahead of the latest release is neither replaced nor reported as needing an update. |\n| `doc_search_min_normalized_score` | BM25 minimum for `/docs` and `docsRetrieval` (default `0.05`) |\n| `doc_search_full_article_score` | Normalized score threshold for returning a full article on short queries (default `0.9`) |\n| `[export].path` | Optional absolute directory for `/export` markdown files (default root `~/.solomon/exported/`) |\n| `[[roles.subagent]]` | Optional economical model pool for nested subagents (see below) |\n| `[prompt_templates]` | SHA256 per edited system prompt template (see below) |\n\n### GUI preferences\n\nThe `gui` section belongs to the graphical interface and follows its Settings\nsections. The page lives at `/settings`; General, Chat, Models, Advanced, and Docs stay on that page.\nThe daemon reads and writes it through `GET /__solomon/gui-settings` and\n`PATCH /__solomon/gui-settings`; changes persist in this same file, including for the\nnative client. Settings writes preserve unrelated backend settings and do not contact providers.\n\nGeneral contains **User name** (`user_name`) followed by **Response language**\n(`response_language`). Advanced exposes `compaction_threshold_tokens`,\n`subagent_timeout_minutes`, `log_level`, the three `research_max_*` limits,\nand `tool_output.max_bytes` / `tool_output.max_lines`. These settings remain in\ntheir existing runtime TOML locations; they are not duplicated under `gui`.\nGeneral and Advanced save valid edits automatically after a short typing pause\nor when leaving a field. Save failures retain the entered value and offer Retry.\nLog level changes take effect at the next application startup.\n\nAdvanced also contains **Dev server**, **Server port**, and **GUI source directory**.\nThe dev switch and source path are stored under `[server]`; the port remains at\nroot `server_port`. Configure a GUI directory containing `package.json` and `src`\nbefore enabling development mode. Source paths must be absolute or start with `~/`.\nThe repository root is also accepted and resolves to its `gui` directory. Windows\npaths copied with surrounding quotes are accepted and saved without the quotes.\nSaving these settings does not restart the running server. The next\n`solomon server start`, `solomon server run`, or `solomon server restart` applies\nthe saved mode. Explicit `start normal` or `start dev <gui-directory>` arguments\noverride the saved mode for that invocation. `SOLOMON_SERVER_PORT` still takes\nprecedence over the saved port.\n\nProvider quotas are available in Models settings and through the horizontal quota\nbars to the left of the notification bell in Home and chat. When ChatGPT reports\navailable banked resets, **Use available reset** opens a confirmation before\nconsuming one. **Cancel** or Escape leaves the reset unused. After confirmation,\nSolomon refreshes the quota windows and available count; failed requests can be\nretried without consuming the same reset twice.\n\n```toml\nserver_port = 64000\n\n[server]\ndev_mode = true\ndev_directory = "/path/to/Solomon/gui"\n```\n\n\n```toml\n[gui.chat]\nauto_close_tool_calls = false\nstart_tool_calls_collapsed = false\n\n[gui.models.hidden_models]\nOpenAI = ["model-hidden-from-selector"]\n\n[gui.docs]\n```\n\n`auto_close_tool_calls` collapses tool activity when the model\'s run ends.\n`start_tool_calls_collapsed` controls its initial state independently. Both default\nto `false`. The first load migrates existing chat preferences from browser storage\nonly if the corresponding config key is absent. After a successful save, the GUI\nremoves those browser keys and uses the config as the source of truth.\n\nModel visibility is saved under `gui.models.hidden_models`. Old root-level\n`hidden_models` and `model-visibility.json` values are migration inputs until the\nfirst GUI write. Once `gui.models` exists, it takes precedence, including when no\nmodels are hidden. `gui.docs` reserves the documentation section; it currently has\nno editable preferences. Provider credentials and the active runtime model remain\nin their backend sections.\n\n### `[prompt_templates]` (system prompt templates)\n\nEditable copies of the embedded system prompts live under `~/.solomon/prompts/templates/` (`agent.tmpl`, `chat.tmpl`, `title.tmpl`, `summarize.tmpl`, `summarize_system.tmpl`, `images.tmpl`, `atmention.tmpl`). Solomon copies missing files from the binary on first run. Legacy `plan.tmpl` and `build.tmpl` are removed automatically on startup.\n\n| Situation | SHA compared against |\n|-----------|----------------------|\n| First edit (no entry in config) | SHA256 of the embedded default in the Solomon binary |\n| After you accept a prior edit | SHA256 stored under `[prompt_templates]` in this file |\n\nOn **interactive** REPL startup, if a file on disk differs from its `[prompt_templates]` SHA (tampering after a prior accept), Solomon prints `&lt;name&gt; template has been modified` and prompts as above. Drift from a newer binary is handled during `make install` (`solomon templates install`) before files are written.\n\n**Non-interactive** use (pipes, scripts, CI — stdin not a TTY): Solomon exits with an error listing modified templates and the absolute paths to `config.toml` and `prompts/templates/`. Fix by running `solomon` in a terminal to review changes, or update `[prompt_templates]` SHAs to match the files on disk.\n\nExample after accepting a custom `agent.tmpl`:\n\n```toml\n[prompt_templates]\nagent = "a1b2c3…"\n```\n\nArchitecture: [Startup and CLI](../architecture/startup-and-cli.md), [Plan vs build](../architecture/plan-vs-build.md). Data layout: [data-layout.md](data-layout.md).\n\n### `[export]` (chat markdown exports)\n\nOptional override for where `/export` writes markdown transcripts. When omitted, Solomon uses `~/.solomon/exported/`.\n\n| Key | Role |\n|-----|------|\n| `path` | Absolute directory; files land at `{path}/{YYYY-MM-DD}/{basename}.md` |\n\nExample:\n\n```toml\n[export]\npath = "/Users/me/solomon-exports"\n```\n\n`/export` reads this section but does not modify it. Behaviour (basename slug, duplicate suffixes, `/export last` guard, image appendix): [Usage and commands — `/export`](usage-and-commands.md#export-chat-transcript).\n\n### Subagent roles\n\nOptional pool of provider/model pairs for economical nested subagents (`[[roles.subagent]]` in TOML). The primary agent lists entries with the native `listSubAgents` tool, compares `description` and manually assigned `scores`, then passes the chosen `provider` and `model` to `subagent` via `roleProvider` and `roleModel`. Automatic benchmark score refresh and auto-fill are temporarily disabled. When both role fields are omitted, the subagent uses the **session** provider and model.\n\nConfigure one to five score characteristics in `[roles.table]`, then assign each score directly under `[roles.subagent.scores]`. Scores must be integers from `0` to `100`; a missing selected score is shown as unclassified and is never filled automatically. `/add subagent` guides both table setup and score entry.\n\nEntries are validated on config load and save: each row requires non-empty `provider` and `model`, a configured `[providers.<name>]`, a live model list from that provider (reachable API; model id must appear in the list), valid manual scores, and a unique provider+model pair. **Requires network and valid provider credentials** when any `[[roles.subagent]]` row is present (including headless `config.Load` / `Save`).\n\n| Key | Role |\n|-----|------|\n| `provider` | Named provider from `[providers.<name>]` |\n| `model` | Model id on that provider |\n| `description` | Short hint for the primary agent when choosing from the pool |\n| `scores` | User-assigned `0`–`100` values keyed by a characteristic selected in `[roles.table]` |\n\nExample:\n\n```toml\n[roles.table]\ncharacteristics = ["reasoning", "cost", "speed"]\n\n[[roles.subagent]]\nprovider = "openrouter"\nmodel = "qwen-..."\ndescription = "Fast codebase exploration"\n\n[roles.subagent.scores]\nreasoning = 75\ncost = 90\nspeed = 85\n\n[[roles.subagent]]\nprovider = "groq"\nmodel = "llama-..."\ndescription = "Cheap single-file tasks"\n\n[roles.subagent.scores]\nreasoning = 65\ncost = 95\nspeed = 92\n```\n\nAgent tools: [Native tools — subagent roles](../architecture/native-tools.md#subagent-roles). Feature overview: [Subagent delegation](../features.md#subagent-delegation).\n\n### `[tools]` (legacy XML tool calling)\n\nOptional text-based tool protocol for models/backends without reliable native function calling. Persisted globally in `config.toml` (also toggled in-session with `/legacytools`).\n\n| Key | Role |\n|-----|------|\n| `legacy` | When `true`, the model **may** use legacy `<tool_calls>` XML in assistant text (native API tools remain available unless force is on). |\n| `legacy_force` | When `true`, native API tool_calls are disabled and the model **must** use legacy XML for tool invocations. Implies `legacy = true`. |\n\nExample:\n\n```toml\n[tools]\nlegacy = true\nlegacy_force = false\n```\n\nLegacy root keys `legacy_tools` / `legacy_tools_force` are still read once for migration, then rewritten under `[tools]` on save.\n\n| Combination | Effect |\n|-------------|--------|\n| both off | Native API tool_calls only |\n| `legacy = true`, `force` off | Native preferred; model may also use `<tool_calls>` XML |\n| `legacy_force = true` | Native API tools omitted from requests; model must use XML |\n\nOn-screen tool lines show intent on its own line, then `Tool: name …` (same for native and legacy). Syntax or JSON errors trigger an automatic retry turn with a correction message.\n\nWire format (assistant text):\n\n```xml\n<tool_calls>\n<tool name="shell">\n<intent>Run unit tests</intent>\n<args>{"command":"go test ./..."}</args>\n</tool>\n</tool_calls>\n```\n\nRules: one `<tool_calls>` block per reply that invokes tools; optional prose before the block; no text after `</tool_calls>`; each `<args>` must be valid JSON matching the tool schema. Unknown tool names are rejected like malformed XML.\n\nArchitecture: [Agent turn pipeline](../architecture/agent-turn-pipeline.md#legacy-xml-tool-calling), [Native tools](../architecture/native-tools.md).\n\n### Cursor integration (tool execution)\n\nWhen the active provider is **Cursor API**, Solomon starts a local OpenAI-compatible **sidecar** and keeps **all tool execution in Go** on your project root.\n\n### Cursor Sub (subscription)\n\nChoose **`/connect` → Cursor Sub** to sign in to a Cursor subscription in your browser. Solomon stores the subscription session in its own `config.toml`, discovers the models available to that account, and sends requests directly to Cursor\'s subscription Agent endpoint. It does not need the Cursor desktop app, Cursor CLI, Node.js, or the optional Cursor API sidecar.\n\nCursor Sub uses the same Solomon turn loop as the other providers: streamed text and reasoning, model-specific fast/reasoning settings, images, native Solomon tool calls and their results, conversation history, and token usage. Tools run in Solomon, with the same project permissions and confirmation rules as for other providers. The available model list depends on the signed-in subscription.\n\nIf authentication expires or model requests return an authentication error, run **`/connect` → Cursor Sub** again to refresh the browser sign-in. Cursor Sub credentials are separate from credentials in a local Cursor installation.\n\nFor implementation details and test commands, see [Cursor Sub direct endpoint](../architecture/llm-layer.md#cursor-sub-direct-agent-connection).\n\n| Key | Effective value | Role |\n|-----|-----------------|------|\n| `cursor_internal_tools` | **`false` always** | Deprecated. Cursor built-in tools (Read, Shell, …) are blocked; Composer uses registered Solomon tools (`orchestrate`, `searchTools`, `searchSkill`, `loadSkill`, …). Config load/save forces `false`; `/cursortools on` is rejected. |\n\nExample (recommended — omit the key or set explicitly):\n\n```toml\n[tools]\ncursor_internal_tools = false\n```\n\n**Setup:** `/connect` → Cursor API (requires Node.js). **Status:** `/integrations` (URL, health, install path). **Fast mode:** `/fast` when the provider supports it. **Confirm native-tools policy:** `/cursortools off` (listed in `/help` only after Cursor API is configured).\n\nSidecar env (set by Solomon at start): `CURSOR_API_PROXY_OBS=1` (structured proxy JSON in `~/.solomon/logs/cursor-sidecar.log`). `CURSOR_API_ALLOW_INTERNAL_TOOLS` is never set.\n\nArchitecture (fail-closed layers, HTTP API, tool bridge, debug): **[Cursor integration](../architecture/cursor-integration.md)**.\n\nImplementation paths: [`integrations/cursor/`](../../integrations/cursor/), [`internal/integrations/cursor/`](../../internal/integrations/cursor/).\n\nYou can edit the file directly, use first-run or `/onboard` (OpenAI or Anthropic Compatible API), or manage providers and models in the REPL with `/connect` and `/models`.\n\n### LLM providers\n\n| Setup | `api_protocol` | Notes |\n|-------|----------------|--------|\n| `/onboard` or `/connect` → OpenAI Compatible API | `openai` (default) | Any OpenAI Chat Completions-compatible `base_url` |\n| `/onboard` or `/connect` → Anthropic Compatible API | `anthropic` | Messages API (`POST …/v1/messages`); models loaded from the provider API |\n| `/connect` → ChatGPT Sub | `openai` | OAuth; Codex middleware |\n| `/connect` → Claude Sub | `anthropic` | OAuth; native Messages API |\n| `/connect` → Cursor Sub | `openai` | Browser sign-in; direct subscription Agent endpoint, no Cursor app or CLI dependency |\n| `/connect` → Cursor API | `openai` | Optional sidecar; see [Cursor integration](#cursor-integration-tool-execution) |\n\nClaude Sub opens your browser and returns automatically through a local callback. If port 53692 is occupied, Solomon selects another available local port. If the browser does not open, copy the displayed sign-in URL into a browser on the same machine. Each sign-in attempt has its own URL; complete the attempt you just started. Credentials refresh automatically during long sessions and remain in the private Solomon configuration file. This integration still needs verification with a real Claude subscription; the optional account-backed test is described in [LLM layer](../architecture/llm-layer.md#claude-sub-and-the-anthropic-sdk).\n\nProvider block fields: `base_url`, `api_key`, optional `api_protocol` (`openai` | `anthropic`). Anthropic official base: `https://api.anthropic.com` (normalized on save).\n\nFor ChatGPT Sub, Solomon automatically reads the stable `latest` version of\n`@openai/codex` from the npm registry and uses it in its Codex requests. This does\nnot require npm or install any package. The version is cached for six hours in\n`codex-client-version.json` under `SOLOMON_HOME` (normally `~/.solomon`). Refreshing\nmodels in Settings also refreshes this version. If the registry is unavailable\nor takes longer than three seconds, Solomon keeps the cached version, or uses\nits built-in fallback if no version has been saved yet.\n\nModel switches in Settings are saved in the background to\n`model-visibility.json` under `SOLOMON_HOME`. Existing `hidden_models` preferences\nfrom `config.toml` are carried over on the first switch change. Once created,\nthis file is the source of model visibility preferences, so refreshing the\ncatalog, selecting a model, or refreshing authentication cannot overwrite them.\nThe switches remain usable while saving; a failed save is shown as an error.\n\n### REPL slash commands and config fields\n\nMany slash commands write back to `config.toml` on save:\n\n| Slash command | Config field | Notes |\n|---------------|--------------|-------|\n| `/name` | `user_name` | `/name clear` removes |\n| `/language` | `response_language` | `/language clear` resets to English; custom rules and instruction files may stay in another language — see [Project instructions](project-instructions.md) |\n| `/reasoning` | `reasoning_effort` | Main chat default |\n| `/reasoning subagent [level\\|reset]` | `subagent_reasoning_effort` | Show or save the subagent default, or reset it to the built-in default (`none`); a per-run `reasoningEffort` takes precedence |\n| `/thinking` | `show_thinking` | Streamed reasoning preview |\n| `/stats` | `show_usage_stats` | Token line after assistant turns |\n| `/max_response` | `max_response_tokens` | Assistant output cap |\n| `/timeout` | `subagent_timeout_minutes` | Range 1–180 |\n| `/log` | `log_level` | `error`, `warning`, `info`, `debug`, `result` |\n| `/threshold` | `compaction_threshold_tokens` | Auto `/summarize` when prompt tokens exceed limit |\n| `/legacytools` | `[tools].legacy`, `[tools].legacy_force` | Global, not per session |\n| `/cursortools` | Deprecated Cursor native tools flag — always off; `/cursortools off` confirms (Cursor API configured) |\n| `/fast` | `fast_mode` | Only when active provider supports Cursor fast mode |\n| `/autoupdate` | `autoupdate` | Auto-install at REPL startup when a newer release is available |\n\nCommands such as `/configbackup`, `/update`, `/upgrade`, and `/version` do not add new config keys; `/onboard` overwrites wizard-managed provider fields.\n\n### `[api_resilience]` (optional)\n\nOverrides defaults from [`EffectiveAPIResilience`](../../internal/config/api_resilience.go). Omitted keys keep built-in defaults.\n\n| Key | Default | Role |\n|-----|---------|------|\n| `max_retries` | `3` | Maximum stream/turn attempts per provider host (clamped to 10) |\n| `base_delay_ms` | `1000` | Initial backoff before retry |\n| `max_delay_ms` | `30000` | Cap on wait between retries |\n| `jitter` | `true` | Randomize delay up to half the computed wait |\n| `connect_timeout_sec` | `30` | TCP connect and response-header timeout |\n| `read_timeout_sec` | `0` (off) | Whole-request timeout for non-stream calls only |\n| `circuit_open_sec` | `60` | After exhausting retries, block the host for this duration |\n\nExample:\n\n```toml\n[api_resilience]\nmax_retries = 3\nbase_delay_ms = 1000\ncircuit_open_sec = 60\n```\n\n## Logs\n\nDirectory: `~/.solomon/logs`. Seven-day retention; file-only logging by default ([`cmd/solomon/main.go`](../../cmd/solomon/main.go)).\n\n## Web search (`webSearch`)\n\nThe **`webSearch`** tool uses **`web_search_engine`** from `config.toml`. If empty or omitted, **`duckduckgo`** remains the compatibility default during the migration. Set it to **`internal`** to use the Exa/Parallel router with the native CloakBrowser fallback; `fetchWeb` uses the corresponding MCP fetch adapters and native fallback. Per-call **`engine`** and **`extras`** override merged config ([`MergeWebSearchExtras`](../../internal/agent/tools/web_search.go)).\n\nObscura is an optional backend. Solomon installers and upgrades never download\nit. If you install the `obscura` executable on Solomon\'s `PATH`, Solomon starts\nit on demand with an authenticated loopback CDP endpoint. It prefers Obscura\nfor browser tools and the native web fallback, including chats that enforce\nthe web policy. Those chats start the executable inside the browser network\nnamespace. A separate `SOLOMON_OBSCURA_CDP_URL` is ignored there, because that\nserver is outside the namespace. If Obscura is absent, fails to initialize,\nor cannot intercept requests under the Web policy, Solomon uses CloakBrowser.\nExisting pages stay on the backend that created them.\n\nTo use a separately managed Obscura instance, set\n`SOLOMON_OBSCURA_CDP_URL=ws://127.0.0.1:9222/devtools/browser` in the Solomon\nprocess environment. If the server uses `OBSCURA_CDP_TOKEN`, provide the same\nvariable to Solomon. This endpoint takes precedence over the executable on\n`PATH`. The bridge uses the existing `playwright-core` installation. The virtual\nWebAuthn tool returns a planned status\non Obscura until an official release supports virtual authenticators. The heap snapshot tools return a planned status\non Obscura until an official release can export V8 heap snapshots. Obscura performance tools collect per-tab measurements on demand\nand report navigation, network events, User Timing and `EventLoopDelay`.\nEvent loop samples measure timer drift in the main document after any requested\nreload. Scheduling and work in other tabs can affect the samples. Native trace insights\n(`LongTasks`, `LayoutWork`, `ScriptWork`) and `ignoreCache` are unavailable. With Obscura, `get_css_styles` returns\ncomputed and inline styles, plus candidate rules from accessible stylesheets.\nThe result reports limitations and prompts the agent to investigate thoroughly\nwhen the task depends on which rule won the cascade. On Obscura v0.2.7, drag\nuses mouse movements and supports page handlers for those events. JavaScript\n`alert`, `confirm` and `prompt` are not surfaced as dialogs, so the dialog tool\nreports planned support when no native dialog is pending. Alert messages\nappear in `list_console_messages` while the page script continues immediately.\n\nFor `upload_file` on a separately managed instance, use a dedicated Obscura\nserver bound to loopback with\n`OBSCURA_CDP_TOKEN` and `--allow-file-access`. Obscura uses that flag for both\nCDP file uploads and `file://` navigation. Solomon validates upload paths\nagainst the workspace as usual and opens an upload CDP session only when the\ntool is called.\n\n| `web_search_engine` | Required `config.toml` | Notes |\n|--------------------|-------------------------|--------|\n| **`duckduckgo`** (default) | None | HTML results; no API key. |\n| **`internal`** | Internal Exa/Parallel MCP entries; official CloakBrowser installed by the standard installer | Alternates Exa and Parallel, retries the other backend on failure, and uses native CloakBrowser as the final fallback. Parallel search uses an atomic objective plus unquoted keyword queries of 3-6 words, and `site:` only with a bare domain. Parallel fetch is for a known URL, with an objective of at most 200 characters. No provider key is embedded in Solomon. |\n| **`searxng`** | **`web_search_base_url`** | Your SearxNG instance only; no public pool. Per-call **`extras.baseURL`** overrides. |\n| **`googlepse`** | **`web_search_api_key`** + **`web_search_cx`** | [Programmable Search Engine](https://developers.google.com/custom-search/v1/overview). **`maxResults`** capped at **10**. |\n| **`brave`** | **`web_search_api_key`** | Brave subscription token. Optional **`extras.apiKey`** per call. |\n| **`bing`** | **`web_search_api_key`** | Bing Web Search. Optional **`extras.endpoint`** on the tool call only (default in [`bing.go`](../../internal/search/bing.go)); no TOML mapping for endpoint. |\n\nExample snippets:\n\n```toml\nweb_search_engine = "duckduckgo"\n\nweb_search_engine = "internal"\n\nweb_search_engine = "searxng"\nweb_search_base_url = "https://search.example.net"\n\nweb_search_engine = "googlepse"\nweb_search_api_key = "YOUR_API_KEY"\nweb_search_cx = "YOUR_SEARCH_ENGINE_ID"\n\nweb_search_engine = "brave"\nweb_search_api_key = "YOUR_BRAVE_SUBSCRIPTION_TOKEN"\n\nweb_search_engine = "bing"\nweb_search_api_key = "YOUR_SUBSCRIPTION_KEY"\n```\n\n## Deep research\n\nThe `deepResearch` tool starts a background project-scoped investigation. The\njob combines iterative searches, URL extraction, LLM synthesis, and a final\nHTML report. `researchStatus` reads progress by job id. In the REPL, the same\njobs are managed with `/research`; see [Usage — `/research`](usage-and-commands.md#research).\n\n| Key | Default | Role |\n|-----|---------|------|\n| `research_max_rounds` | `8` | Maximum search/synthesis rounds |\n| `research_max_urls_per_round` | `3` | Maximum new URLs read per round |\n| `research_max_content_chars` | `15000` | Maximum extracted Markdown sent to the LLM per URL |\n| `subagent_timeout_minutes` | `20` | Overall research time budget; the same limit used for nested subagent work |\n\nExample:\n\n```toml\nweb_search_engine = "internal"\nresearch_max_rounds = 8\nresearch_max_urls_per_round = 3\nresearch_max_content_chars = 15000\n```\n\nResearch requires a persisted project session and cannot be started from\n`solomon temp exec` or `/temp`. The internal web backend is configured through\nthe host-managed Exa/Parallel entries in `mcp.json`; no API key is placed in a\nSolomon build. The standard installer also provisions the native CloakBrowser\nfallback. Architecture and persistence details: [Deep research](../architecture/research.md).\n\n## Web fetch (`fetchWeb`)\n\nThe optional `[web_fetch]` table controls the legacy HTTP fetcher. When\n`web_search_engine = "internal"`, Exa/Parallel MCP fetch adapters and the\nnative CloakBrowser fallback are selected instead, while these settings still\ndescribe the HTTP compatibility path.\n\n| Key | Default | Role |\n|-----|---------|------|\n| `user_agent` | HTTP client default | Request `User-Agent` header |\n| `accept_language` | `en-US,en;q=0.9` | Request `Accept-Language` header |\n| `blocked_domains` | `[]` | Lowercase domains that are refused before the request |\n| `max_redirects` | `10` (cap `30`) | Maximum redirects followed by the legacy fetcher |\n\nExample:\n\n```toml\n[web_fetch]\nuser_agent = "Solomon/2026"\naccept_language = "en-US,en;q=0.9"\nblocked_domains = ["example.invalid"]\nmax_redirects = 10\n```\n\n## MCP configuration file\n\nPath: `~/.solomon/mcp.json`, or the file in `SOLOMON_MCP_CONFIG`. If missing, Solomon starts without MCP servers.\n\nIn **agent** mode, connected MCP tools are deferred through `orchestrate`. Use `searchTools` to discover their descriptions and argument schemas, then call them as `sdk.mcp.<tool>(intent, args)`; MCP resources and prompts remain host-managed through the MCP manager.\n\nFull schema, JSON example, and runtime behavior: [MCP integration](../architecture/mcp-integration.md).\n\n## See also\n\n- [Usage and commands](usage-and-commands.md)\n- [Data layout](data-layout.md)\n- [Startup and CLI](../architecture/startup-and-cli.md) — first-run wizard\n\n### Settings tool\n\nThe native `settings` tool is available in agent and chat modes. Ask Solomon to\nread settings or change a supported preference without editing `config.toml`.\n`action: "read"` returns persisted values and an explicit catalog of supported\nkeys, types, ranges and enum values. A null value means the default is in use.\n\nTo change one setting, use `action: "update"`, `key`, `value`, and `expected`\n(the value returned by the last read), together with the required `intent`.\nThe tool rejects unknown arguments, unsupported keys, incorrect types, invalid\nranges and stale expected values before writing. It reloads under the config\nlock and saves atomically, preserving unrelated settings. Successful updates\nrecord the setting name, before/after values and tool correlation in the\napplication log; the normal tool log also records calls and failures.\n\nSupported preferences include response language, user name, reasoning effort,\nfast mode, thinking/usage display, anonymization, automatic updates, subagent\ntimeout, response/compaction token limits and research limits. Providers,\ncredentials and advanced configuration are deliberately excluded.\n\nSuccessful changes automatically reload the supported preferences in the active\nsession, including the compaction threshold and the Cursor backend configuration.\nThe next model request uses the new values; requests and background jobs already\nin progress retain their previous configuration. No restart is required.\nProvider, model and service configuration remain unchanged by this reload.\nIf live reload fails after persistence, the tool explicitly reports\n`persisted: true`, `applied: false` and an error instead of claiming success.\nThe tool validates changes but cannot guarantee that a model chooses the right\npreference; it should be used only for changes requested by the user.\n'})))()}var Be;function Ve(){return(Ve=e((()=>{Be=`# Data layout

Solomon stores user data outside the repository under \`~/.solomon\`. Project-scoped data is keyed by the canonical working directory and grouped under a stable project id ([\`project.Resolve\`](../../internal/project/project.go)).

\`\`\`mermaid
flowchart LR
  home["~/.solomon/<br/><small>Solomon user data root</small>"]

  config["config.toml<br/><small>providers, model, user name,<br/>reasoning, language, logging,<br/>token caps, compaction,<br/>[tools] legacy XML</small>"]
  mcpConfig["mcp.json<br/><small>optional MCP servers</small>"]
  cloakDir["cloakbrowser/<br/><small>official npm wrapper + browser cache</small>"]
  webUsage["websearch-usage.json<br/><small>monthly Exa/Parallel balance</small>"]
  projectMap["projectsId.json<br/><small>canonical root -> 64-char id</small>"]
  logs["logs/<br/><small>file logs, 7-day retention</small>"]
  exported["exported/<br/><small>/export markdown by date</small>"]
  exportFile["YYYY-MM-DD/*.md"]
  globalSkillsDir["skills/<br/><small>global skill files</small>"]
  globalAgents["AGENTS.md<br/><small>global agent instructions</small>"]
  globalRules["rules/<br/><small>rule_NN.txt custom rules</small>"]
  promptTemplates["prompts/templates/<br/><small>*.tmpl system prompts</small>"]
  subagents["subagents/<br/><small>scheduled subagents + active registry</small>"]
  scheduledSubagent["<subchat-id>.json"]
  activeSubagents["activeSubagents.json"]
  skillsRegistry["skills.json<br/><small>global + per-project registry</small>"]

  projects["projects/<br/><small>per-project partitions</small>"]
  projectNode["&lt;project-id&gt;/"]
  chats["chats/<br/><small>session JSON</small>"]
  chatFile["*.json"]
  research["research/<br/><small>deep research records and reports</small>"]
  researchJob["&lt;slug&gt;.json"]
  researchReport["&lt;slug&gt;.html"]
  subchats["subchats/"]
  subchatFile["*.json"]
  plans["plans/<br/><small>plan markdown</small>"]
  planFile["*.md"]
  temp["temp/<br/><small>tool output spill (until last process exits)</small>"]
  tempQueue["temp.txt<br/><small>deferred temp cleanup queue</small>"]
  projectSkills["skills/"]
  projectRules["rules/<br/><small>project rule_NN.txt</small>"]

  repoAgents["&lt;workspace&gt;/AGENTS.md<br/><small>repo instructions (optional)</small>"]
  repoSubAgents["&lt;workspace&gt;/.../AGENTS.md<br/><small>subdir instructions (on activation)</small>"]

  workspaceRoot["&lt;workspace&gt;/.solomon/"]
  workspaceSkills["skills/"]
  localMirror["skills.json"]
  localFiles["..."]

  home --> config
  home --> mcpConfig
  home --> cloakDir
  home --> webUsage
  home --> projectMap
  home --> logs
  home --> exported
  exported --> exportFile
  home --> tempQueue
  home --> globalSkillsDir
  home --> globalAgents
  home --> globalRules
  home --> promptTemplates
  home --> subagents
  subagents --> scheduledSubagent
  subagents --> activeSubagents
  home --> skillsRegistry
  home --> projects
  projects --> projectNode
  projectNode --> chats
  chats --> chatFile
  chats --> subchats
  subchats --> subchatFile
  projectNode --> research
  research --> researchJob
  research --> researchReport
  projectNode --> plans
  plans --> planFile
  projectNode --> temp
  projectNode --> projectSkills
  projectNode --> projectRules

  workspaceRoot --> workspaceSkills
  workspaceSkills --> localMirror
  workspaceSkills --> localFiles

  classDef folder fill:#eef6ff,stroke:#5b8def,color:#102a43
  classDef file fill:#fff7e6,stroke:#d9822b,color:#3d2b1f
  class home,logs,exported,cloakDir,globalSkillsDir,globalRules,promptTemplates,subagents,projects,projectNode,chats,research,subchats,plans,temp,projectSkills,projectRules,workspaceRoot,workspaceSkills folder
  class config,mcpConfig,webUsage,projectMap,skillsRegistry,tempQueue,chatFile,researchJob,researchReport,subchatFile,scheduledSubagent,activeSubagents,planFile,exportFile,localMirror,localFiles,globalAgents,repoAgents,repoSubAgents file
\`\`\`

## Session files

Chat sessions live under \`projects/<project-id>/chats/*.json\`. Each file holds session id, title, timestamps, messages, tool calls, checkpoint fields, token usage, image references, and \`activated_instruction_dirs\` (subdirectory instruction paths active for that chat). Legacy tool settings are **not** stored per session — they live in global \`config.toml\` under \`[tools]\`. Old session JSON may still contain a deprecated \`legacy_tools\` field; it is ignored on load. See [Sessions and storage](../architecture/sessions-and-storage.md).

## Deep research files

Deep research jobs live under \`projects/<project-id>/research/\`. Each job has a
\`<slug>.json\` record containing status, phase, checkpoints, findings,
URL-attempt metadata, provider statistics, and (when available) the HTML
path. Completed jobs also have a matching \`<slug>.html\` report. The
terminal and GUI read this same project-scoped store; there is no separate GUI
copy. See [Deep research](../architecture/research.md).

The internal Exa/Parallel router stores its cross-process monthly scheduler
state in \`~/.solomon/websearch-usage.json\` with mode \`0600\`; a sibling lock
file coordinates concurrent Solomon processes. Counts reset automatically at
the next UTC month.

## Local server runtime

The detached local server writes lifecycle state to \`~/.solomon/run/server/state.json\` and its stdout/stderr log to \`~/.solomon/logs/server/server.log\`. The state file contains process metadata (including the dev-mode Vite process-group leader PID) and the server URLs advertised for loopback, local-network and Tailscale interfaces; it contains no configuration or user content and is removed after a graceful \`solomon server stop\`. See [Local server](../architecture/server.md).

## Subagent files

Project subagent transcripts live under \`projects/<project-id>/chats/subchats/<subchat-id>.json\`. Scheduled subagents use \`~/.solomon/subagents/<subchat-id>.json\`. Both contain the nested messages and lifecycle metadata such as title, parent linkage, status, selected role, and reasoning effort. \`~/.solomon/subagents/activeSubagents.json\` is a small active-run registry used for background cancellation and startup reconciliation; it does not contain the transcript. See [Subagent persistence and lifecycle](../architecture/sessions-and-storage.md#subagent-persistence-and-lifecycle).

## Exported chats (\`/export\`)

Markdown exports from \`/export\` live under \`~/.solomon/exported/{YYYY-MM-DD}/{basename}.md\` by default, or under \`[export].path\` with the same date subdirectory layout. Files are self-contained transcripts (metadata header, readable message body, optional \`## Images\` appendix with base64 data URIs). Re-exporting the same chat on the same day creates \`{basename}-1.md\`, \`{basename}-2.md\`, … Solomon does not maintain a separate export index — “already exported today” checks scan for matching basenames in that date folder. Details: [Usage and commands — \`/export\`](usage-and-commands.md#export-chat-transcript).

## Project instructions and custom rules

| What | Where |
|------|--------|
| Global instructions | \`~/.solomon/AGENTS.md\` |
| Global custom rules | \`~/.solomon/rules/rule_NN.txt\` |
| Project custom rules | \`~/.solomon/projects/<project-id>/rules/rule_NN.txt\` |
| Repository instructions | \`<workspace>/AGENTS.md\` (or \`CLAUDE.md\` / \`GEMINI.md\` fallback in the same directory) |
| Subdirectory instructions | \`<workspace>/<subdir>/AGENTS.md\` (loaded into the prompt only after tool-driven activation in that session) |

Rules vs architectural instruction files: [Project instructions](project-instructions.md).

## Plans

Plan documents created through plan-mode tools are stored under \`projects/<project-id>/plans/*.md\`.

## Tool output spill (\`temp/\`)

When a tool result exceeds \`[tool_output]\` limits (defaults in config), Solomon writes the full payload under \`projects/<project-id>/temp/\` and returns a \`---TRUNCATED---\` block with \`full output at <path>\` in the tool result. Files in \`temp/\` are deleted when the **last** Solomon process exits; if other instances are still running, the project id is queued in \`~/.solomon/temp.txt\` until then. After a restart with no spill files left, use \`readFile\` with line ranges or re-run the tool. See [Agent turn pipeline](../architecture/agent-turn-pipeline.md#tool-output-limits).

## Skills

- Global (\`/add ... global\` or default): \`~/.solomon/skills/\` + \`skills.json\`
- Per project (\`/add ... project\`): \`projects/<project-id>/skills/\`
- Per workspace (\`/add ... local\`): \`<workspace>/.solomon/skills/\` with local \`skills.json\` mirror

npm \`skills add\` stages under \`~/.agents/skills/\`; Solomon copies into the scope above and removes npm cwd side-effects (\`.agents/\`, \`skills-lock.json\`) after a successful install.

Registry and install paths: [Skills and slash](../architecture/skills-and-slash.md). User guide: [Installing skills](usage-and-commands.md#installing-skills).

## Prompt templates

System prompt templates are installed under \`~/.solomon/prompts/templates/\` (\`*.tmpl\`). Accepted edits are tracked by SHA256 in \`config.toml\` under \`[prompt_templates]\`. See [Configuration — prompt_templates](configuration.md#prompt_templates-system-prompt-templates).

## See also

- [Configuration](configuration.md)
- [Project instructions](project-instructions.md)
- [Sessions and storage](../architecture/sessions-and-storage.md)
- [Checkpoints](../architecture/checkpoints.md)
`})))()}var He;function Ue(){return(Ue=e((()=>{He=`# Visual media artifacts in terminal output

Solomon renders static media previews with a single in-house fractional-block
renderer. Each terminal cell selects the best horizontal or vertical eighth
strip and two colors from a fixed repertoire of 17 shapes. RGB 24-bit output
falls back to ANSI 256; monochrome uses the same block geometry. Other render
modes and mixes have been removed.

Preview characters are presentation only. The original media path is printed
underneath, and the image remains available at its full resolution. Rendered
characters never replace files, chat content, or model/tool JSON.

## Try a local image

\`\`\`sh
solomon image picture.png
solomon image --width 100 --color truecolor picture.jpg
solomon image --color 256 --background ffffff transparent.png
solomon image --preview poster.png movie.mp4
\`\`\`

Put options before the filename. This command needs no provider credentials,
configuration, desktop setup, or running daemon. \`--help\` lists all options.
There is no render-mode selector.

\`--width\` and \`--height\` bound the output in terminal cells, preserving image
proportions with \`--cell-aspect\` (default 0.5). The original path follows the
preview. Explicit \`--color truecolor\` or \`--color 256\` can write colored output
to a file; \`auto\` emits plain output in pipes.

## Integrated artifact output

Human-readable terminal runs recognize:

- Image attachments returned by tools, including \`readFile\` through
  \`orchestrate\`.
- Native MCP image blocks and image blobs in embedded MCP resources.
- Explicit image, GIF or video artifact objects in tool results, including
  structured MCP output and JSON text blocks.
- Local visual-media Markdown links in assistant responses, after streaming
  completes. Remote URLs and code fences are skipped.

For example, a tool can return:

\`\`\`json
{
  "type": "video",
  "path": "/project/output/clip.mp4",
  "preview_path": "/project/output/poster.png"
}
\`\`\`

The original type can be \`image\`, \`gif\`, or \`video\`. \`previewPath\`,
\`thumbnail_path\`, \`thumbnailPath\`, \`poster_path\`, and \`posterPath\` are accepted
as aliases. Known media filenames can also be inferred from \`path\`, \`file_path\`,
\`filePath\` or \`output_path\`. File resource links must use local \`file:\` URIs.
Media objects can be nested in \`artifacts\`, \`media\`, \`structuredContent\`,
\`content\`, \`result\`, \`results\`, \`data\`, or \`output\`.

Image and GIF objects can omit the poster path. A video without a supplied
poster retains its original path and has no preview. Solomon does not invoke
FFmpeg, decode videos, download remote media, or extract embedded video posters.

## Saving and replay

Previews are captured before tool text truncation and before the WASM boundary.
An \`orchestrate\` script does not need to print media metadata for its returned
artifacts to appear. Saved snapshot bytes keep previews available after an
original or poster is edited or deleted. The original path is retained;
preview capture does not back up an entire video file.

Native binary MCP images are saved as content-addressed originals under
\`~/.solomon/media/\` (or \`$SOLOMON_HOME/media/\`). Their textual tool results contain
file metadata, not base64. Repeated identical originals reuse the same path.
Unsupported images keep their saved original even when a preview cannot be
rendered.

Assistant-link snapshots are stored separately from provider input images.
Automatic local-artifact snapshots and video posters are marked as presentation
only and are not sent to the model. Explicit \`readFile\` images and native MCP
image content remain normal vision inputs. GIF vision inputs contain only the
first frame encoded as PNG; the original GIF file remains intact.

The saved project root keeps relative media links resolvable during replay.
JSON/JSONL machine output never receives preview rows or ANSI escapes.

## Terminal settings

\`\`\`sh
export SOLOMON_IMAGE_COLOR=auto       # auto, truecolor, 256, none
export SOLOMON_IMAGE_PREVIEW=off      # disable automatic previews
\`\`\`

Automatic previews require a terminal output descriptor. Captured logs retain
media paths but omit preview rows and ANSI. \`NO_COLOR\`, \`CLICOLOR=0\`, and
\`TERM=dumb\` are respected. In \`auto\`, \`COLORTERM=truecolor\`/\`24bit\` or a \`TERM\`
containing \`direct\` selects RGB; other terminals fall back to the stable
256-color cube/grayscale ramp. Detection is best effort; an explicit color
override is available. Captures and \`NO_COLOR\` still disable automatic colors.

A monospace font containing the Block Elements glyphs is required. The terminal
font can introduce small differences from ideal geometry; text inside a small
preview is not reliably readable.

## Implementation and limits

The renderer adds no module dependencies. It samples each cell on an 8×8 grid,
composes transparency before filtering, and scores candidates after RGB rounding
or ANSI-256 conversion. Samples live in a circular window. Finished rows are
emitted immediately from top to bottom, without sleeps or cursor repositioning.
Input decoding precedes progressive rendering.

The core uses standard-library PNG, JPEG and first-frame GIF decoding. The
application also registers its existing WebP decoder. Other media types retain
their original path but may require a supplied supported poster. SVG and video
rasterization are not provided.

Inputs are limited to 32 MiB and 32 million logical pixels. Automatic path-based artifact capture
is bounded to eight previews and a combined 32 MiB of snapshot bytes per collection.
Native MCP image blocks use the same limits per tool result; explicit vision reads
retain their existing attachment behavior.
\`readFile\` retains its existing 5 MiB input limit. Output is bounded to 240 columns
and 160 rows; automatic previews fit the terminal up to 120 columns and 40 rows.
Preview failures leave the original path available and do not fail the turn.
`})))()}var We;function Ge(){return(Ge=e((()=>{We=`# Installation and PATH

How to install Solomon and ensure \`solomon\` is on your shell \`PATH\`.

## Requirements

- [Go](https://go.dev/) **1.27.3+** ([\`go.mod\`](../../go.mod))
- Node.js **22+** and npm for the native CloakBrowser fallback (the standard installer ensures them)
- Network access for \`go install\` or the install script
- Desktop runtime: WebView2 on Windows; GTK3 and WebKit2GTK 4.1 on Linux.
  macOS uses the system WebKit runtime. The Linux installers automatically install
  missing desktop libraries on Ubuntu/Debian (including Mint and Pop!_OS),
  Fedora, Arch/Manjaro and openSUSE, provided the enabled repositories offer
  WebKitGTK 4.1. Source builds also install the development packages. Installing
  system packages may require \`sudo\` authorization. Manual \`go install\` does
  not install desktop libraries.

The standard installer also installs the official CloakBrowser npm wrapper and
its public browser build under \`~/.solomon/cloakbrowser\` (roughly a few hundred
megabytes), adds the no-key Exa and Parallel internal entries to
\`~/.solomon/mcp.json\`, and defaults \`web_search_engine\` to \`internal\`. It also
persists the stable server port in \`config.toml\`, taking
\`SOLOMON_SERVER_PORT\` (or a project \`.env\` value) when provided. No API key is
required. A manual \`go install\` only installs
Solomon; run the following separately if you want the \`internal\` web backend:

\`\`\`bash
mkdir -p "$HOME/.solomon/cloakbrowser"
cd "$HOME/.solomon/cloakbrowser"
npm install --ignore-scripts --no-audit --no-fund cloakbrowser playwright-core
CLOAKBROWSER_CACHE_DIR="$PWD/cache" npx --no-install cloakbrowser install
\`\`\`

## Install script (recommended)

Installs Go **1.27.3+** and Node.js **22+** if needed, ensures \`make\` is available, configures your shell \`PATH\`, installs Solomon, and provisions the official CloakBrowser fallback.

On macOS, missing Node.js/npm and \`make\` are installed through Homebrew. At the start of every macOS installation, the installer detects Homebrew in the standard Apple Silicon and Intel locations, or runs its official installer if missing, even when the other dependencies are already available. Homebrew may require administrator credentials and Xcode Command Line Tools; if its setup fails, resolve the reported error and rerun the Solomon installer. The installed Node runtime is added to the current and future shell PATH without forcing links or using MacPorts.

**macOS / Linux:**

\`\`\`bash
curl -fsSL https://raw.githubusercontent.com/SAPPHIR3-ROS3/Solomon/main/scripts/install.sh | bash
\`\`\`

From a clone: \`./scripts/install.sh\`

**Windows (PowerShell):**

\`\`\`powershell
irm https://raw.githubusercontent.com/SAPPHIR3-ROS3/Solomon/main/scripts/install.ps1 | iex
\`\`\`

From a clone: \`powershell -ExecutionPolicy Bypass -File .\\scripts\\install.ps1\`

The online installer sets the execution policy bypass automatically for the
current PowerShell process; it does not change the user or machine policy.
For a local script, use the \`-ExecutionPolicy Bypass -File\` command above:
a blocked \`.ps1\` cannot change its own policy before it starts.
The installer refreshes the current process PATH after installing GNU Make,
so installation continues in the same terminal.

On Windows, the installer extends the npm wrapper's fixed browser download
timeout to 60 minutes per server and retries a failed browser installation up
to three times. This changes only the installed wrapper's download timeout;
its integrity checks and extraction remain in place. If installation still
fails, check the connection and rerun the same install command. Already prepared
dependencies are reused.

Installers print the current installation stage. On failure, they report the
stage, operation, command/location, original error or exit code, and suggested
next checks. External tools keep their original output visible: for example,
a download timeout, an HTTP error, a checksum mismatch and a permission error
are reported separately. Keep the output immediately before the final
\`[install] FAILED\` message when reporting an installation problem.

Reload the terminal, then run \`solomon version\`.

All installation methods produce the same CLI and native desktop application.
The first normal CLI launch (including \`solomon version\`, \`solomon init\`, or
\`solomon desktop\`) downloads the desktop asset for the CLI's release and CPU,
checks its checksum, and registers it with the OS. Standard installers perform
this step automatically through \`solomon init\`; \`go install\` users need only
run Solomon normally. No separate GUI installation command is required.

Windows gets a Start menu entry and an **Installed apps** registration. Linux
gets an application menu entry and icon. macOS gets \`~/Applications/Solomon.app\`
registered with Launch Services. \`solomon desktop\` opens the native GUI and
starts its local server automatically.

Subsequent launches use the installed GUI without network access. Updating
the CLI to another release refreshes the GUI on its next launch. Development
builds reuse an existing local GUI, or resolve the latest release when missing.
Help and internal server/worker processes do not trigger installation.

\`solomon desktop install [release-tag]\` remains available to reinstall manually.
From a checkout, \`make desktop-install\` builds and installs the local GUI through
the same coordinated runtime handoff as \`make hot-install\` on all three platforms.

## \`go install\` (manual)

\`\`\`bash
go install github.com/SAPPHIR3-ROS3/Solomon/v2026/cmd/solomon@latest
\`\`\`

Pin a [release tag](https://github.com/SAPPHIR3-ROS3/Solomon/tags): \`@v2026.527.2\`

If \`solomon\` is not found after install, the binary is in \`$(go env GOBIN)\` when \`GOBIN\` is set, otherwise \`$(go env GOPATH)/bin\` — see [Binary location](#binary-location) below.

## Build from a clone

\`\`\`bash
git clone https://github.com/SAPPHIR3-ROS3/Solomon.git
cd Solomon
make build
\`\`\`

Produces \`./solomon\` (Unix/macOS) or \`./solomon.exe\` (Windows). Release workflow and CI checks: [Building and releases](../development/building-and-releases.md).

For GUI development from a clone, \`make hot-install\` verifies the locked npm
dependencies for \`gui\` and installs them when they are missing or incomplete.
It prepares the CLI, native desktop and dependencies before stopping the server,
then verifies the replacement and reopens native clients. It preserves the prior
server mode and port on all platforms, or uses development mode for a first
installation. Failed deployment restores the previous installation. To run only that
dependency check, use \`make gui-deps\`.

Use \`solomon upgrade\` to update an active release installation. Standalone release
installers require Solomon to be closed; they do not replace files underneath
active clients. Downloads require a matching release checksum.

Updates from the app, \`solomon upgrade\`, \`/upgrade\`, and startup autoupdate use
precompiled release binaries; they do not need Go to be installed or upgraded.
For split installations, the coordinator verifies both CLI and desktop before
stopping clients, then restores both if deployment or restart fails. The Go
requirement above applies when building from source and to the installer setup.

## Verify install

\`\`\`bash
solomon version
\`\`\`

## Binary location

\`go install\` places the binary in \`$(go env GOBIN)\` when \`GOBIN\` is set; otherwise it uses \`$(go env GOPATH)/bin\` — by default \`~/go/bin\` on macOS and Linux, and \`%USERPROFILE%\\go\\bin\` on Windows. Go does **not** add this directory to your PATH automatically.

**Check that the binary exists:**

\`\`\`bash
# macOS / Linux
ls "$(go env GOPATH)/bin/solomon"
\`\`\`

\`\`\`powershell
# Windows (PowerShell)
Test-Path "$(go env GOPATH)\\bin\\solomon.exe"
\`\`\`

If the file is there but \`solomon\` is not found, configure PATH below.

## macOS / Linux

**zsh** (default on macOS) — add to \`~/.zshrc\`:

\`\`\`bash
export PATH="$PATH:$(go env GOPATH)/bin"
\`\`\`

Or append in one step:

\`\`\`bash
echo 'export PATH="$PATH:$(go env GOPATH)/bin"' >> ~/.zshrc
source ~/.zshrc
\`\`\`

**bash** — add to \`~/.bashrc\`:

\`\`\`bash
export PATH="$PATH:$(go env GOPATH)/bin"
\`\`\`

Or append in one step:

\`\`\`bash
echo 'export PATH="$PATH:$(go env GOPATH)/bin"' >> ~/.bashrc
source ~/.bashrc
\`\`\`

**fish** — add to \`~/.config/fish/config.fish\`:

\`\`\`fish
fish_add_path (go env GOPATH)/bin
\`\`\`

Verify: \`which solomon\` then \`solomon version\`.

## Windows

**PowerShell profile** — add to \`$PROFILE\` (run \`notepad $PROFILE\` if the file does not exist yet):

\`\`\`powershell
$env:Path += ";$(go env GOPATH)\\bin"
\`\`\`

**Current session only** (PowerShell):

\`\`\`powershell
$env:Path += ";$(go env GOPATH)\\bin"
\`\`\`

**Permanent user PATH** (PowerShell, no profile file):

\`\`\`powershell
[Environment]::SetEnvironmentVariable("Path", $env:Path + ";$(go env GOPATH)\\bin", "User")
\`\`\`

Restart the terminal, then run \`solomon version\`.

## Alternative: set \`GOBIN\`

If you already have a directory on your PATH (e.g. \`~/.local/bin\` on macOS/Linux), you can tell Go to install binaries there instead:

\`\`\`bash
go env -w GOBIN="$HOME/.local/bin"
go install github.com/SAPPHIR3-ROS3/Solomon/v2026/cmd/solomon@latest
\`\`\`

On Windows, use a path already on your PATH (e.g. \`%USERPROFILE%\\.local\\bin\`) and set \`GOBIN\` accordingly before re-running \`go install\`.

## See also

- [Quickstart](usage-and-commands.md#quickstart)
- [Building and releases](../development/building-and-releases.md)
- [Overview](../architecture/overview.md)
`})))()}var Ke;function qe(){return(qe=e((()=>{Ke=`# Interfaccia e terminale

Solomon espone alcune funzioni nella GUI e altre nel terminale. Questa pagina indica dove trovare ogni operazione, evitando di confondere una funzione già disponibile con una ancora prevista.

## Legenda

| Indicazione | Significato |
| --- | --- |
| GUI | Disponibile nell'interfaccia grafica web o desktop |
| Terminale | Disponibile nella REPL o nei comandi \`solomon\` |
| Condivisa | Disponibile su entrambe le superfici, con un flusso diverso |
| Prevista | Parte del modello del progetto, ma non ancora esposta in quella superficie |

## Mappa delle funzioni

| Funzione | GUI | Terminale | Dove cercarla |
| --- | --- | --- | --- |
| Aprire un progetto e vedere le chat | GUI | Condivisa | Side panel; \`/new\`, \`/resume\` |
| Creare una chat | GUI | Condivisa | New chat; \`/new\` |
| Selezionare provider e modello | GUI | Condivisa | Model picker; \`/models\` |
| Collegare un provider | Prevista | Terminale | \`/connect\`, \`/onboard\` o \`config.toml\` |
| Cambiare reasoning della chat principale | GUI | Condivisa | Controllo reasoning nella Home; \`/reasoning\` |
| Cambiare reasoning predefinito dei subagent | Prevista | Terminale | \`/reasoning subagent high\`; \`/reasoning subagent reset\` ripristina il default |
| Attivare fast mode | Prevista | Terminale | \`/fast\` |
| Cambiare lingua delle risposte | Prevista | Terminale | \`/language\` |
| Mostrare reasoning e statistiche | GUI | Terminale | Transcript delle chat persistite; \`/thinking\`, \`/stats\` |
| Esplorare file del progetto | GUI | Condivisa | File explorer; \`find\`, \`readFile\`, \`shell\` |
| Cambiare branch o worktree | GUI | Condivisa | Controlli della Home; comandi \`git\` nel terminale |
| Aprire un terminale del progetto | GUI | Terminale | Terminal panel; PTY supervisionato dal daemon |
| Visualizzare deep research | GUI | Condivisa | Tab Deep research nella Home; \`/research\` e gli strumenti \`deepResearch\` / \`researchStatus\` nel terminale |
| Modificare rules, prompt, skills e subagents | GUI | Condivisa | Customization; \`/rules\`, \`/add\`, \`/remove\`, \`/instructions\` |
| Configurare MCP | Prevista | Terminale | \`~/.solomon/mcp.json\`, \`/mcp\` |
| Cercare nella documentazione Solomon | GUI | Condivisa | Sezione Docs in \`/settings\`; \`/docs <query>\` e \`docsRetrieval\` |
| Impostazioni di chat, modelli e documentazione | GUI | Condivisa | \`/settings\`; sezione \`[gui]\` |
| Esportare una chat in Markdown | Prevista | Terminale | \`/export\` |
| Configurare retry e timeout API | Prevista | Terminale | \`config.toml\`, sezione \`[api_resilience]\` |
| Aggiornare Solomon | GUI | Condivisa | Pulsante Update nel footer del pannello delle chat; \`/update\`, \`/upgrade\`, \`/autoupdate\` |

## GUI

La GUI è pensata per le operazioni visuali e contestuali:

- progetti, chat, file e worktree correnti;
- selezione del modello e del reasoning durante la composizione;
- terminale integrato;
- cataloghi di customization;
- ricerca e lettura visuale della documentazione;
- elenco dei job di Deep research e apertura dei report HTML;
- impostazioni che non richiedono di conoscere TOML, percorsi locali o comandi.

Le impostazioni si aprono dal side panel all'indirizzo \`/settings\`. Chat, modelli e documentazione restano sezioni di quella stessa pagina, senza un indirizzo separato. Il pulsante Back torna alla home su \`/\`.

Le chat persistite vengono lette e aggiornate dal daemon locale: la selezione nella sidebar apre la sessione Solomon esistente, il primo invio in un nuovo progetto crea la sessione e il turno viene trasmesso alla GUI con eventi incrementali. Se la GUI viene ricaricata durante un turno, il daemon continua l'esecuzione e la GUI si riaggancia alla sessione tramite replay degli eventi.

La sezione Docs, dentro \`/settings\`, carica i file Markdown inclusi nella cartella \`docs/\` e li rende navigabili e leggibili senza uscire dall'applicazione.

Nell'app desktop i link web e gli indirizzi email si aprono con l'applicazione predefinita del sistema. Puoi selezionare e copiare il testo della chat, incluso il ragionamento, senza richiuderlo durante la selezione. Il menu del tasto destro permette di copiare il testo selezionato e incollare nei campi di input; restano disponibili le scorciatoie standard e i pulsanti per copiare messaggi interi e blocchi di codice.

Quando è disponibile una nuova release, nel footer del pannello delle chat, tra il nome utente e le impostazioni, compare il pulsante con l'icona del razzo. Il tooltip **Download update** indica che il primo clic scarica la release e ne verifica l'integrità mantenendo aperta la GUI. Quando il download è pronto, il tooltip diventa **Restart to update**: il secondo clic installa la release e riavvia il daemon e i client desktop; la GUI web si riconnette e si ricarica quando il daemon torna disponibile. Il riavvio interrompe i turni e i comandi di terminale in corso, quindi avvialo quando sei pronto. Gli errori vengono mostrati sopra il pulsante e consentono di riprovare.

Il pulsante della GUI compare solo quando la release pubblicata supera la versione base locale: una build \`v2026.1011.2-dev-…\` non segnala la release \`v2026.1011.2\` come aggiornamento. Una release successiva resta installabile anche sopra una build locale modificata. \`/upgrade\` e \`solomon upgrade\` consentono inoltre di sostituire esplicitamente una build \`dev\` o \`dirty\` con la release ufficiale della stessa versione. I sorgenti locali vengono conservati. L'aggiornamento automatico mantiene invece la protezione delle build modificate, più recenti o non verificabili. Gli aggiornamenti conservano la modalità del server e la directory della GUI in modalità dev. Ricompilare e installare dal repository produce una build locale con suffisso \`dev\`, commit e indicatore \`dirty\` quando necessario. Make sceglie il tag di base più recente tra i tag locali e la versione del binario installato; per le installazioni consulta anche l'ultima release pubblicata. Se la rete non è disponibile, usa le informazioni locali. Una hot-install non torna quindi a un vecchio tag antenato del checkout dopo aver installato una release più recente. Il commit mostrato continua a identificare i sorgenti compilati; la build locale non viene presentata come una release ufficiale.

## Transcript osservabile nella GUI

La GUI usa una superficie di transcript condivisa per le chat reali. Il renderer è in [\`gui/src/chat/ChatView.tsx\`](../../gui/src/chat/ChatView.tsx) e riceve i messaggi e gli eventi streaming dal client collegato al daemon.

La superficie mostra:

- reasoning collassabile, con il relativo \`thought for\`;
- statistiche del turno dell'assistente nel popup informativo;
- tool call con stato, icona, intent, comando e risultato;
- un checkpoint dedicato a ogni tool call, oltre ai checkpoint dei messaggi;
- anteprima della prima riga del risultato, con \`...\` cliccabile per espandere l'output completo;
- catena di tool call inizialmente contratta per singola card;
- controllo \`Collapse tool calls\` che sostituisce la catena con una sola cella \`Show N tool calls\`; i checkpoint contratti mostrano \`[#start]...[#end]\`, oppure \`[#start][#end]\` quando le tool call sono esattamente due.

### Convenzioni delle tool card

La riga di intent resta sempre separata dalla resa del tool. Aprendo una card, il contenuto segue la sintassi del terminale e mantiene i parametri leggibili:

- \`shell\`, \`readFile\`, \`listDir\` e \`tree\` mostrano il comando o il percorso sulla riga \`Tool:\`;
- \`find\` mostra la modalità e i parametri indentati, con un risultato iniziale a conteggio che può essere aperto per vedere gli elementi;
- \`editFile\` e \`editPlan\` mostrano rename, delete o diff in blocchi old/new espandibili;
- i plan tool mostrano i parametri sulla seconda riga; \`todoList\` parte dal riepilogo dei todo e apre la lista con quelli completati per primi;
- \`deletePlan\` mostra il nome del piano in rosso e non mostra un risultato aggiuntivo se l’operazione riesce;
- \`fetchWeb\` mostra URL e \`timeout\` su righe separate e nasconde il risultato in caso di successo;
- \`webSearch\` mostra la query sulla riga \`Tool:\`, i parametri indentati e gli oggetti \`extras\` come JSON formattato;
- durante un tool in esecuzione, il pallino animato resta sulla linea verticale della catena, insieme agli altri indicatori di stato.

I risultati che contengono una lista o un output lungo usano una preview cliccabile; l'espansione avviene direttamente sulla card, senza pulsanti aggiuntivi visibili.

Le etichette e i controlli dell'interfaccia sono in inglese anche quando il contenuto della chat è in italiano. Le chat dei progetti seguono il percorso persistito del daemon e condividono lo stesso transcript osservabile.

## Terminale

Il terminale resta la superficie completa per configurazione, automazione e diagnostica. La REPL interattiva (\`solomon\`, oppure \`solomon tui\`) è un client del PTY supervisionato dal daemon; \`solomon exec\` resta invece un comando headless diretto, adatto alle pipeline. In particolare il terminale consente di:

- collegare provider e autenticazioni;
- modificare configurazioni avanzate;
- usare slash command e modalità \`exec\`/\`temp exec\`;
- installare e gestire skills, rules, MCP e subagents;
- esportare conversazioni e controllare aggiornamenti;
- usare gli strumenti agent per shell, file, ricerca web, documentazione e deep research.

Deep research mantiene un solo job store per progetto. La GUI legge i job dal
daemon locale e apre il report HTML; l'avvio, la cancellazione e la ripresa
restano disponibili tramite gli strumenti chat o \`/research\`.

Per la configurazione persistente vedere [Configuration](configuration.md). Per i comandi disponibili vedere [Usage and commands](usage-and-commands.md).

## Regola pratica

Se un'operazione riguarda il contesto visibile del progetto, cercarla prima nella GUI. Se riguarda credenziali, automazione, configurazione globale o diagnostica, usare il terminale. Quando una funzione esiste soltanto nel terminale, la GUI dovrebbe mostrarla come non ancora disponibile invece di lasciare un controllo ambiguo.

## See also

- [Configuration](configuration.md)
- [Usage and commands](usage-and-commands.md)
- [Data layout](data-layout.md)

### Riepilogo delle modifiche nella chat e nel terminale

In **Settings → Chat → File changes** puoi attivare il riepilogo
delle modifiche; nel terminale \`/changes\` alterna la stessa preferenza persistente
(\`show_file_changes\` nel file di configurazione). È attivo per impostazione predefinita.
Le impostazioni della GUI vengono lette dai nuovi processi CLI; \`/changes\`
aggiorna direttamente il terminale corrente.

Dopo i turni che modificano file, la GUI mostra un riquadro con cartelle
espandibili e un pulsante Open diff per i contributi della chat. Nel terminale
Solomon mostra cartelle e file senza sezioni collassate, con aggiunte in verde e rimozioni in rosso. Il riepilogo accumula
solo le modifiche degli strumenti \`editFile\` e \`shell\` di quella chat, inclusi
i richiami tramite \`orchestrate\`, e viene salvato con la chat. Le scritture
Solomon sullo stesso progetto vengono serializzate per separare le chat.
La scansione generale esclude i file ignorati da Git; i percorsi esplicitamente
indicati agli strumenti vengono tracciati anche se ignorati o esterni al progetto.
I file binari sono indicati separatamente. Le cartelle non accessibili non
interrompono il tracciamento. Per i comandi shell vengono riconosciuti i percorsi
letterali, incluse le espansioni delle variabili di ambiente; i percorsi calcolati
dinamicamente fuori dal progetto non sono sempre individuabili. Quando il
progetto è la home o la radice del filesystem, la scansione generale resta
al primo livello; i percorsi indicati al comando vengono comunque controllati.

Un commit eseguito nella chat (anche tramite \`!git commit\`) rimuove dal suo
riepilogo le modifiche committate. Un commit di un'altra chat non azzera questo
riepilogo. I commit parziali mantengono i contributi ancora da committare.
Le scritture effettuate da programmi esterni durante un comando shell non sono
attribuibili con certezza: il tracciamento delimita le operazioni degli strumenti
Solomon e non intercetta le scritture dei singoli processi del sistema operativo.

## Interfacce di rete

In **Settings → Network** puoi scegliere le interfacce utilizzate da Solomon.
La stessa selezione è disponibile nella REPL:

\`\`\`text
/interface
/interface 2 off
/interface 2 on
\`\`\`

\`/interface\` mostra gli indici di sistema delle interfacce, il nome, la selezione
\`on/off\`, lo stato del collegamento e gli indirizzi. Usa il numero mostrato
nell'elenco: gli indici possono cambiare quando un'interfaccia viene ricreata.
La selezione viene salvata per nome in \`~/.solomon/network.json\` (oppure nella
home indicata da \`SOLOMON_HOME\`) ed è condivisa tra terminale e GUI.

La disattivazione impedisce nuove richieste al server sull'indirizzo di
quell'interfaccia, ma non blocca le richieste avviate dall'harness né le loro risposte.
In **Network**, il menu **Harness communication channel** sceglie separatamente
il canale delle connessioni in uscita gestite da Solomon, compresi provider,
ricerca, fetch, autenticazione e aggiornamenti. **Auto**, il valore predefinito,
usa il routing del sistema; è possibile scegliere anche un'interfaccia
disabilitata per l'ingresso. Se il canale scelto non è disponibile, le richieste
falliscono senza ripiegare su un'altra interfaccia. Il loopback resta locale.
Su Linux il canale è vincolato al dispositivo; sugli altri sistemi viene
selezionato l'indirizzo sorgente e il percorso dipende dal sistema.
La risoluzione DNS resta gestita dal resolver di sistema. Programmi esterni,
sidecar, shell e browser mantengono la propria configurazione di rete.

Il loopback resta sempre abilitato: se disattivi l'interfaccia da cui stai
visitando la GUI, riapri Solomon localmente per riattivarla. La selezione non
modifica lo stato delle schede di rete del sistema operativo. Senza una
selezione esplicita tutte le interfacce sono consentite.

Le interfacce Docker e dei container (come \`veth\`, \`docker0\` e i bridge
\`br-<id>\`) sono nascoste in Network e in \`/interface\` quando Solomon gira
sull’host. Restano visibili quando Solomon gira dentro un container.
Questo filtro riguarda solo l’elenco e non modifica la connettività dei container.

Il tipo viene riconosciuto su Linux dai metadati del kernel in sysfs, non dal
nome assegnato alla scheda. Network mostra quindi, per esempio, **Ethernet**
o **Wi-Fi**, conservando il nome tecnico sotto; \`/interface\` mostra entrambi.
Interfacce sconosciute, metadati non disponibili e piattaforme senza un
rilevatore specifico mantengono il nome tecnico originale. Il loopback viene
riconosciuto anche sulle altre piattaforme.

IANA definisce le categorie standard \`ifType\`, ma l'accesso ai dati dipende dal
sistema operativo. I valori Linux \`ARPHRD\` non sono i codici IANA e il solo
tipo Ethernet a livello di collegamento non basta a distinguere una scheda
cablata da Wi-Fi o interfacce virtuali.

Per Tailscale, Network e \`/interface\` mostrano anche tailnet e
account del dispositivo locale, letti con \`tailscale status --json\` e associati
all'interfaccia tramite i suoi indirizzi IP. L'account è quello di \`Self.UserID\`,
non il proprietario della tailnet o un altro utente presente nell'elenco.
I dispositivi con tag sono indicati come tali, senza attribuire loro un account
utente. Se Tailscale non è disponibile o non risponde entro un secondo,
l'elenco continua a funzionare con le informazioni standard dell'interfaccia.

Quando MagicDNS è abilitato in Tailscale, compare come sottovoce della sua
interfaccia con un interruttore dedicato. La scelta è salvata per Solomon e
controlla l'accesso tramite il nome completo del dispositivo e il suo nome
breve; non modifica la configurazione DNS di Tailscale. L'indirizzo IP resta
utilizzabile se l'interfaccia principale è abilitata. Disabilitando Tailscale,
anche MagicDNS diventa inattivo, conservando la sua preferenza per la successiva
riattivazione.

Nella REPL la sottovoce usa il numero del padre seguito da \`.1\`, per esempio:

\`\`\`text
/interface 4.1 off
/interface 4.1 on
\`\`\`
`})))()}var Je;function Ye(){return(Ye=e((()=>{Je=`# Programming Languages

Open Settings → Programming Languages, immediately below Network. Solomon records
languages when source files are opened or code is displayed. Restored editor tabs
also contribute their languages. The history is shared by browser and desktop
clients using the same Solomon host and is stored in \`config.toml\` under
\`[programming_languages]\`. It does not scan the computer or reconstruct files that
were closed before this feature existed.

The editor status bar shows only the language name, without icons, immediately after
UTF-8. Click it to choose Automatic, any detected installed server, or Internal
from the same upward-opening menu style as the branch selector. Detailed fallback
reasons remain in the label tooltip. The selection is saved per language.

Each language offers three assistance modes:

- **Automatic** looks for known, already installed language-server commands on the
  Solomon host's PATH. This includes SDK-provided commands such as Dart's
  \`dart language-server\`, Gleam's \`gleam lsp\`, and Nushell's \`nu --lsp\`, as well as
  separately installed servers such as \`gopls\` and \`pyright-langserver\`.
- **Custom language server** accepts an executable and its arguments as a JSON
  array. The process runs directly in the registered project's directory, without
  an implicit shell. Use a complete executable path when it is not on PATH.
- **Internal fallback only** keeps built-in editing and syntax highlighting and
  starts no language server.

Solomon never downloads a server or installs a language dependency automatically.
An installed compiler or runtime does not necessarily include a language server.
Detection checks executable availability; the editor displays LSP as connected
only after initialization succeeds. A missing executable, failed initialization,
or disconnected server leaves the document editable with the internal fallback.
Remote clients use language servers installed on the machine hosting Solomon.

The integration currently supports document synchronization, server diagnostics,
completion and hover information. Completion, hover and diagnostics can each be
disabled per language. It does not advertise support for server-initiated workspace
edits. Go-to-definition, project-wide rename and other refactorings are not exposed
by this integration yet. Internal highlighting remains enabled in every mode.

Server settings and initialization options are JSON objects. Settings are sent in
\`workspace/didChangeConfiguration\` and served through \`workspace/configuration\`.
Initialization options are passed to \`initialize\`. Their supported keys depend on
the selected server. Saving settings reconnects the open editor so changes apply.
The editor closes its server connection when its document view is destroyed.

Example configuration:

\`\`\`toml
[programming_languages.python]
name = "Python"
first_used = "2026-11-10T12:00:00Z"
last_used = "2026-11-10T12:00:00Z"
mode = "custom"
command = ["pyright-langserver", "--stdio"]
completion = true
hover = true
diagnostics = true

[programming_languages.python.settings.python.analysis]
typeCheckingMode = "strict"
\`\`\`

## Language preferences independent of LSP

These preferences can be implemented and changed without a language server; this
page currently edits LSP preferences rather than adding all of these controls:

| Preference | What supplies it |
| --- | --- |
| Tabs versus spaces and indentation width | Editor and optional project configuration |
| Indentation guides and their click behavior | Editor |
| Line wrapping, line numbers and whitespace display | Editor |
| Comment and uncomment commands | Language's comment delimiters |
| Automatic parentheses, quotes and indentation | Editor and language syntax rules |
| File extensions, special filenames and shebang associations | Language catalog |
| Syntax highlighting and bracket colors | Internal grammar and theme |
| Encoding and LF/CRLF line endings | File loading and saving |
| Formatting | Either a standalone formatter or an LSP formatting provider |
| Build, run and test commands | Language toolchain or project tasks |

The formatting and project-task rows describe independent integration options,
not features newly implemented by this settings page.
`})))()}var Xe;function Ze(){return(Ze=e((()=>{Xe="# Project instructions and custom rules\n\nSolomon loads agent instruction files and custom rules into the **system prompt** on every assistant turn. This matches the cross-tool `AGENTS.md` convention used by Codex, Cursor, and others.\n\n## Rules vs instruction files — what goes where\n\nSolomon treats these as two different layers. Use the right one so the model gets **architecture** in markdown files and **habits** in numbered rules.\n\n| Layer | Purpose | Examples |\n|-------|---------|----------|\n| **Custom rules** (`/add rule`, `/add projectrule`) | Small preferences, tone, and corrections — minor things that are nice when followed consistently | Writing style; comment style; “don’t use emoji in commit messages”; “prefer `errors.Is` over string comparison”; “answer in Italian unless asked otherwise” |\n| **Instruction files** (`AGENTS.md` and fallbacks) | Big, architectural context that shapes *how the software is built* | Tech stack and versions; programming philosophy; module boundaries; patterns to follow or avoid; links or references to other projects/repos as design references; deployment or testing strategy at project level |\n\n**Custom rules** are one-liners (or very short notes) for polish and recurring annoyances. They should not replace a proper `AGENTS.md` when you need to explain stack choices, architecture, or project-specific conventions that affect structure and design.\n\n**Instruction files** are markdown documents you edit in the repo or under `~/.solomon/`. They carry the “why” and “what” of the codebase — the kind of context that would belong in a technical onboarding doc, not in a quick reminder.\n\nBoth are injected into the system prompt, in separate sections: **Custom rules** first, then **Global instructions**, then **Repository instructions**.\n\n## Instruction files\n\n### Priority per directory\n\nIn each directory Solomon looks for, in order:\n\n1. `AGENTS.md`\n2. `CLAUDE.md` (only if `AGENTS.md` is missing)\n3. `GEMINI.md` (only if both above are missing)\n\nUse these files for **project-level and architectural** context: languages and frameworks, how layers fit together, conventions that affect design, pointers to other codebases or docs as reference, testing/build/deploy expectations, and similar “shape of the software” material.\n\n### What is loaded when\n\n| Source | Path | When |\n|--------|------|------|\n| Global | `~/.solomon/AGENTS.md` | Always (every chat) |\n| Repository root | `<project>/AGENTS.md` (or fallback) | Always |\n| Subdirectories | `<project>/<subdir>/AGENTS.md` | Only after you **work in that subtree** during the session |\n\nSubdirectory files are **not** scanned upfront. They enter the prompt when a tool touches a path under that folder:\n\n- `readFile` / `editFile` — from the resolved file path, Solomon walks up to the repo root and activates any `AGENTS.md` (or fallback) found on the way. Use `editFile` with `delete: true` to remove a file (do not use `shell` for file deletion).\n- `shell` — path-like tokens in the command (for example `./src/lib/...`) trigger the same activation.\n\nOnce activated for a chat session, a subdirectory stays in the prompt for later turns (stored in the session file).\n\n### Truncation\n\nEach instruction file is capped at **32 KB** in the system prompt. Larger files are truncated with a footer noting how many bytes were omitted. Edit the file on disk to reduce size.\n\n### Subagents\n\nNested agents inherit the same custom rules and instruction files as the parent session. If a subagent uses a custom system prompt file (`sysPromptPath`), Solomon **appends** that file after the inherited instruction block — it does not replace it.\n\nWhen `[tools].legacy` is enabled and the custom file is not the full build template, Solomon also appends the legacy tool-invocation syntax to that nested system prompt. With `[tools].legacy_force`, it also appends the build-mode tool dump (API tool schemas are not sent in force mode).\n\n## Custom rules\n\nShort rules (single phrases or sentences) for **minor but recurring preferences**. They live outside markdown instruction files and are managed with slash commands.\n\nGood fits for rules:\n\n- Comment and prose style (e.g. “comments in English”, “keep docstrings one line when obvious”)\n- Small behavioral nudges (e.g. “don’t refactor unrelated code”, “ask before adding dependencies”)\n- Personal or team habits that are not architectural (e.g. naming taste, formatting quirks Solomon should respect)\n\nAvoid putting in rules what belongs in `AGENTS.md`: stack choices, folder layout philosophy, integration with external systems, or references to whole projects as architectural templates — use instruction files for that.\n\n| Scope | Storage | Command |\n|-------|---------|---------|\n| Global | `~/.solomon/rules/rule_NN.txt` | `/add rule <phrase>` |\n| Project | `~/.solomon/projects/<project-id>/rules/rule_NN.txt` | `/add projectrule <phrase>` |\n\n- `/rules` — list global and project rules with numbers and previews.\n- `/remove rule <N>` — delete a global rule and **renumber** remaining files (`3` and `03` both work).\n- `/remove projectrule <N>` — same for project scope.\n\nGlobal and project rules appear together in one **Custom rules** section in the system prompt (global first, then project).\n\nCustom rules and instruction files may be written in any language. `/language` sets the assistant reply language (`response_language`); the model follows rule and instruction intent regardless, but natural-language assistant output stays in the configured language.\n\nPut **architecture and stack** in `AGENTS.md` (or repo/subdir instruction files); use rules only for the small stuff you want the assistant to remember every turn.\n\n## Slash commands\n\n| Command | Role |\n|---------|------|\n| `/add rule <phrase>` | Append a global custom rule (`~/.solomon/rules/rule_NN.txt`) |\n| `/add projectrule <phrase>` | Append a project-scoped custom rule |\n| `/activate rule <N>` / `/deactivate rule <N>` | Enable or temporarily disable a global rule |\n| `/activate projectrule <N>` / `/deactivate projectrule <N>` | Enable or temporarily disable a project rule |\n| `/activate skill <name>` / `/deactivate skill <name>` | Enable or temporarily disable an installed skill; add `--scope global|project|local` if its name is ambiguous |\n| `/remove rule <N>` | Permanently remove global rule `N` and renumber the rest (`3` and `03` both work) |\n| `/remove projectrule <N>` | Permanently remove project rule `N` |\n| `/remove skill <name>` | Permanently remove an installed skill |\n| `/rules` | List global and project rules with previews |\n| `/instructions` | Print global `~/.solomon/AGENTS.md` (path, size, body) |\n\nRepository and subdirectory `AGENTS.md` files are edited and read on disk; only the global file is shown by `/instructions`.\n\n## Limits and current behaviour\n\n**What activates subdirectory instructions**\n\n- `readFile` / `editFile` on a path under a subtree\n- `shell` when the command contains path-like tokens (for example `./packages/foo/...`)\n\nMentioning a path in a user message **without** a tool touching that path does **not** activate subdirectory instructions.\n\n**Visibility**\n\nActivation is silent: there is no REPL message when a subdirectory `AGENTS.md` enters the prompt. To see which subtrees are active in the current chat, open the session JSON (`activated_instruction_dirs`) or infer from recent tool paths.\n\n**Size limits**\n\n- Each instruction **file** is capped at **32 KB** in the system prompt (truncated with a footer if larger).\n- Custom **rules** have no separate per-rule cap; keep them short. There is no global budget across all rules — avoid dozens of long rules.\n\n**Reload**\n\nInstruction files are re-read when their modification time changes (no `/reload` command). Edit `AGENTS.md` on disk and the next assistant turn picks up changes.\n\n**Not loaded**\n\n- `.cursor/rules` and other IDE-specific rule formats\n- Subdirectory `AGENTS.md` files until a tool activates that subtree in the session\n\n## Environment override\n\nFor tests or alternate layouts, set `SOLOMON_HOME` to replace `~/.solomon` as the Solomon data directory (same effect as the default home path for global agents and rules).\n\n## See also\n\n- [usage-and-commands.md](usage-and-commands.md) — full slash command list\n- [data-layout.md](data-layout.md) — on-disk layout under `~/.solomon`\n"})))()}var Qe;function Y(){return(Y=e((()=>{Qe=`# Terminal setup (fonts and colors)

Solomon is a terminal application: it writes text and ANSI styling to stdout. Your **terminal emulator** chooses the font, size, and ligatures — Solomon cannot change those from code or from \`config.toml\`.

## Font (required)

Use a **monospace** font in your terminal settings. Proportional fonts break alignment of the welcome banner, tool output, and REPL prompt.

**Turn off ligatures** in the terminal font settings (or pick a “Mono” variant without ligatures). Ligatures merge character sequences (e.g. \`=>\`, \`!=\`) into single glyphs and can make copied text and layout misleading in a CLI.

### Suggested fonts by platform

| Platform | Examples |
| -------- | -------- |
| Windows | Cascadia Mono, Consolas, JetBrains Mono |
| macOS | SF Mono, JetBrains Mono, Menlo |
| Linux | JetBrains Mono, Fira Code Mono, DejaVu Sans Mono, Ubuntu Mono |

Solomon does not verify or enforce a font name at runtime.

## Emoji and symbols

Assistant and tool output may include emoji or Unicode symbols. Solomon does not adjust grapheme width or alignment for them. Minor visual misalignment is expected and does not affect chat content or persistence.

## Custom welcome logo

Create \`~/.solomon/banner/ascii/logo.txt\` to replace the crown in the terminal welcome banner,
without source code or recompilation. If \`SOLOMON_HOME\` is set, put the file in
the same \`banner/ascii/\` subdirectory of that root instead. Solomon creates
the \`banner/ascii/\` and \`banner/colors/\` directories when loading the welcome
logo. The file is read whenever a welcome banner is printed.
Removing it restores the embedded crown. The application icon is unchanged.

Use UTF-8 text with LF or CRLF line endings. ASCII, Braille, and other printable
Unicode characters are supported. Limits are **160 terminal cells per row**,
**64 rows**, and **64 KiB**. Empty drawings, invalid UTF-8, tabs, ANSI escapes,
and other terminal control characters are rejected; Solomon uses its default
crown if the file is missing, unreadable, or invalid.

For example:

\`\`\`text
 /\\
/__\\
SOLOMON
\`\`\`

The logo is monochrome by default. For colors, add \`~/.solomon/banner/colors/colors.txt\` with
the same number of rows and one whitespace-separated six-digit RGB hex value
per Unicode code point, including spaces (no \`#\` prefix). A combining-character
or emoji sequence uses the color of its first code point. For a row \`ABC\`, use
\`FF0000 00FF00 0000FF\`. The color file is limited to 256 KiB. A present but
invalid or unreadable color file restores the default crown and its colors;
delete the color file to use a monochrome custom drawing. Custom colors receive
the same saturation and contrast adjustment as the crown and respect the
terminal's color settings.

The banner follows the drawing's width and height. On narrow terminals it clips
the logo to its column and abbreviates the information text, keeping the frame
within the available width. It does not scale the drawing or redraw an already
printed banner when the terminal window is resized.

## Image previews

Local visual media output uses fractional blocks with RGB or 256-color ANSI. See [Image previews](image-previews.md) for the standalone
\`solomon image\` command and conversation settings.

## Colors

Styling is handled by [\`internal/termcolor\`](../../internal/termcolor/) on top of [lipgloss](https://github.com/charmbracelet/lipgloss) and [termenv](https://github.com/muesli/termenv). The palette is fixed for **dark** backgrounds; there is no light-theme mode.

### When output is plain (no ANSI colors)

Colors are disabled when any of the following applies:

| Condition | Effect |
| --------- | ------ |
| stdout is **not** a TTY (pipe, redirect, capture) | Plain text only |
| \`NO_COLOR\` is set to any value | Plain |
| \`CLICOLOR=0\` | Plain |
| \`solomon exec --no-color …\` | Plain (also sets \`NO_COLOR\` for child tools) |

Piping overrides \`FORCE_COLOR\`: redirected stdout never receives color codes from Solomon.

Interactive REPL on a real terminal uses colors when none of the disable rules above apply.

### Machine-readable runs

With \`solomon exec --json\` or \`--jsonl\`, stdout is JSON. Use a pipe or \`--no-color\` if you need to guarantee no escape sequences on stdout. Diagnostics go to stderr.

### Logo and REPL input

The Braille welcome logo uses the same color policy as the rest of the UI (including downgrade on limited terminals). In the interactive REPL, Solomon owns the multiline editor and redraws the prompt block directly with ANSI cursor movement.

## Multiline input (interactive REPL)

The REPL prompt uses a Solomon-owned raw-mode editor instead of delegating the main input buffer to \`readline\`. This allows editing a message as a real multiline buffer.

| Key / action | Behavior |
| ------------ | -------- |
| **Enter** | Submit the current message. |
| **Alt+Enter / Ctrl+Enter** | Insert a newline when the terminal sends a distinguishable modified-Enter sequence. Some terminals send the same bytes as Enter, so this is terminal-dependent. |
| **Arrow Up / Arrow Down** | Move between lines inside the current message. On the first line, Up loads previous history; on the last line, Down advances history. |
| **Arrow Left / Arrow Right** | Move horizontally; image tags are treated as a single logical unit. |
| **Backspace / Delete** | Edit the current buffer; Backspace at the start of a line joins it with the previous line. |
| **Paste text** | Bracketed paste inserts multiline text into the current message without submitting it. |
| **Paste image** | **Ctrl+V** when the clipboard holds an image (raw-mode editor; Windows banner also hints this). Inserts an \`[img-N]\` tag. |
| **@ file/folder** | Type \`@\` plus a name fragment to open a path picker under the prompt; Tab, Enter, or arrow keys select a match. Inserts the shortest unique \`@path\` tag (plain text, no SHA). Arrow Left/Right and Backspace/Delete treat each tag as one unit. On send, file or folder content is expanded for the model (visible transcript keeps the short tags). |

## Tab completion (interactive REPL)

While the REPL prompt is active, Solomon runs its own line editor in **raw mode**. The **Tab** key is handled inside Solomon (not by bash, zsh, or PowerShell tab completion on the host shell). This applies in Terminal.app, Ghostty, GNOME Terminal, Konsole, Windows Terminal, and other VT-style emulators.

| Key / action | Behavior |
| ------------ | -------- |
| **Tab** | Complete \`/\` slash names and skill tokens; slash arguments (e.g. \`/reasoning\`, \`/log\`, \`/add\`, \`/remove\`, \`/resume\`, \`/goto\`); **\`@\` workspace paths** (files and directories under the project root, shortest unique tag on full select); on shell lines (\`!…\` or shell-first): **PATH binaries** on command tokens (including after \`\\|\`, \`\\|\\|\`, \`&&\`, \`;\`), **\`go\` subcommands** (from \`go help\`) as the second token after \`go\`, and **workspace paths** (relative under the project, \`~/…\` home, or other absolute paths; quoted paths, \`\\ \` escapes, \`\\\` or \`/\` separators) on file-like tokens. |
| **Tab** again | Cycle or list candidates when more than one match remains. |
| **Ctrl+C** | Cancel an open completion menu (same as canceling other readline modes). |

Set \`SOLOMON_NO_COMPLETE=1\` to disable REPL tab completion (Tab then does nothing useful beyond readline’s default bell).

On **Windows**, prefer **Windows Terminal** (\`WT_SESSION\`) for reliable input; legacy \`conhost\` may still work but Quick Edit and mouse selection can interfere with the line editor.

### Manual QA checklist (after changes to completion)

1. \`/mo\` + Tab → completes toward \`/models\`.
2. Double Tab on a partial \`/\` command shows a candidate list.
3. \`/reasoning l\` + Tab → completes toward \`low\`. \`/reasoning su\` completes to \`subagent\`; \`/reasoning subagent re\` completes to \`reset\`.
4. \`!go te\` + Tab → completes toward \`test\`.
5. \`!g\` + Tab → offers PATH matches (e.g. \`go\`, \`git\` when on PATH).
6. Buffer containing \`[img-1]\` + Tab does not corrupt the tag display.
7. Smoke-test on at least: macOS Terminal or Ghostty, one Linux terminal, Windows Terminal.

## See also

- [Usage and commands](usage-and-commands.md) — \`--no-color\` and exec flags
- [Supporting packages](../architecture/supporting-packages.md) — \`termcolor\` implementation
- [Runtime and REPL](../architecture/runtime-and-repl.md)
`})))()}var $e;function et(){return(et=e((()=>{$e="# Troubleshooting\n\nStart with the smallest failing operation. Do not delete your Solomon home or session files as a first recovery step. Paths below use the default `~/.solomon`; when `SOLOMON_HOME` is set, inspect that directory instead.\n\n## Collect diagnostics\n\n```bash\nsolomon version --binary\nsolomon server status\nsolomon server logs\n```\n\n`version --binary` identifies the installed CLI independently of daemon health. `solomon version` reports the running daemon version. Record both when investigating an update mismatch. Include your OS, CPU architecture, terminal, installation method, exact command and a minimal reproduction.\n\nGeneral logs are under `~/.solomon/logs/`. The daemon writes `logs/server/server.log`; updates write `logs/update/update.log`. For a running incident, `solomon server logs interactive` follows the daemon log until interrupted. The `/log` command changes the configured log level; restart the application for that change to take effect.\n\nBefore sharing logs, redact API keys, OAuth access/refresh tokens, Authorization headers, MCP credentials, signed URLs, private paths and conversation content. Do not attach `config.toml`, `mcp.json`, session JSON or your complete Solomon home without reviewing and sanitizing them.\n\n## Command not found\n\nReopen the terminal after installation. Check `go env GOBIN` and `go env GOPATH`: Go installs into GOBIN when set, otherwise into the first GOPATH entry's `bin` directory. On Unix use `command -v solomon`; on PowerShell use `Get-Command solomon -All` to detect an older copy earlier on PATH. Follow [Installation and PATH](installation.md#binary-location) rather than reinstalling repeatedly.\n\n## Daemon does not start or the port is occupied\n\nRead `solomon server logs` and `solomon server status` first. The default port is `64000`; `server_port` in the configuration and `SOLOMON_SERVER_PORT` can change it. An explicit environment value takes precedence and is persisted. Identify the process using that port with your OS networking tools before stopping anything. Never kill an unrelated process merely to free the default port.\n\nIf Solomon owns stale runtime state, use `solomon server stop` followed by `solomon server start`. These commands reclaim recorded daemon/Vite processes after a crash; do not manually remove `run/server/state.json` while those processes may still be running. Stopping or restarting the daemon interrupts active chats and terminal processes.\n\nFor a deliberate port change, stop Solomon, set `SOLOMON_SERVER_PORT` in the shell that starts it, then start the server again. Use the URLs printed by `solomon server status`, not a remembered address. The server has no authentication layer and listens on network interfaces: restrict access with your firewall and trusted-network policy. See [Local server](../architecture/server.md).\n\n## GUI is blank, stale or disconnected\n\nConfirm the daemon is healthy and open its reported loopback URL in a browser. Browser and desktop use the same daemon; a desktop window closing does not stop it. Compare the daemon version with `solomon version --binary` before diagnosing frontend caching.\n\nFor source builds, run `make gui-build` before rebuilding the CLI; plain `go build` uses the last staged frontend. Development mode needs a GUI directory containing `package.json` and `src/`, plus working Node/npm dependencies. Use `solomon server start dev /absolute/path/to/Solomon/gui` when the server is stopped. See [Building and releases](../development/building-and-releases.md).\n\n## Provider authentication or model errors\n\nUse `/models` to inspect the selected provider/model and `/connect` to run the appropriate provider setup. Distinguish an invalid credential (401/403), an unavailable model, rate limiting (429), and network/TLS failures. Check the provider URL and account permissions; an OpenAI-compatible endpoint is not interchangeable with an Anthropic Messages endpoint. Subscription providers require their own login flow rather than an arbitrary API key.\n\nIf login expired, repeat the provider's setup/login flow. Do not paste tokens into an issue or disable TLS verification. For local providers, confirm the service is running and the configured model exists. See [Configuration](configuration.md).\n\n## MCP server or tools are missing\n\nUse `/mcp` to inspect servers and `/integrations` for integration health. Review the relevant entry in `~/.solomon/mcp.json`, transport, executable path, environment and credentials. A command available in an interactive shell may be unavailable to a detached daemon with a different PATH; prefer an explicit executable path when needed.\n\nCheck the server log for connection errors and review tool allow/deny rules before assuming discovery failed. After changing startup environment or MCP configuration, restart Solomon when no work is running. See [MCP integration](../architecture/mcp-integration.md).\n\n## Installation or upgrade failed\n\nRead the original error and `~/.solomon/logs/update/update.log` when an upgrade coordinator ran. Downloads require matching release checksums: do not bypass verification to force an installation. Check network/proxy access, disk space and permissions on the installation directory.\n\nStandalone release installers require Solomon to be closed. Use `solomon upgrade` for an active release installation; source users should use the coordinated `make hot-install` flow. Preparation failures should be resolved before retrying rather than replacing binaries manually.\n\n## Platform-specific checks\n\n- **Windows:** run the documented installer from PowerShell with a process-scoped execution-policy bypass; do not weaken machine-wide policy. Verify WebView2 for desktop use. Extended ANSI colors in readline prompts have a known limitation; see [Terminal setup](terminal-setup.md).\n- **Linux:** desktop runtime needs GTK3/WebKitGTK 4.1; native source builds also need development headers and pkg-config. The CLI alone does not need those desktop build headers.\n- **macOS:** Homebrew setup may require Xcode Command Line Tools and administrator approval. For REPL image paste use `Ctrl+V`; `Cmd+V` is handled by the terminal and is not a universal image-paste shortcut.\n\n## See also\n\n- [Installation and PATH](installation.md)\n- [Configuration](configuration.md)\n- [Data layout](data-layout.md)\n- [Contributing](../development/contributing.md)\n"})))()}var tt;function nt(){return(nt=e((()=>{tt='# Usage and commands\n\n## Quickstart\n\n```bash\ncd /path/to/your/project\nsolomon .\n```\n\nOn first run, Solomon starts an **interactive setup** (provider URL, API key, model). Reconfigure later with `/onboard`; backup config with `/configbackup`.\n\nAt the `You:` prompt:\n\n```\n/agent          # agent mode (orchestrate, searchTools, subagent)\n/chat           # chat mode (web, docs)\n/help           # full slash command list\n```\n\nOne-shot without the REPL:\n\n```bash\nsolomon exec "summarize the README"\nsolomon exec --jsonl "run go test ./..."   # CI / automation\n```\n\nYou need network access and credentials for an **OpenAI-compatible** HTTPS API (`base_url` + API key), or configure a provider with `/connect` (Anthropic, ChatGPT Sub, Cursor).\n\nInstall first: [Installation and PATH](installation.md). Provider and engine knobs: [Configuration](configuration.md).\n\nIn the web and desktop GUI, type `/` at the start of a message for command and installed-skill suggestions, or `@` for files in the selected project. Use the arrow keys to select, Tab or Enter to complete, and Escape to close the menu. Send the completed command to run it through the same dispatcher as the TUI; command output appears in the chat. `/agent` and `/chat` use the composer\'s mode control. Commands that manage the terminal session or require terminal setup, such as `/terminal`, `/resume`, and `/onboard`, remain available in the TUI.\n\n## Features\n\n- Interactive readline REPL plus one-shot runs: [`exec`](../../cmd/solomon/main.go), [`temp exec`](../../cmd/solomon/main.go)\n- Configuration and state under `~/.solomon`: [`config.toml`](../../internal/paths/paths.go), `mcp.json`, `projects/`, `exported/`, `logs/`, `skills.json`, project-scoped dirs\n- First-run or incomplete LLM setup via [`RunInitialSetup`](../../internal/config/onboard_setup.go); re-run with `/onboard` ([`RunOnboardWizard`](../../internal/config/onboard.go))\n- **Working directory ↔ project**: stable id from cwd; chats and skills partitioned per tree ([`project.Resolve`](../../internal/project/project.go))\n- **Skills**: `solomon add` / `solomon remove`; `/skills`, `/add`, dynamic skill slashes, and forced `/skill:<name> [request]` in-session (authoritative list: `/help`)\n- **Project instructions**: `AGENTS.md` (and fallbacks) plus numbered custom rules injected into the system prompt — see [Project instructions](project-instructions.md)\n- **MCP clients**: optional `mcp.json`; discovered tools exposed to the model as remote tools\n- **Deferred tools**: `readFile`, `editFile`, `find`, `shell`, `fetchWeb`, `webSearch` via orchestrate; plan tools when planning is active — see [Native tools](../architecture/native-tools.md)\n- **Local server**: detached service for the web GUI and future local APIs, reachable on local and Tailscale interfaces — see [Local server](../architecture/server.md)\n\n## CLI usage modes\n\n| Mode | Command |\n| ---- | ------- |\n| Interactive REPL | `solomon` |\n| Interactive REPL in an explicit directory | `solomon [directory]`, `solomon tui [directory]`, or `solomon attach [directory]` |\n| One shot (persisted chat) | `solomon exec <prompt>` |\n| Ephemeral session (one shot) | `solomon temp exec <prompt>` |\n| CI / automation (JSONL stream) | `solomon exec --jsonl … <prompt>` |\n| CI / automation (JSON report) | `solomon exec --json … <prompt>` |\n| Ephemeral session (REPL) | `/temp` on an empty chat (in memory only; not written to disk) |\n| Skill install | `solomon add https://skills.sh/...` or `solomon add npx --yes skills add ...` |\n| Skill remove | `solomon remove skill <name>` |\n| Local server | `solomon server start\\|status\\|stop\\|restart\\|logs` |\n\nExact usage strings: [`cmd/solomon/main.go`](../../cmd/solomon/main.go).\n\n## Local server\n\nThe server is a manually managed background process for the web GUI and its\nproject, chat, customization, model and terminal APIs. It is bound to the user,\nnot the current project directory. `server_port` in `~/.solomon/config.toml`\nkeeps a stable port; `SOLOMON_SERVER_PORT` overrides it and is persisted back to\nthe config. `solomon server start` and `solomon server run` load a `.env` from\nthe current directory (or the development GUI\'s parents), while explicit\nenvironment variables keep precedence. If neither is configured, Solomon uses\nport `64000`; it never selects a free server port. It listens on all IPv4\ninterfaces. `solomon server start` and `solomon server status` show the loopback\nURL and the available local-network and Tailscale URLs. In `dev` mode,\n`solomon server status` also prints the GUI source directory used for Vite/HMR.\n\n```bash\nsolomon server start\nsolomon server status\nsolomon server stop\n```\n\n### Phone and tablet access\n\nRun `solomon server status` on the computer hosting Solomon. On a phone on the\nsame network, open one of the reported **local** URLs in the browser. With\nTailscale connected on both devices, open the reported **tailscale** URL.\nThe browser uses the same projects, chats, streaming runs and terminal sessions\nas the desktop app.\n\nThe touch layout supports portrait and landscape, drawer navigation, photo\nattachments, and a Save button in the editor. The composer keeps its draft when\nthe virtual keyboard reduces the available space. Folder browsing and terminal\ncommands operate on the computer hosting Solomon. To publish frontend changes\nfrom a source checkout, run `make hot-install`. This closes and reopens the native\nSolomon clients and restarts the server in its previous mode, preserving saved\nchats and settings. A running development server\nloads source changes through Vite.\n\nFor GUI development, configure the dev switch and GUI source directory in\nSettings → Advanced, or pass the GUI project directory explicitly. Saved server\npreferences take effect at the next start or restart; `solomon server start normal`\nselects normal mode for one invocation. The server\nlaunches Vite as its child and proxies it at its advertised local URL, so browser\nand Wails desktop development use the same frontend and daemon API.\n\nThe repository Make targets verify the GUI\'s locked npm dependencies before using\nthem and run `npm ci` when `gui/node_modules` is missing or incomplete. You can\nrun that check by itself with `make gui-deps`; `make hot-install` includes it\nbefore starting or restarting the server.\n\n```bash\nsolomon server start dev /absolute/or/relative/path/to/gui\nsolomon server logs interactive\n```\n\nTo develop the Wails desktop client against that server, run this from the repository root instead of invoking `wails dev` directly:\n\n```bash\nmake desktop-dev\n```\n\nThe launcher reads the current server state and passes its advertised local URL to Wails, so it does not assume a fixed port.\n\nThe development directory must contain `package.json` and `src/`. `solomon server restart` and release updates retain the current mode and development directory. In dev mode, an update installs the new backend while continuing to serve the local GUI through a restarted Vite process. Logs live at `~/.solomon/logs/server/server.log`; runtime state is `~/.solomon/run/server/state.json`. If `stop` finds a dead or unreachable process with leftover state, it force-stops the recorded server and Vite process trees when needed and clears `state.json`. Full behavior: [Local server architecture](../architecture/server.md).\n\nSkill installation commands are intentionally restricted: Solomon accepts only install commands that resolve to the `skills` package and its `add` subcommand (`npx ... skills add ...` or `npm exec ... skills add ...`). Shell chaining, redirects, unrelated packages, and unsupported flags are rejected.\n\n`exec` and `temp exec` use **shell tokenization**: quotes group words for the shell; they are not smart quotes passed into Solomon.\n\n### Machine-readable output (`--json`, `--jsonl`)\n\nFor pipelines and CI, pass **`--jsonl`** (one JSON object per line, streamed as the run progresses) or **`--json`** (a single JSON report on stdout when the run finishes). The two flags are mutually exclusive.\n\nOther flags (any order **before** the prompt; the prompt must be the trailing positional text):\n\n| Flag | Effect |\n| ---- | ------ |\n| `--no-color` | Plain human output (no ANSI styling on stdout) |\n| `--fail-on-tool-error` | Exit code `5` if any tool result JSON contains an `"error"` field |\n| `--env-file <path>` | Dotenv file with `OPENAI_BASE_URL`, `OPENAI_API_KEY`, `MODEL_ID` |\n\n**Colors without the flag:** Solomon also disables colors when stdout is piped or redirected, when `NO_COLOR` is set, or when `CLICOLOR=0`. See [Terminal setup](terminal-setup.md).\n\n**Configuration precedence** (only with `--json` or `--jsonl`): valid `~/.solomon/config.toml` (provider + model + API key) → environment variables → `--env-file`. No interactive wizard in this mode.\n\n**Exit codes** (exec / temp exec): `0` ok, `2` usage, `3` config, `4` LLM/API, `5` tool policy (`--fail-on-tool-error`), `6` timeout/cancel.\n\nStdout is JSON-only in machine mode; diagnostics go to stderr. Example workflow: [`docs/development/ci-github-actions.example.yml`](../development/ci-github-actions.example.yml).\n\n## Slash commands\n\nIn the REPL, type `/help` for the authoritative sorted catalogue ([`commands.Registry`](../../internal/agent/commands/help.go)).\n\n**Tab completion:** press Tab after `/` to complete command names (built-ins and installed skills) and many first arguments (e.g. `/log`, `/reasoning`, `/add`, `/remove`, `/resume`, `/goto`). On shell input (`!command` or plain lines when shell-first is on), Tab completes PATH command names (including after `|`, `||`, `&&`, `;`), `go` subcommands after `go`, and file paths under the project workspace. There is no completion for `!/…` (treated as shell text, not slash). Details: [Terminal setup — Tab completion](terminal-setup.md). Disable with `SOLOMON_NO_COMPLETE=1`.\n\nHighlights:\n\n| Command | Role |\n| ------- | ---- |\n| `/agent`, `/chat` | Switch session mode |\n| `/resume`, `/new`, `/temp` | Session switching (`/temp` = ephemeral, empty chat only) |\n| `/export` | Export a chat transcript to markdown under `~/.solomon/exported/` (or `[export].path`) — see below |\n| `/summarize`, `/compact` | Long-context hygiene |\n| `/connect` | Add provider and models |\n| `/legacytools` | Legacy XML tool calling — see below |\n| `/btw <question>` | Temporary side question while the assistant is already streaming; not saved to the transcript |\n| `/add` | Install skills (skills.sh, npx, or local `.md`); `/add rule`, `/add projectrule` for custom rules |\n| `/skill:<name> [request]` | Force one installed skill into the next LLM turn while keeping `/skill:...` visible in the chat transcript |\n| `/activate`, `/deactivate` | Enable or temporarily disable a global rule, project rule, or installed skill |\n| `/remove rule`, `/remove projectrule`, `/remove skill` | Permanently remove the selected rule or skill |\n| `/rules` | List custom rules (global + project), marking inactive rules |\n| `/instructions` | Show global `~/.solomon/AGENTS.md` loaded into the system prompt |\n| `/goto`, `/checkpoint` | Rewind transcript to a checkpoint id; print current checkpoint tag |\n| `/exec` | Send one user message and run a turn (`/exec "prompt with spaces"`) |\n| `/research` | Start or manage asynchronous deep research jobs and their HTML reports |\n| `/models`, `/onboard` | Switch model; rerun setup wizard |\n| `/docs` | Search embedded Solomon docs (`/docs <query>`); keeps `/docs …` visible in chat |\n| `/mcp`, `/integrations` | List MCP servers; Cursor sidecar health and URL |\n| `/cursortools` | Confirm deprecated Cursor native tools stay off — only after `/connect` → Cursor API |\n| `/reasoning`, `/thinking` | Main-chat reasoning effort (`none`, `low`, `medium`, `high`, `xhigh`/Extra high, `max`); streamed reasoning preview |\n| `/reasoning subagent [level\\|reset]` | Show the subagent default, save a level (e.g. `high`), or restore the built-in default (`none`). `sub` is an alias. |\n| `/agents` | Show the global active-agent tree and control project subagents |\n| `/log`, `/stats`, `/max_response`, `/timeout` | Log verbosity; token footer; output cap; subagent minutes |\n| `/name`, `/language` | User name and reply language in system prompt (saved) |\n| `/fast` | Cursor fast mode when supported by the active provider (saved) |\n| `/testweb` | Test web search config (OK / NOT OK + DuckDuckGo fallback) |\n| `/cleansessioncache` | Drop broken pasted PNG paths; strip orphaned `[img-*]` from transcript |\n| `/terminal` | Shell-first input: plain lines = shell; `!…` = AI message |\n| `/version`, `/update`, `/upgrade`, `/autoupdate` | Version; check releases and refresh banner; install update; toggle startup auto-install (`autoupdate=true` installs before the prompt and restarts in the same terminal) |\n| `/configbackup` | Copy `config.toml` to `~/.solomon/backup/config.toml.<isodate>.bak` |\n| `/clear`, `/exit`, `/quit` | Clear terminal; exit REPL with resume hint |\n\nFull behaviour (rules vs `AGENTS.md`, subdirectory activation, truncation): [Project instructions](project-instructions.md).\n\n### Startup connectivity notice\n\nAfter the welcome banner, Solomon runs a short HTTPS reachability check in the background (skipped when onboarding is required). If the network looks offline, a single system notice lists affected remote features (web search, remote MCP servers, remote providers) instead of separate catalog errors. The notice appears when the prompt is ready; typing can interrupt the wait. After an offline startup, the first `/models` refetches provider catalogs once connectivity returns.\n\nSlash commands persist many settings to `config.toml` (for example `/name` → `user_name`, `/language` → `response_language`, `/stats` → `show_usage_stats`, `/fast` → `fast_mode`, `/cursortools` → forces `cursor_internal_tools = false`, `/autoupdate` → `autoupdate`). Field mapping: [Configuration](configuration.md#repl-slash-commands-and-config-fields). `/export` reads `[export].path` but does not write config.\n\n### `/agents` — global active-agent tree\n\n`/agents` shows the global Active Agents tree from the daemon, across all projects. Each line contains `<id> <model> (<reasoning> <fast>) in <folder> <intent>`, with nested subagents indented below their parent. Fast mode uses a yellow lightning symbol in UTF-8 terminals, with `fast=on` as the ASCII fallback; disabled and unknown states use `fast=off` and `fast=?`. Color-disable settings remain respected. Unknown execution metadata is shown explicitly. Control actions still target persisted subagent sessions in the current project.\n\n| Invocation | Behavior |\n|------------|----------|\n| `/agents` | Show the global active-agent tree |\n| `/agents resume <id\\|title>` | Resume a non-running session in the background; the stored transcript is continued |\n| `/agents stop <id\\|title>` | Stop the live run, persist it as `paused`, and keep it resumable |\n| `/agents cancel <id\\|title>` | Stop the live run and persist it as `cancelled`; the transcript remains on disk |\n\n`stop` and `cancel` interrupt the active context and wait for it to finish before writing the final status. A control command may take up to ten seconds while a provider request is being cancelled. `resume` starts asynchronously and prints the new background run information.\n\nThe `/agents` command controls sessions created by the native `subagent` tool. It does not expose a separate foreground viewer: to continue a session with a new task, use the native tool with `resume: "<subchatId>"` and `task`, optionally adding `interrupt: true` when the resumed session is still active.\n\nSubagent status values are `running`, `queued`, `paused`, `done`, and `cancelled`. A timed-out or failed run is saved as `paused` so it can be resumed. Subagents cannot be persisted from an ephemeral parent session (`solomon temp exec` or `/temp`).\n\n### `/research`\n\nDeep research runs in the background for the current persisted project. It\nperforms iterative web search and page extraction, then writes an HTML report.\nThe initial command returns a job id; progress is printed asynchronously and\ncan be inspected at any time. The command accepts a job id, slug, or\ncase-insensitive title.\n\n| Invocation | Behavior |\n|------------|----------|\n| `/research` or `/research list` | List project jobs, status, progress, statistics, and report paths |\n| `/research <query>` | Start a new research job |\n| `/research status <id\\|title>` | Show phase, rounds, source statistics, URL issues, and report path |\n| `/research stop <id\\|title>` | Request cancellation of a running job (`cancel` is an alias) |\n| `/research delete <id\\|title>` | Delete the job JSON and its HTML report (`remove` / `rm` are aliases) |\n| `/research resume <id\\|title>` | Continue a paused job (`continue` is an alias) |\n\nResearch is unavailable for ephemeral `/temp` sessions. A paused job keeps its\nplan, findings, queries, fetched URLs, and URL-attempt metadata so it can be\nresumed. The GUI exposes the same project jobs in its Deep research panel and\nopens completed reports. Configuration: [Deep research](configuration.md#deep-research).\n\n### `/export` chat transcript\n\nExport a readable markdown copy of a chat session. The command **requires** a target; omitting arguments returns a usage error.\n\n| Invocation | Source session |\n|------------|----------------|\n| `/export current` | Active REPL session (including ephemeral `/temp` chats in memory) |\n| `/export last` | Latest saved chat with a user message (same resolution as `/resume last`) |\n| `/export <id\\|title>` | Load by chat id or title from disk (does not switch the REPL session) |\n\n**Output path:** `{export_root}/{YYYY-MM-DD}/{basename}.md`\n\n| Setting | Export root |\n|---------|-------------|\n| Default | `~/.solomon/exported/` |\n| `[export].path` in `config.toml` | Absolute directory; same `{date}/{basename}.md` layout underneath |\n\nSolomon always prints the **absolute path** of the written file. When the default root is used, the confirmation line notes `(default)` on the export root in the file metadata header.\n\n**Basename rules:**\n\n- Slug of the chat title (lowercase, `-` separators, non-alphanumeric stripped, max 80 characters)\n- Empty title → chat id (or placeholder id for unsaved chats)\n- Re-export the same chat on the same day → suffix `-1`, `-2`, … (counter starts at `1`)\n- `/export last` fails with an explicit error if any `{basename}*.md` already exists for that chat **today** (including suffixed names)\n\n**Markdown contents:**\n\n- Header with available metadata (title, export time, chat id, project, provider, model, mode, timestamps, message count, ephemeral flag, export root)\n- Full readable transcript: user and assistant text, reasoning (blockquote), tool call/result lines, checkpoint tags — no ANSI colors\n- Image placeholders (`[img-N]`) preserved in the body; a trailing `## Images` section maps each placeholder to `data:image/…;base64,…`\n\nImplementation: [`export.go`](../../internal/agent/commands/export.go), [`export_transcript.go`](../../internal/agent/commands/export_transcript.go). Config: [Configuration — `[export]`](configuration.md#export-chat-markdown-exports).\n\n### `/btw` side questions\n\nWhile the assistant is streaming in the interactive REPL, press `/` to open a temporary `/btw ` prompt. Solomon pauses visible main-stream output, prints a side-question separator, lets you edit the `/btw` line with the normal multiline editor, then streams a one-shot answer. The main assistant turn keeps running in the background; after the `/btw` answer finishes, Solomon waits briefly before dumping the buffered main output and resuming normal streaming.\n\n`/btw` uses the conversation context up to the latest complete turn and a dedicated no-tools system prompt. The side question and answer are not persisted, do not appear in saved transcripts, and are not restored when the chat is reloaded. If `/btw` was opened accidentally, delete the line and submit/cancel to resume the main stream.\n\n### Installing skills\n\nSolomon copies installed skills into one of three **scopes** (optional last argument; default **`global`**):\n\n| Scope | Storage | Visible when |\n| ----- | ------- | ------------ |\n| `global` | `~/.solomon/skills/` | Any project (default) |\n| `project` | `~/.solomon/projects/<project-id>/skills/` | Registered cwd tree for that project id |\n| `local` | `<workspace>/.solomon/skills/` | This workspace only |\n\n**skills.sh** — paste the catalog URL directly (no `skill` prefix before the URL):\n\n```text\n/add https://skills.sh/anthropics/skills/prd\n/add https://skills.sh/anthropics/skills/prd project\n```\n\n`https://www.skills.sh/...` is accepted. Solomon runs `npx --yes skills add <repo> --skill <pkg> -y`, stages under `~/.agents/skills/`, then copies into the chosen scope. The npm CLI may also create `.agents/` and `skills-lock.json` in the project cwd; Solomon removes those after a successful install (local skills live under `.solomon/skills/`, which is left intact).\n\n**npx** — explicit install command (same validation as CLI `solomon add`):\n\n```text\n/add npx --yes skills add anthropics/skills --skill prd\n/add npx --yes skills add anthropics/skills --skill prd local\n```\n\n**Local or remote SKILL.md**:\n\n```text\n/add skill ./path/to/SKILL.md\n/add skill https://example.com/SKILL.md "My Skill" project\n```\n\nList installed skills with `/skills` (sections Local → Project → Global); inactive skills remain listed but are excluded from discovery. Use `/deactivate skill <name>` and `/activate skill <name>` to toggle them; specify `--scope global|project|local` if the name is ambiguous. Permanently remove a skill with `/remove skill <name>`. Paths and registry: [Data layout — Skills](data-layout.md#skills).\n\n### Skill install safety checks\n\nFor `/add npx ...` (and the equivalent `npm exec ...`) Solomon validates the resulting install command before execution.\n\nAllowed shape:\n\n- `npx ... skills add <owner/repo|https://github.com/...> [--skill <pkg>] [--yes|-y]`\n- `npm exec ... skills add <owner/repo|https://github.com/...> [--skill <pkg>] [--yes|-y]`\n\nOptional npm flags `-g` / `--global` are accepted if you pass them manually; Solomon does **not** append them. Use Solomon’s `global|project|local` argument to choose where skills are stored.\n\nRejected examples include:\n\n- other packages instead of `skills`\n- subcommands other than `add`\n- extra unsupported flags\n- shell metacharacters such as `&&`, `;`, pipes, redirects, backticks, or `$()`\n\nIf validation fails, `/add` returns the original error plus a hint telling you to use only `npx ... skills add ...` or `npm exec ... skills add ...`.\n\n### Forced skill syntax: `/skill:<name> [request]`\n\nUse `/skill:<name>` to force one installed skill into the next model turn without relying on the model to call `loadSkill` itself.\n\n| Example | Effect |\n| ------- | ------ |\n| `/skill:PRD Review` | Sends a structured prompt that embeds the resolved `PRD Review` skill body and asks the model to apply it now |\n| `/skill:PRD Review analyze this diff` | Embeds the resolved skill body and appends `analyze this diff` as the user request for the same turn |\n\nNotes:\n\n- Skill names may contain spaces and do **not** require quotes.\n- If multiple installed skills share a prefix, Solomon picks the longest matching name.\n- The chat transcript keeps the visible user message as `/skill:<name> ...`, while the API request uses the expanded skill body internally.\n- If no installed skill matches, Solomon returns `skill not found: "..." (try /skills)`.\n\n### `/legacytools`\n\nPersists to `[tools]` in `config.toml` (global, not per session).\n\n| Invocation | Result |\n|------------|--------|\n| `/legacytools on` | `legacy tools: ON, force: OFF` — model may use `<tool_calls>` XML; native API tools stay available |\n| `/legacytools off` | Both legacy and force off |\n| `/legacytools force on` | `legacy tools: ON, force: ON` — native API tools disabled; model must use XML |\n| `/legacytools force off` | Legacy stays on; force off |\n\nUseful for text-only or unreliable native function-calling backends. Details: [Configuration — `[tools]`](configuration.md#tools-legacy-xml-tool-calling), [Agent turn pipeline](../architecture/agent-turn-pipeline.md#legacy-xml-tool-calling).\n\n### `/cursortools`\n\n**Deprecated.** Cursor built-in tools (Read, Shell, Edit, …) no longer run on your project. Solomon registers native tools (`orchestrate`, `searchTools`, `searchSkill`, `loadSkill`, …) with the Cursor SDK and executes them in Go.\n\nThe command appears in `/help`, tab completion, and dispatch **only after** Cursor API is configured.\n\n| Invocation | Result |\n|------------|--------|\n| `/cursortools on` | Error — deprecated; use `orchestrate`, `searchTools`, `searchSkill`, `loadSkill` |\n| `/cursortools off` or `/cursortools` | `cursor native tools: deprecated and disabled` — persists `cursor_internal_tools = false`, restarts sidecar |\n\nDetails: [Configuration — Cursor integration](configuration.md#cursor-integration-tool-execution), [Cursor integration (architecture)](../architecture/cursor-integration.md).\n\nImplementation: [Skills and slash](../architecture/skills-and-slash.md).\n\n## See also\n\n- [Installation and PATH](installation.md)\n- [Configuration](configuration.md)\n- [Project instructions](project-instructions.md)\n- [Terminal setup](terminal-setup.md)\n- [Data layout](data-layout.md)\n- [Runtime and REPL](../architecture/runtime-and-repl.md)\n- [Plan vs build](../architecture/plan-vs-build.md)\n\n`/regenerate` rigenera la risposta all’ultimo messaggio utente mantenendo gli allegati e il contesto precedente. Nel terminale pulisce lo schermo e ristampa la conversazione. Nella GUI è disponibile anche dal tasto Resend tra elimina e copia dell’ultimo messaggio utente. La risposta precedente viene sostituita; eventuali modifiche ai file già effettuate non vengono annullate.\n'})))()}function rt(){let[e,t]=(0,X.useState)($?.path??``),[n,i]=(0,X.useState)(``),[a,o]=(0,X.useState)(()=>new Set([st($?.path??``)])),s=n.trim().toLocaleLowerCase(),c=(0,X.useMemo)(()=>Q.filter(e=>!s||`${e.path} ${e.title}`.toLocaleLowerCase().includes(s)),[s]),l=(0,X.useMemo)(()=>ot(c),[c]),u=c.find(t=>t.path===e)??$;function d(e){t(e),o(t=>new Set(t).add(st(e)))}function f(e){o(t=>{let n=new Set(t);return n.has(e.path)?n.delete(e.path):n.add(e.path),n})}let p=(0,X.useMemo)(()=>s?new Set([...a,...Object.keys(l).filter(Boolean)]):a,[a,s,l]);return(0,Z.jsxs)(`section`,{"aria-label":`Solomon documentation`,className:`settings-docs`,children:[(0,Z.jsxs)(`header`,{className:`settings-docs-header`,children:[(0,Z.jsx)(`div`,{children:(0,Z.jsx)(`h1`,{children:u?.title??`Docs`})}),u?(0,Z.jsx)(`code`,{children:u.path}):null]}),(0,Z.jsxs)(`div`,{className:`settings-docs-layout`,children:[(0,Z.jsxs)(`nav`,{"aria-label":`Documentation files`,className:`settings-docs-files`,children:[(0,Z.jsxs)(`label`,{className:`settings-docs-search`,children:[(0,Z.jsx)(lt,{}),(0,Z.jsx)(`input`,{"aria-label":`Filter documentation`,onChange:e=>i(e.target.value),placeholder:`Filter docs`,type:`search`,value:n})]}),(0,Z.jsxs)(`div`,{className:`settings-docs-file-list`,children:[(0,Z.jsx)(r,{depth:0,entries:l,expandedDirectories:p,iconMode:`folders-chat`,nameFilter:``,onOpenFile:e=>d(e.path),onToggleDirectory:f,parentPath:``,selectedPath:u?.path}),l[``]?.length?null:(0,Z.jsx)(`p`,{className:`settings-docs-empty`,children:`No documentation matches this search.`})]})]}),(0,Z.jsx)(`article`,{className:`settings-docs-article`,children:u?.path.endsWith(`.md`)?(0,Z.jsx)(te,{components:{a:({children:e,href:t,...n})=>{let r=ct(t,u.path);return r?(0,Z.jsx)(`a`,{...n,href:`#${r}`,onClick:e=>{e.preventDefault(),d(r)},children:e}):(0,Z.jsx)(`a`,{...n,href:t,rel:`noreferrer`,target:`_blank`,children:e})},input:e=>(0,Z.jsx)(`input`,{...e,"aria-label":`Documentation task`,disabled:!0})},remarkPlugins:[ee],children:u.content}):(0,Z.jsx)(`p`,{className:`settings-docs-empty`,children:`No documentation is available.`})})]})]})}function it(e,t){return t.match(/^#\s+(.+)$/m)?.[1]?.trim()||e}function at(e,t){return e===`README.md`?-1:t===`README.md`?1:e.localeCompare(t)}function ot(e){let t={"":[]};for(let n of e){let e=n.path.split(`/`),r=``;for(let n of e.slice(0,-1)){let e=r?`${r}/${n}`:n;t[r]??=[],t[r].some(t=>t.path===e)||t[r].push({isDirectory:!0,name:n,path:e}),t[e]??=[],r=e}let i=e.at(-1)??n.path;t[r]??=[],t[r].push({isDirectory:!1,name:i,path:n.path})}for(let e of Object.values(t))e.sort((e,t)=>e.isDirectory===t.isDirectory?e.name.localeCompare(t.name):e.isDirectory?-1:1);return t}function st(e){return e.includes(`/`)?e.slice(0,e.lastIndexOf(`/`)):``}function ct(e,t){if(!e||e.startsWith(`#`)||/^[a-z][a-z\d+.-]*:/i.test(e))return;let[n]=e.split(`#`);if(!n||!n.endsWith(`.md`))return;let r=new URL(`https://solomon.local/docs/${t}`),i=new URL(n,r).pathname.replace(/^\/docs\//,``);return Q.some(e=>e.path===i)?i:void 0}function lt(){return(0,Z.jsxs)(`svg`,{"aria-hidden":`true`,viewBox:`0 0 24 24`,children:[(0,Z.jsx)(`circle`,{cx:`11`,cy:`11`,r:`6.5`}),(0,Z.jsx)(`path`,{d:`m16 16 4 4`})]})}var X,Z,Q,$;function ut(){return(ut=e((()=>{c(),u(),f(),ne(),ie(),h(),_(),v(),b(),S(),w(),E(),O(),A(),M(),P(),I(),R(),B(),H(),W(),K(),J(),se(),le(),de(),pe(),he(),_e(),ye(),xe(),Ce(),Te(),De(),ke(),je(),Ne(),Fe(),Le(),ze(),Ve(),Ue(),Ge(),qe(),Ye(),Ze(),Y(),et(),nt(),X=t(),a(),o(),i(),Z=n(),Q=Object.entries(Object.assign({"../../../docs/README.md":s,"../../../docs/architecture/README.md":l,"../../../docs/architecture/agent-turn-pipeline.md":d,"../../../docs/architecture/checkpoints.md":p,"../../../docs/architecture/cloak.md":re,"../../../docs/architecture/cursor-integration.md":m,"../../../docs/architecture/llm-layer.md":g,"../../../docs/architecture/mcp-integration.md":ae,"../../../docs/architecture/native-tools.md":y,"../../../docs/architecture/overview.md":x,"../../../docs/architecture/package-index.md":C,"../../../docs/architecture/plan-vs-build.md":T,"../../../docs/architecture/research.md":D,"../../../docs/architecture/runtime-and-repl.md":k,"../../../docs/architecture/runtime-orchestration.md":j,"../../../docs/architecture/runtime-repl.md":N,"../../../docs/architecture/runtime.md":F,"../../../docs/architecture/server.md":L,"../../../docs/architecture/sessions-and-storage.md":z,"../../../docs/architecture/skills-and-slash.md":V,"../../../docs/architecture/startup-and-cli.md":U,"../../../docs/architecture/supporting-packages.md":G,"../../../docs/architecture/usage.md":q,"../../../docs/development/README.md":oe,"../../../docs/development/building-and-releases.md":ce,"../../../docs/development/chat-performance.md":ue,"../../../docs/development/contributing.md":fe,"../../../docs/development/cookbook.md":me,"../../../docs/development/gui-side-panels.md":ge,"../../../docs/development/logging.md":ve,"../../../docs/development/memory-diagnostics.md":be,"../../../docs/development/memory-usage.md":Se,"../../../docs/development/recent-improvements.md":we,"../../../docs/development/testing.md":Ee,"../../../docs/development/upgrade-verification.md":Oe,"../../../docs/development/wiki.md":Ae,"../../../docs/features.md":Me,"../../../docs/user-guide/README.md":Pe,"../../../docs/user-guide/acp.md":Ie,"../../../docs/user-guide/configuration.md":Re,"../../../docs/user-guide/data-layout.md":Be,"../../../docs/user-guide/image-previews.md":He,"../../../docs/user-guide/installation.md":We,"../../../docs/user-guide/interface-and-terminal.md":Ke,"../../../docs/user-guide/programming-languages.md":Je,"../../../docs/user-guide/project-instructions.md":Xe,"../../../docs/user-guide/terminal-setup.md":Qe,"../../../docs/user-guide/troubleshooting.md":$e,"../../../docs/user-guide/usage-and-commands.md":tt})).map(([e,t])=>{let n=e.replace(/^\.\.\/\.\.\/\.\.\/docs\//,``);return{content:t,path:n,title:it(n,t)}}).sort((e,t)=>at(e.path,t.path)),$=Q.find(e=>e.path===`README.md`)??Q[0]})))()}ut();export{rt as DocsViewer};