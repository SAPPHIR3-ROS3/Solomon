# Checkpoints

## Purpose

Version messages within a session with checkpoint sequences and branch suffixes; support goto/truncate flows and REPL prompt prefixes; retained legacy git OID metadata on the session record.

## Packages and files

| Package / file | Responsibility |
|----------------|----------------|
| `internal/checkpoint/` | `Bump`, `StampMsg`, labels, truncate, timelines, full id types |
| `internal/checkpoint/staging/` | Edit log, workspace restore |
| `internal/agent/runtime/checkpoint.go` | `ApplyGotoCheckpoint`, staging |
| `internal/agent/commands/checkpoint_cmds.go` | Slash checkpoint UX |
| `internal/chatstore/checkpoint_sync.go` | Load-time checkpoint migration and reconciliation |

## Key functions

| Function | Behavior |
|----------|----------|
| `checkpoint.Bump` | Advance `CheckpointLast` for user, assistant and tool checkpoints |
| `checkpoint.StampMsg` | Attach seq/branch to message |
| `FormatReplPromptPrefix` | `You: ` prompt shows next checkpoint tag |
| `FormatLinePrefix` | Prefix on echoed user/assistant lines |
| `Runtime.ApplyGotoCheckpoint` | Restore staged workspace files then rewind session to a checkpoint id |

## Checkpoint display

Tags look like `[#012]` or `[#012b]` when a branch suffix is active (`FormatCheckpointTag`).
Tool and transcript output keeps the checkpoint tag on the first visual row; wrapped or multiline continuation rows use the checkpoint continuation gutter instead of repeating the full tag. Terminal-aware wrapping also accounts for the live output descriptor when output is routed through the runtime mux.

## Goto flow (conceptual)

```mermaid
flowchart TD
  user["/goto checkpoint-id"]
  parse[Resolve FullCheckpointID]
  apply[ApplyGotoCheckpoint]
  trunc[Truncate messages after target]
  persist[persistSession]
  user --> parse --> apply --> trunc --> persist
```

Exact slash names and branch rules: [`checkpoint_cmds.go`](../../internal/agent/commands/checkpoint_cmds.go).

## File staging

File mutation tools record a per-session staging log under `chats/<session-id>/staging/` (baselines on first touch, operations in the order they happened, tagged with checkpoint seq and branch suffix). `ApplyGotoCheckpoint` and `ApplyRewindCheckpoint` replay the baselines and the operations that belong to the target's timeline (`checkpoint.NewTimeline`) on the project root, then change the transcript.

- An edit belongs to the checkpoint of the chat when it happens. A synchronous subagent uses the tool call that started it; a background subagent uses the chat's latest checkpoint at the time of each edit. The subagent's own checkpoint numbers only label its transcript.
- `/goto` keeps the edits of every branch, so jumping back to a branch restores its files. Branch suffixes are unique within a session.
- `/rewind` removes the discarded edits from the log, because later checkpoints reuse their numbers.
- Compaction restarts the numbers. Edits made before it become part of the starting state and are never undone (`Store.EnterEpoch`).
- Shell commands are undone when their text names the files they change, as `mv`, `rm`, `sed -i` and `>` do. Directories are followed up to 1000 files and 64 MiB per command. When a discarded command changed something else, both commands say that it may not have been undone completely.
- Both commands first stop the chat's background subagents and scripts and drop their undelivered results. Shell processes started with `sdk.StartShell` keep running.

## Git OID

`Session.LastCommitOID` and the matching pre-compaction field remain in the stored format for older transcripts. Current checkpoint hooks do not update them from workspace Git state; `checkpoint_sync.go` repairs and reconciles checkpoint numbers.

## Extension points

- New checkpoint operations: extend `checkpoint` package and slash commands together.

## Related code

- [`internal/checkpoint/label.go`](../../internal/checkpoint/label.go)
- [`internal/agent/runtime/checkpoint.go`](../../internal/agent/runtime/checkpoint.go)

## See also

- [Sessions and storage](sessions-and-storage.md)
- [Runtime and REPL](runtime-and-repl.md)
