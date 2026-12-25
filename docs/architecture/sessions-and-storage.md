# Sessions and storage

## Purpose

Persist chat transcripts as JSON per project, resolve storage paths from project id, and support listing, resume, images, subchat paths, and background-subagent lifecycle state.

## Packages and files

| Package / file | Responsibility |
|----------------|----------------|
| `internal/chatstore/store.go` | `Session`, `Message`, read/write, list |
| `internal/chatstore/images.go` | Image path repair and storage |
| `internal/chatstore/subchat.go` | Subagent chat paths and image helpers |
| `internal/chatstore/subsession.go` | Subagent records, statuses, active registry, and atomic persistence |
| `internal/chatstore/checkpoint_sync.go` | Git OID fields on session |
| `internal/paths/paths.go` | `SolomonHome`, chats, subagents, and image dirs |
| `internal/project/project.go` | `Resolve`, `projectsId.json` |

## Key types

| Type | Fields (high level) |
|------|---------------------|
| `Session` | `ID`, `Title`, `Messages`, checkpoint fields, `ImageFiles`, `ImageSeq`, usage metadata |
| `Message` | `Role`, `Content`, tool call ids, checkpoint stamp fields |
| `SubSession` | Stable subchat ID, title, messages, parent/tool-call linkage, status, role, reasoning, pending nested spawns |
| `ActiveSubagentsFile` | Process-level registry of background subagents currently running or queued |

## Key functions

| Function | Behavior |
|----------|----------|
| `WriteSession` / `ReadSession` | Atomic JSON under `projects/<hex>/chats/<id>.json` |
| `NewPlaceholderChatID` | Temporary id until title finalize |
| `ChatIDHex` | Stable id from title slug + timestamp |
| `ListRecent` / `SessionWithLatestUserMessage` | `/resume` and `/export last` helpers |
| `ChatsDir`, `SubchatsDir`, `PlansDir`, `TempDir` | Path helpers per project |
| `SubagentsDir`, `ScheduledSubagentPath`, `ActiveSubagentsPath` | Global scheduled-subagent records and active-run registry |
| `project.Resolve` | Canonical root + 64-char hex |

## Persistence rules (runtime)

- `Runtime.persistSession` writes only when `sessionFileCreated` and non-empty `Session.ID` and not `EphemeralSession`.
- Ephemeral mode: `solomon temp exec`, or `/temp` on an empty REPL chat (`commands.TempChat` sets `Runtime.EphemeralSession`). Transcript stays in memory; no `WriteSession` until the user starts a normal chat (`/new`, `/resume`, or first persisted message after leaving ephemeral mode). `/export current` can still archive an ephemeral transcript to markdown under `~/.solomon/exported/` (or `[export].path`).
- Legacy tool settings (`[tools].legacy`, `legacy_force`) are global in `config.toml`, not per-session. Deprecated `legacy_tools` fields in old session JSON are ignored.
- User/assistant/tool append paths call persist after mutation (see [Agent turn pipeline](agent-turn-pipeline.md)).

The changes made to files by a chat are kept in the `chat_file_ledger` table (schema version 15), separate from the session metadata. Listing chats, polling active agents and opening a transcript therefore never parse file contents. A session loaded without its ledger refuses to be saved. Opening an older database moves the ledgers once; older binaries refuse the upgraded database.

## Subagent persistence and lifecycle

Every non-ephemeral nested run has a stable ID derived from its parent chat, tool call, and spawn time. Its `SubSession` is written atomically as JSON before the nested stream starts and updated as messages, tool results, usage metadata, and status change.

Project-origin subagents are stored under:

```text
~/.solomon/projects/<project-id>/chats/subchats/<subchat-id>.json
```

Scheduled-origin subagents use the global directory:

```text
~/.solomon/subagents/<subchat-id>.json
```

While a background run is live, `~/.solomon/subagents/activeSubagents.json` records its ID, origin, status, session path, project, and spawn time. The in-memory registry owns cancellation and completion handles; the file is coordination and recovery metadata, not a second transcript.

Subsession statuses are:

| Status | Meaning |
|--------|---------|
| `running` | The nested stream is active or has been resumed in the background |
| `queued` | Work is waiting to be consumed by the runtime |
| `paused` | The run stopped because of timeout, cancellation of the context, or a recoverable error; it can be resumed |
| `done` | The nested stream completed without further tool calls |
| `cancelled` | The user explicitly cancelled the run; its transcript remains available |

`/subagent stop` cancels the live context and persists `paused`; `/subagent cancel` does the same with `cancelled`; `/subagent resume` starts a background continuation. The native tool can also resume with a new task. `interrupt: true` requires `resume` and cancels the active resumed context before appending the new task. Nested subagent requests made while the parent session is unavailable are stored as pending spawn metadata and consumed when a suitable parent session becomes available.

Ephemeral parent sessions do not create persistent subagent records. On process startup, stale `running` entries in the active-run registry are reconciled as paused coordination state; the transcript JSON remains the source of message and status data.

## On-disk layout

See [Data layout](../user-guide/data-layout.md) for the full `~/.solomon` tree diagram.

## Widgets

The deferred `createWidget` tool copies local files into `chats/<chat>/widgets/files/` (named by SHA-256) and records the widget in `chats/<chat>/widgets/widgets.json` with its type (inferred from the items, which must all be the same kind of media: image, video, audio, 3D or HTML page, otherwise creation fails; images make a `gallery`, videos a `video` widget and a single page an `html` widget, the other kinds are not supported yet), title, creation time and items (source path, MIME, size, dimensions, SHA-256). The widget ID is the first 8 hex digits of the SHA-256 of the widget JSON; on a collision within the chat a zero byte is appended to the hashed input until the ID is unique. Widgets belong to the root conversation, so subagents resolve to it through [`widgets.RootChat`](../../internal/widgets/root.go). They move when a placeholder chat gets its final ID and are deleted with the chat.

The agent shows a widget by writing a fenced block with language `widget` and the ID as its only line. The GUI renders it in place from `GET /chats/{chat}/widgets/{id}` and serves items from `/chats/{chat}/widgets/{id}/{index}`. Every read re-hashes the stored copy; a widget whose files changed is reported invalid and must be created again. In the terminal, [`terminalmedia.WidgetWriter`](../../internal/terminalmedia/widget_writer.go) wraps the streamed reply and replaces each top-level widget block with a thumbnail strip, and `/widget <id> [n]` opens a fullscreen carousel (see [Image previews](../user-guide/image-previews.md#widgets)).

HTML widgets show mockups and small interactive pages. `createWidget` takes the page as text in `html` (stored as `page.html`, up to 8 MiB) or as one `.html` item. The GUI fetches it and [`page.ts`](../../gui/src/chat/widgets/page.ts) prepends a Content-Security-Policy without network access, the theme's CSS variables and a small bridge, then [`PageWidget`](../../gui/src/chat/widgets/PageWidget.tsx) runs it in an `iframe` sandboxed to scripts and forms with an opaque origin. The bridge reports the content height (the frame grows until it fills the space between the top bar and the composer, then scrolls inside), hands `http(s)` and `mailto:` links to the browser, and provides `solomon.reply(text)`, which writes text in the chat's composer without sending it. Replies and links need a recent user action. A page that navigates away is closed. The page state lives only while the widget is mounted. The server sends stored items with `Content-Security-Policy: sandbox`, so opening their URL directly runs no script. The terminal prints the path of the stored page, or of each stored video, instead of a preview.

### Ready-made pages

Six deferred tools in [`visuals.go`](../../internal/agent/tools/visuals.go) build an HTML widget from data, so the agent does not write the page. [`internal/widgets/pages/`](../../internal/widgets/pages/) validates the request and joins it, as JSON, with the embedded script and style in `assets/`.

| Tool | Page | Reply to the composer |
|------|------|-----------------------|
| `createChart` | line, area, bar, horizontal, stacked, pie or scatter chart with tooltips, legend and data table | none |
| `createForm` | choices and fields; a single choice answers with one click | `Label: value` lines |
| `createMockup` | HTML variants in isolated frames, in tabs or side by side, optionally at a fixed viewport width | `Title: Variant` |
| `createCalculator` | inputs and formulas recomputed live; formulas accept only declared names, arithmetic and `Math` functions | values and results, when `Submit` is set |
| `createExplainer` | steps with text, static HTML or SVG, and code | none |
| `createComparison` | two images or two pages under a draggable divider | none |

The system prompt suggests them only on the web and desktop surfaces. `createWidget` remains the tool for galleries, videos and custom pages.

## Chat media

`generateImage`, `cropImage` and `generateVideo` keep their results in `chats/<chat>/media/`, next to the chat's widgets, so the project folder is not touched. Tools name these files `chat://<name>`: the scheme always resolves to the media of the current conversation (delegated chats share their main chat's folder), survives the rename of a new chat, and works at every Files access level. File tools can read such a path, `createWidget` and `cropImage` accept it, and every tool that writes refuses it; the shell does not know it.

The deferred `exportMedia` tool ([`export_media.go`](../../internal/agent/tools/export_media.go)) saves copies of a widget or of `chat://` files. The destination defaults to the project folder and goes through the same boundary as other writes: the project with Files `workspace`, the home directory with `user`, anywhere with `system`. Existing files are never overwritten (names in a folder get a number), and exports are tracked as file changes. A page the agent wrote as text is exported with the default theme and an inert `window.solomon.reply`, so it opens on its own in a browser; pages created from an `.html` file are exported unchanged.

Media is deleted with the chat, exported copies are not.

## Extension points

- New session fields: extend `Session` struct and migration in `FinishSessionLoad` if needed.
- Alternate storage: would replace `WriteSession`/`ReadSession` (not pluggable today).

## Related code

- [`internal/chatstore/store.go`](../../internal/chatstore/store.go)
- [`internal/chatstore/subsession.go`](../../internal/chatstore/subsession.go)
- [`internal/agent/subagent/registry.go`](../../internal/agent/subagent/registry.go)
- [`internal/project/project.go`](../../internal/project/project.go)

## See also

- [Checkpoints](checkpoints.md)
- [Runtime and REPL](runtime-and-repl.md)
- [LLM layer](llm-layer.md)
