# Agent turn pipeline

## Purpose

After a user message is recorded, Solomon loops: build system prompt and tools → stream assistant → persist → execute tool calls → repeat until the model returns without tools and pending background completions are delivered. Optional auto-compaction and usage footers apply.

## Packages and files

| Package / file | Responsibility |
|----------------|----------------|
| `internal/agent/runtime/turns.go`, `bridge.go` | `onUserMessage`, `runAgentTurns` → `turnloop.Run` |
| `internal/agent/runtime/turnloop/` | Streaming, tool batches, compaction, interrupts and completion delivery |
| `internal/agent/runtime/legacy.go` | `ResolveTurnInvocations`, legacy config helpers |
| `internal/tooling/legacy_stream.go`, `legacy_xml.go` | Legacy `<tool_calls>` streaming parser |
| `internal/tooloutput/` | Post-tool output compression, truncation notices and spill to `temp/` |
| `internal/agent/runtime/ci_run.go` | CI `run_start` / stream events / `run_end` when `EventSink` set |
| `internal/agent/cievents` | Event schema v1, JSONL emitter, JSON collector |
| `internal/agent/runtime/core.go` | `systemPrompt`, `persistSession`, snapshots |
| `internal/agent/runtime/btw/` | Transient `/btw` side questions, output mux, transcript snapshot filtering |
| `internal/agent/runtime/exec.go` | `execTool` → `tools.Exec` |
| `internal/llm/stream/completion.go` | OpenAI-compatible `StreamAssistantTurn`; runtime calls `CompletionBackend.StreamTurn` |
| `internal/agent/tools/params.go` | OpenAI tool definitions per mode |
| `internal/agent/commands/summarize.go` | Compaction when over token threshold |
| `internal/agent/filedigest/` | Facts and lines of the files still needed, kept in the compaction summary |

## Key functions

| Function | Behavior |
|----------|----------|
| `onUserMessage` | Shell/`!` bypass; checkpoint bump; append user message; persist; `runAgentTurns` |
| `runAgentTurns` | SIGINT cancel; loop stream + tools until done |
| `systemPrompt` | Agent or chat template + tool dump + MCP catalog + syntax rules |
| `ResolveTurnInvocations` | Native tool_calls vs legacy XML; rejects native when `[tools].legacy_force` |
| `toolParams` | Native tools for current `Mode`, plus `buildPlan` when planning in agent mode; `loadTurnInstructions` omits schemas when legacy force |
| `CompletionBackend.StreamTurn` | Provider stream, reasoning/content and tool calls; OpenAI-compatible streams use `llm.StreamAssistantTurn` |
| `execTool` | Parse one invocation, call `tools.Exec` with `Env` |
| `applyToolOutput` | Truncate oversized tool JSON before persist/LLM (`internal/tooloutput`) |
| `persistSession` | Write through `chatstore` to SQLite when the session is eligible for persistence and not ephemeral |

### Tool-call batches

When a native assistant turn contains multiple tool calls, `turnloop` prepares
all calls and executes them concurrently through `runtime/toolbatch`. Results
and checkpointed tool messages are then applied and persisted in the model's
original order, so concurrency does not reorder the transcript or API events.
The nested subagent loop also preserves result order, but can run adjacent
`subagent` calls together. Other legacy XML calls stay sequential because that
protocol has no parallel-call signal. Separate `orchestrate` runs also use separate sandbox workers while the shared worker is
busy; calls inside one Go script follow the script's own control flow, and
`sdk.Parallel` runs independent parts of a script as concurrent branches (see
[Plan vs build](plan-vs-build.md#parallel-branches)). `subagent`, `switchMode`, `settings` and `customizeUI` keep the main loop's
batch sequential because they mutate shared runtime state. Turns from the LLM remain sequential because
each later turn can depend on preceding results.

Concurrent calls share these locks:

- File writes and `shell` commands that may write take one global file-change
  lock, because file-change tracking snapshots the files around each of them.
  Waiters inside the daemon are queued in arrival order before the
  cross-process `flock`. After 3 seconds a tool stops waiting and runs
  alongside the one that holds the lock.
- `editFile` and language server edits also lock each file they change, across
  processes, so two agents never overwrite each other's edit. `editFile` reads
  the file again right before writing, to include changes from other programs.
  Agents can also reserve files for longer: see
  [File locks between agents](native-tools.md#file-locks-between-agents).
- [`internal/agent/shellscope/`](../../internal/agent/shellscope/) reads the
  command to decide what a `shell` call may change. Read-only commands (searches,
  Git queries, test runs) take no lock and record no changes. Commands with
  explicit targets record only those paths. Any other command records every
  change in the project, except files that another tool edited meanwhile; a file
  changed by another program in that time is still attributed to the chat.
- Calls to the same MCP server run one at a time, in arrival order. Cloak
  browser operations are serialized by the Cloak client.
- Reads and network calls are not locked.
- When an approval is accepted or denied once, pending requests for the same
  action in the same chat get the same answer. Prompt-based approvals (ACP)
  are shown one at a time.

## Turn loop (sequence)

```mermaid
sequenceDiagram
  participant User
  participant RT as Runtime
  participant LLM as llm
  participant Store as chatstore
  participant Tools as agent_tools

  User->>RT: message
  RT->>Store: append user persist
  RT->>RT: systemPrompt toolParams
  loop until no tool invocations or pending completions
    RT->>RT: compact before request if over threshold
    RT->>RT: reload instructions after compaction or mode switch
    RT->>LLM: Backend.StreamTurn
    LLM-->>RT: content optional native tool_calls usage
    RT->>Store: append assistant persist
    RT->>RT: ResolveTurnInvocations native or legacy XML
    alt invocations
      par execute independent calls
        RT->>Tools: execTool calls concurrently
        Tools-->>RT: results
      end
      RT->>RT: order results by model position
      RT->>RT: applyToolOutput truncate/spill if over limit
      RT->>Store: tool messages persist
    end
  end
  RT->>RT: cut eligible tool history
```

The main loop checks its tool budget between batches: it stops after at least 256 tool executions or six identical invocation batches. Orchestrate compile retries stop after three failures, or when the same source produces the same compile error twice (`turnloop/hook.go`, `turnloop/compile_retry.go`).

## Interrupt handling

`runAgentTurns` installs a signal handler that cancels the run context with `errUserStopGeneration`. Partial terminal output may be visible; rejected accumulator chunks are not persisted (`llm.ErrStreamAccumulatorRejected`).

## `/btw` side stream

In interactive non-machine mode, `runAgentTurns` wraps terminal output in `btw.OutputMux` and starts a `/btw` listener. Pressing `/` during streaming switches the mux to buffer main output, restores the terminal to the normal multiline editor with `/btw ` prefilled, and then runs a transient `StreamText` request with `systemPromptBtw` and no tools. The side question is built from a snapshot of completed chat messages and is not appended to `chatstore`.

After the side stream finishes, Solomon waits `btw.CatchUpPause` seconds, unless another `/btw` is queued, then flushes the buffered main output and resumes live streaming. The listener and terminal acquisition live in `internal/agent/runtime/btw/listener` and `internal/agent/runtime/btw/input`, with platform-specific readiness checks for Unix and Windows consoles.

## Machine-readable output (`exec --json` / `--jsonl`)

When `Runtime.EventSink` is set (from `solomon exec` / `temp exec` with `--json` or `--jsonl`), `runAgentTurns` emits structured events instead of ANSI transcript lines: `assistant_start`, `assistant_delta` (via `llm.StreamOpts.OnDelta`), `assistant_retry` (the request is sent again: discard the deltas of this turn), `assistant_queued` (the request waits for resources; position 0 means admitted), `assistant_end`, `tool_start`, `tool_result`, then `run_end` with exit metadata. Subagent timeout in this mode returns exit code `6` without prompting on stdin. See [Usage and commands — machine output](../user-guide/usage-and-commands.md#machine-readable-output---json---jsonl) and [Startup and CLI](startup-and-cli.md).

## Deferred chat title

In non-machine, persisted REPL sessions, a placeholder id after the first turn schedules `scheduleDeferredChatTitleFinalize` (`deferred_chat_title.go`). Daemon prompt turns instead call `FinalizeChatTitle` alongside the assistant request and keep the chat id stable (`internal/server/prompt_turn.go`).

## Legacy XML tool calling

When `[tools].legacy` is enabled in config (or toggled with `/legacytools`), the assistant may emit tool invocations as a `<tool_calls>` XML block in streamed text instead of native API `tool_calls`. `LegacyStreamWriter` buffers the block during streaming, formats output like native tools (intent line, then `Tool:` line), and stops the stream at `</tool_calls>`.

| Mode | API `Tools` in request | Resolution |
|------|------------------------|------------|
| default | native schemas | native `tool_calls` only |
| `[tools].legacy = true` | native schemas | native preferred; XML parsed if no native calls |
| `[tools].legacy_force = true` | empty | native rejected; XML required |

Malformed XML, invalid JSON in `<args>`, or unknown tool names interrupt the stream, show a system error, and inject a correction user message for retry. XML tool names are validated against native names for the current mode plus XML-compatible deferred names in agent mode. Shell and MCP calls go through `orchestrate`. Cursor API ignores XML fallback unless legacy force is enabled.

See [Configuration — `[tools]`](../user-guide/configuration.md#tools-legacy-xml-tool-calling) and [Native tools](native-tools.md).

## Nested agents

The `subagent` tool enters [`subagent_run.go`](../../internal/agent/runtime/subagent_run.go), which starts the isolated loop in [`nested_persist.go`](../../internal/agent/runtime/nested_persist.go). Detail: [Runtime — orchestration](runtime-orchestration.md#nested-subagent).

| Step | Behavior |
|------|----------|
| Entry | `tools/subagent` → `Runtime.runSubagentTool` → `runNestedWithConfig` |
| Prompt | New native calls require `sysPromptPath` and `task`; file prompt merged with inherited instructions, saved prompt reused on resume |
| Tools | Agent-mode native schemas; legacy syntax appended for a custom prompt without an Available tools section, and deferred dump added when legacy force is on |
| Result | Synchronous run returns consolidated text and `status=done`; background run returns `subchatId` immediately and persists the result in the subchat |

Subchat persistence: [Sessions and storage](sessions-and-storage.md).

## Tool output limits

After each tool returns, `applyToolOutput` (via [`internal/tooloutput/`](../../internal/tooloutput/)) serializes the result and, when it exceeds configured **byte** or **line** thresholds (defaults: 64 KiB, 2048 lines), returns a `---TRUNCATED---` block with `full output at <path>` and writes the full payload to `projects/<project-id>/temp/`. `readFile` reopens a spill only for the chat that produced it, including after a restart or a chat rename. Spills are removed with their chat. Nested `sdk_tool_calls` never count towards the `orchestrate` limits. Optional overrides: `[tool_output]` in `config.toml`. `readFile` accepts optional `startLine` / `endLine` (1-based) for line-range reads before truncation runs. Details: [Supporting packages — Tool output spill](supporting-packages.md#tool-output-spill). Tests: [`test/tooloutput_test.go`](../../test/tooloutput_test.go).

## Tool output compression

Unless `tool_output.compress` is `false`, `applyToolOutput` also asks `tooloutput.Service.Compress` for a shorter version. `Message.Content` keeps what the user sees; the shorter version goes to `Message.APIContent`. Compression uses the original result, independently of display truncation, so an output above the limits can still reach the model in short form if the compressed result fits.

[`internal/compression`](../../internal/compression/) recognizes three kinds of text and leaves the rest alone. Its algorithms are ported from [Headroom](https://github.com/headroomlabs-ai/headroom) (Apache-2.0); the [notice](../../internal/compression/NOTICE) lists the ported parts and the changes:

| Kind | From | What stays |
|---|---|---|
| JSON array | 5 items and 800 bytes | About 15 items: every error, anomalies beyond 2 standard deviations, rare fields and statuses, first and last |
| Log | 50 lines | At most about 100 lines: errors with context, failures, distinct warnings, 3 stack traces, summaries |
| Search | 10 matches | Text of 100 matches, 10 per file, and the position of every match |

- Free slots go to exact matches with identifiers in the last user message, then to BM25 against the message, `intent` and arguments, then to an even sample.
- The result is used only below 80% of the original size, and only after the original is saved under `temp/`.
- For `orchestrate`, each long SDK result found verbatim in the output is compressed on its own. Text from `readFile` is never compressed.
- `tool output compressed`, `tool history cut` and `tool original reopened` log entries carry the sizes, the ranking variant and the reopened paths.

**History cuts.** At 25, 50 and 75% of the compaction threshold, `tooloutput.Service.CutHistory` reduces the outputs that arrived since the previous cut to one line and a reference. When the output includes `readFile` results, the line says that they may be out of date and that the files must be read again. It runs only when the model has finished without pending tool calls, or right before the next user message. From 85% the main chat skips the cut, because the next message compacts the history. `Message.CutLevel` marks the reduced results: their text never changes again, so the provider cache stays valid, and compaction starts over. `searchTools` and `loadSkill` results are never cut.

## Found tools

`searchTools` cards and the SDK guide reach the model once per context.

- **Repeated searches:** `CapabilityRegistry.UnseenSearchResult` ([`shown_tools.go`](../../internal/chatstore/shown_tools.go)) compares each card with the ones already in the messages or in the system prompt. Unchanged cards become names in `already_shown`; changed cards are sent whole. Only `Message.APIContent` is reduced: `Message.Content` stays complete. This does not depend on `tool_output.compress` and also applies to subagents.
- **Compaction:** `PinTools` copies the found tools and the SDK guide, unsummarized, to `prompt_tools` and `prompt_sdk`. `systemPrompt` lists them under Available tools in agent mode, and the turn loop reloads the prompt before the next request. The hidden `[Restored capabilities]` message carries only skills.
- **Provider cache:** the pinned set changes only at compaction, when the history is rewritten anyway. Later searches never change the system prompt.

### Files after a compaction

The summary request also asks, after the summary, for a `<file_digest>` block: for each file still needed, what was learned and the first and last line of the useful parts.

- **Real lines:** `filedigest.Render` finds the quoted lines in the current file, with the file access of the chat, and copies that part with its line numbers. A quote that is missing or appears more than once is dropped, so no line is invented.
- **Limits:** 150 lines per part and 32,000 characters in total, or a quarter of the compaction threshold as characters when that is lower. Parts that do not fit are listed by line numbers only.
- **Later compactions:** the digest is part of the summary, so the next summary can carry over what is still needed.
- **Failures:** a missing or cut block never loses the summary.

Tests: [`test/file_digest_test.go`](../../test/file_digest_test.go).

Tests: [`test/shown_tools_test.go`](../../test/shown_tools_test.go).

## Extension points

- New tool: implement in `internal/agent/tools/`, register in `params.go` and `exec.go` mode guards.
- Compaction: `compaction_threshold_tokens` in config; slash `/summarize`. Automatic compaction checks the last assistant's reported prompt tokens before the next request, including after completed tool batches. The first request for a new user message compacts from 85% of the threshold (`config.NextMessageCompactionTokens`), so a long turn is less likely to be interrupted by a summary. Cursor Sub uses an estimate of the system prompt, schemas and messages instead. A final reply does not trigger an extra request. Pending user messages remain intact after the summary, and the original transcript is archived. A failed summary stops the request without replacing history.

## Related code

- [`internal/agent/runtime/turns.go`](../../internal/agent/runtime/turns.go)
- [`internal/llm/stream/completion.go`](../../internal/llm/stream/completion.go)
- [`internal/tooloutput/service.go`](../../internal/tooloutput/service.go)

## See also

- [LLM layer](llm-layer.md)
- [Native tools](native-tools.md)
- [Plan vs build](plan-vs-build.md)
- [Checkpoints](checkpoints.md)
