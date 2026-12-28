# Runtime hub

## Purpose

[`internal/agent/runtime/`](../../internal/agent/runtime/) is Solomon's orchestration core: the `Runtime` type, REPL loop wiring, LLM turn execution, tool dispatch, MCP, checkpoints, and integrations. This page is the **index**; detail lives in linked articles.

## Subpackages (shape)

```mermaid
flowchart TB
  cmd[cmd/solomon]
  repl_run[repl_run.go Run]
  repl_pkg[repl/]
  replcomplete[replcomplete/]
  slash_deps[slash_deps.go]
  turns[turns.go]
  bridge[bridge.go]
  turnloop[turnloop/]
  core[core.go]
  exec[exec.go]
  cmd --> repl_run
  repl_run --> repl_pkg
  repl_pkg --> slash_deps
  repl_pkg --> turns
  turns --> bridge --> turnloop
  turnloop --> core
  turnloop --> exec
  repl_pkg --> replcomplete
  repl_run --> core
```

**Flow:** `Runtime.Run` ([`repl_run.go`](../../internal/agent/runtime/repl_run.go)) builds a [`repl.Loop`](../../internal/agent/runtime/repl/loop.go). Chat lines call `onUserMessage` → [`runAgentTurns`](../../internal/agent/runtime/bridge.go), which delegates to [`turnloop.Run`](../../internal/agent/runtime/turnloop/loop.go). Slash lines call [`Runtime.handleSlash`](../../internal/agent/runtime/slash_deps.go) → [`slash.Dispatch`](../../internal/agent/slash/dispatch.go).

## Articles

| Article | Topics |
|---------|--------|
| [Runtime — REPL input](runtime-repl.md) | Raw-mode editor, completion, `@` mentions, highlight, shell history |
| [Runtime — orchestration](runtime-orchestration.md) | Turns, tools, MCP, legacy XML, nested subagent, CI mode, checkpoints |
| [Deep research](research.md) | Background research jobs, internal web adapters, persistence, and cross-surface status |
| [Agent turn pipeline](agent-turn-pipeline.md) | Stream loop sequence, compaction, legacy XML rules |
| [Checkpoints](checkpoints.md) | `/goto`, staging, file restore |

## Root file map

| File | Responsibility | Called from / calls |
|------|----------------|---------------------|
| [`core.go`](../../internal/agent/runtime/core.go) | `NewRuntime`, `RunPromptOnce`, `systemPrompt`, `persistSession`, session mutation | `cmd`, REPL callbacks, `turns` |
| [`state.go`](../../internal/agent/runtime/state.go) | `Runtime` struct | runtime methods |
| [`bridge.go`](../../internal/agent/runtime/bridge.go) | `runAgentTurns`, runtime adapter for `turnloop.Run` | user messages, `RunPromptOnce` |
| [`turnloop/`](../../internal/agent/runtime/turnloop/) | Stream + tool loop, compaction, SIGINT cancel | `bridge` |
| [`repl_run.go`](../../internal/agent/runtime/repl_run.go) | `Run` — banner, MCP goroutine, `repl.Loop` wiring, clipboard hooks | `cmd` |
| [`turns.go`](../../internal/agent/runtime/turns.go) | `onUserMessage`, mention/attachment expansion, user-message persistence | `repl/loop`, `RunPromptOnce` |
| [`exec.go`](../../internal/agent/runtime/exec.go) | `execTool`, `toolEnv` → `tools.Exec` | `turnloop`, nested loop |
| [`legacy.go`](../../internal/agent/runtime/legacy.go) | `ResolveTurnInvocations`, legacy config helpers | `turnloop`, nested loop |
| [`tool_print.go`](../../internal/agent/runtime/tool_print.go) | Terminal tool lines, legacy stream writer setup, correction messages | `turnloop`, nested loop |
| [`nested.go`](../../internal/agent/runtime/nested.go) | `runNested`, subagent stream (agent tools + custom prompt support) | `tools/subagent` |
| [`mcp.go`](../../internal/agent/runtime/mcp.go) | `InitMCP`, native `toolParams`; MCP catalog for deferred discovery | `Run`, `turns` |
| [`slash_deps.go`](../../internal/agent/runtime/slash_deps.go) | `slashDeps`, `handleSlash`, `commands.Deps` callbacks | `repl/loop` |
| [`usershell.go`](../../internal/agent/runtime/usershell.go) | `runUserShellLine` for `!` / shell-first lines | `repl/loop` |
| [`checkpoint.go`](../../internal/agent/runtime/checkpoint.go) | `ApplyGotoCheckpoint`, edit staging on rewind | slash `/goto`, `turns` |
| [`instructions.go`](../../internal/agent/runtime/instructions.go) | Activate `AGENTS.md` dirs after tools/shell touch paths | `exec`, `shell` |
| [`ci_run.go`](../../internal/agent/runtime/ci_run.go) | `exec --json` / `--jsonl` event emission, machine-mode stream opts | `RunPromptOnce`, `turns` |
| [`deferred_chat_title.go`](../../internal/agent/runtime/deferred_chat_title.go) | Background chat title finalize after first turn | `turns` |
| [`cursor_sidecar.go`](../../internal/agent/runtime/cursor_sidecar.go) | `ensureCursorSidecar` for Cursor API provider | `/connect`, tool env |
| [`cursor_native_display.go`](../../internal/agent/runtime/cursor_native_display.go) | Legacy Cursor native tool event display (deprecated with `cursor_internal_tools`) | stream callbacks |
| [`update.go`](../../internal/agent/runtime/update.go) | Daemon release status, startup upgrade request, `/update` | `Run`, `/update` |
| [`restart.go`](../../internal/agent/runtime/restart.go) | `ErrRestartSolomon` sentinel | `cmd` compatibility check |
| [`replcomplete_runtime.go`](../../internal/agent/runtime/replcomplete_runtime.go) | Implement `replcomplete.SessionSource` for `EnvFrom` | `repl_run` |

## Subpackage map

| Path | Role | Detail |
|------|------|--------|
| [`repl/`](../../internal/agent/runtime/repl/) | Interactive input loop, editor, banner, display | [Runtime — REPL input](runtime-repl.md) |
| [`replcomplete/`](../../internal/agent/runtime/replcomplete/) | Tab completion and `@` index | [Runtime — REPL input](runtime-repl.md#tab-completion-replcomplete) |
| [`multiline/`](../../internal/agent/runtime/multiline/) | Bracketed paste, terminal raw mode, platform stdin | [Runtime — REPL input](runtime-repl.md#multiline-terminal-modes) |
| [`repl/replhl/`](../../internal/agent/runtime/repl/replhl/) | Draft-line syntax highlight | [Runtime — REPL input](runtime-repl.md#input-highlight-replhl) |
| [`repl/shellhist/`](../../internal/agent/runtime/repl/shellhist/) | History for shell/`!` lines | [Runtime — REPL input](runtime-repl.md) |
| [`repl/shelllex/`](../../internal/agent/runtime/repl/shelllex/) | Shell tokenization for highlight/completion | [Runtime — REPL input](runtime-repl.md) |

## `Runtime` fields (reference)

| Field | Role |
|-------|------|
| `RL` | readline instance — terminal writers/width; prompt editing is in `repl` editor |
| `Backend`, `Model`, `Cfg`, `Prov` | Active LLM provider |
| `ProjHex`, `ProjRoot` | Canonical workspace |
| `Mode` | `agent` or `chat` |
| `Session` | In-memory transcript |
| `EphemeralSession` | Skip `chatstore` writes |
| `ReplShellFirst` | Plain lines → shell; `!` → chat |
| `MCP` | Connected MCP manager |
| `ToolOut` | Tool result truncation/spill |
| `Instructions` | Cached `AGENTS.md` loader |
| `EventSink`, `FailOnToolError` | CI / machine output |
| `CompactionThresholdTokens` | Auto `/summarize` threshold |
| `stagingCache` | Checkpoint file snapshots for `/goto` |

Full struct: [`state.go`](../../internal/agent/runtime/state.go).

## Debug playbook

| Symptom | Start here | Tests |
|---------|------------|-------|
| Tab completion wrong / missing | [`repl/editor/edit.go`](../../internal/agent/runtime/repl/editor/edit.go) `complete`, [`replcomplete/`](../../internal/agent/runtime/replcomplete/) | [`test/repl_complete_test.go`](../../test/repl_complete_test.go), [`test/repl_complete_path_test.go`](../../test/repl_complete_path_test.go), [`test/repl_complete_shell_test.go`](../../test/repl_complete_shell_test.go) |
| `@` picker or expansion broken | [`repl/editor/at_picker.go`](../../internal/agent/runtime/repl/editor/at_picker.go), [`internal/atmention/`](../../internal/atmention/) | [`test/atmention_test.go`](../../test/atmention_test.go) |
| Multiline / paste / image paste | [`repl/editor/read.go`](../../internal/agent/runtime/repl/editor/read.go), [`multiline/`](../../internal/agent/runtime/multiline/) | [`test/repl_editor_test.go`](../../test/repl_editor_test.go), [`test/session_images_test.go`](../../test/session_images_test.go) |
| Slash unknown or `/skill:` wrong | [`slash/dispatch.go`](../../internal/agent/slash/dispatch.go), [`slash_deps.go`](../../internal/agent/runtime/slash_deps.go) | [`test/slash_dispatch_test.go`](../../test/slash_dispatch_test.go) |
| Turn hangs / SIGINT odd | [`turnloop/loop.go`](../../internal/agent/runtime/turnloop/loop.go) `Run` | [`test/legacy_runtime_test.go`](../../test/legacy_runtime_test.go) |
| Legacy XML tools | [`legacy.go`](../../internal/agent/runtime/legacy.go), [`tool_print.go`](../../internal/agent/runtime/tool_print.go) | [`test/legacy_tools_test.go`](../../test/legacy_tools_test.go) |
| Subagent timeout / nested prompt | [`nested_persist.go`](../../internal/agent/runtime/nested_persist.go), [`nested.go`](../../internal/agent/runtime/nested.go) | — |
| `/goto` transcript or files wrong | [`checkpoint.go`](../../internal/agent/runtime/checkpoint.go), [Checkpoints](checkpoints.md) | [`test/checkpoint_staging_test.go`](../../test/checkpoint_staging_test.go), [`test/checkpoint_truncate_test.go`](../../test/checkpoint_truncate_test.go) |
| `exec --jsonl` events | [`ci_run.go`](../../internal/agent/runtime/ci_run.go) | [`test/cievents_test.go`](../../test/cievents_test.go) |
| Cursor sidecar / native tools display | [`cursor_sidecar.go`](../../internal/agent/runtime/cursor_sidecar.go), [`cursor_native_display.go`](../../internal/agent/runtime/cursor_native_display.go) | [Cursor integration](cursor-integration.md#debug-playbook), [`test/cursor_native_display_test.go`](../../test/cursor_native_display_test.go), [`test/stream_cursor_tool_test.go`](../../test/stream_cursor_tool_test.go) |
| Autoupdate / restart | [`update.go`](../../internal/agent/runtime/update.go), [`restart.go`](../../internal/agent/runtime/restart.go) | [`test/updater_test.go`](../../test/updater_test.go), [`test/commands_update_test.go`](../../test/commands_update_test.go) |

Disable completion: `SOLOMON_NO_COMPLETE=1`. Disable autosuggest ghost text: `SOLOMON_NO_AUTOSUGGEST=1`.

## Extension points

| Change | Where |
|--------|-------|
| REPL keys / redraw | [`repl/editor/read.go`](../../internal/agent/runtime/repl/editor/read.go), [`repl/editor/refresh.go`](../../internal/agent/runtime/repl/editor/refresh.go) |
| New slash command | [`commands/builtin_slash.go`](../../internal/agent/commands/builtin_slash.go) — not runtime, wired via `slash_deps` |
| Turn loop / tools | [`turnloop/loop.go`](../../internal/agent/runtime/turnloop/loop.go), [`exec.go`](../../internal/agent/runtime/exec.go) |
| System prompt sections | [`core.go`](../../internal/agent/runtime/core.go) `systemPrompt` |

REPL tests can import editor helpers via [`repl/editor/editorhistory.go`](../../internal/agent/runtime/repl/editor/editorhistory.go) (test-only exports).

## See also

- [Overview](overview.md)
- [Startup and CLI](startup-and-cli.md)
- [Agent turn pipeline](agent-turn-pipeline.md)
- [Skills and slash](skills-and-slash.md)
