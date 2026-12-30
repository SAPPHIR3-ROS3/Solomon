# Sessions and storage

## Purpose

Persist project-scoped chat transcripts in SQLite, resolve asset paths from project id, and support listing, resume, images, subchats and background-subagent lifecycle state. `~/.solomon/data.db` is shared across projects; `SOLOMON_HOME` can override the home.

## Packages and files

| Package / file | Responsibility |
|----------------|----------------|
| `internal/chatstore/store.go` | Read/write, list, chat ids and legacy paths |
| `internal/chatstore/models.go` | `Session`, `Message` and checkpoint metadata |
| `internal/chatstore/database.go`, `agents.go` | Transactional chat and subagent persistence |
| `internal/database/` | SQLite schema, connections and artifacts |
| `internal/chatstore/images.go` | Image path repair and storage |
| `internal/chatstore/subchat.go` | Subagent chat paths and image helpers |
| `internal/chatstore/subsession.go` | Subagent records, statuses, active registry and persistence entry points |
| `internal/chatstore/checkpoint_sync.go` | Load-time repairs and checkpoint reconciliation |
| `internal/paths/paths.go` | `SolomonHome`, chats, subagents, and image dirs |
| `internal/project/project.go`, `registry.go` | `Resolve`, SQLite registration and legacy `projectsId.json` import |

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
| `WriteSession` / `ReadSession` | Transactional SQLite writes; database-first reads with legacy JSON fallback |
| `NewPlaceholderChatID` | Temporary id until title finalize |
| `ChatIDHex` | SHA-256 of the title, a zero byte and the UTC timestamp |
| `ListRecent` / `SessionWithLatestUserMessage` | `/resume` and `/export last` helpers |
| `ChatsDir`, `SubchatsDir`, `PlansDir`, `TempDir` | Path helpers per project |
| `SubagentsDir`, `ScheduledSubagentPath`, `ActiveSubagentsPath` | Global scheduled-subagent records and active-run registry |
| `project.Resolve` | Canonical root + 64-char hex |

## Persistence rules (runtime)

- `Runtime.persistSession` writes only when `sessionFileCreated` and non-empty `Session.ID` and not `EphemeralSession`.
- Ephemeral mode: `solomon temp exec`, or `/temp` on an empty REPL chat (`commands.TempChat` sets `Runtime.EphemeralSession`). Transcript stays in memory; no `WriteSession` until the user starts a normal chat (`/new`, `/resume`, or first persisted message after leaving ephemeral mode). `/export current` can still archive an ephemeral transcript to markdown under `~/.solomon/exported/` (or `[export].path`).
- Legacy tool settings (`[tools].legacy`, `legacy_force`) are global in `config.toml`, not per-session. Deprecated `legacy_tools` fields in old session JSON are ignored.
- User/assistant/tool append paths call persist after mutation (see [Agent turn pipeline](agent-turn-pipeline.md)).

`chat_session` stores metadata; `chat_message` and `chat_membership` store messages and their positions in the main, branch and pre-compaction streams. `project_registration` replaces `projectsId.json`, which is imported once. Legacy chat JSON is imported on read and by a background daemon migration; new writes do not update those JSON files.

The changes made to files by a chat are kept in the `chat_file_ledger` table (schema version 15), separate from the session metadata. Sidebar lists and active-agent polling therefore avoid loading file ledgers. The GUI uses a partial transcript view when possible. A partial session loaded without its ledger refuses to be saved; a full `ReadSession` includes it. Opening an older database moves the ledgers once; older schema-aware binaries refuse the upgraded database.

`claude_session` (schema version 17) holds the compressed Claude session of each Claude Sub chat and subagent, so that Claude continues with its prompt cache and reasoning after its process closed. Triggers rename and delete the row with its chat or agent, and saving a session removes those older than 30 days. A missing row is not an error: the chat is replayed from its messages. Temporary chats never write one.

## Subagent persistence and lifecycle

Every non-ephemeral nested run has a stable ID derived from its parent chat, tool call, and spawn time. Its `SubSession` is saved transactionally before the nested stream starts and updated as messages, tool results, usage metadata and status change. `agent_session`, `agent_message` and `agent_queue` hold metadata, messages, queued tasks and pending spawns. Project-origin records use scope `project/<project-id>`; scheduled-origin records use `scheduled`.

Legacy project-origin subagent JSON is read from:

```text
~/.solomon/projects/<project-id>/chats/subchats/<subchat-id>.json
```

Legacy scheduled-origin subagent JSON is read from the global directory:

```text
~/.solomon/subagents/<subchat-id>.json
```

While a background run is live, `~/.solomon/subagents/activeSubagents.json` records its ID, origin, status, session path, project, and spawn time. The in-memory registry owns cancellation and completion handles; the file is coordination and recovery metadata, not a second transcript. Its `session_path` retains the legacy JSON-shaped lookup path; the current transcript is in SQLite.

Subsession statuses are:

| Status | Meaning |
|--------|---------|
| `running` | The nested stream is active or has been resumed in the background |
| `queued` | Work is waiting to be consumed by the runtime |
| `paused` | The run stopped because of timeout, cancellation of the context, or a recoverable error; it can be resumed |
| `done` | The nested stream completed without further tool calls |
| `cancelled` | The user explicitly cancelled the run; its transcript remains available |

`/subagent stop` cancels the live context and persists `paused`; `/subagent cancel` does the same with `cancelled`; `/subagent resume` starts a background continuation. The native tool can also resume with a new task. `interrupt: true` requires `resume` and cancels the active resumed context before appending the new task. Nested subagent requests made while the parent session is unavailable are stored as pending spawn metadata and consumed when a suitable parent session becomes available.

Ephemeral parent sessions reject subagent creation and resumption. On process startup, stale `running` entries in the active-run registry are reconciled as paused coordination state; the persisted subsession remains the source of message and status data.

## On-disk layout

See [Data layout](../user-guide/data-layout.md) for the full `~/.solomon` tree diagram.

## Widgets

The deferred `createWidget` tool copies local files into `chats/<chat>/widgets/files/` (named by SHA-256) and records the widget in `chats/<chat>/widgets/widgets.json` with its type (inferred from the items, which must all be the same kind of media: image, video, audio, 3D or HTML page, otherwise creation fails; images make a `gallery`, videos a `video` widget and a single page an `html` widget, the other kinds are not supported yet), title, intent, creation time and items (source path, MIME, size, dimensions, SHA-256). Every widget needs an intent, taken from the `intent` of the tool call and shown as a tooltip on its title; widgets created before this rule stay readable without one. The widget ID is the first 8 hex digits of the SHA-256 of the widget JSON; on a collision within the chat a zero byte is appended to the hashed input until the ID is unique. Widgets belong to the root conversation, so subagents resolve to it through [`widgets.RootChat`](../../internal/widgets/root.go). They move when a placeholder chat gets its final ID and are deleted with the chat.

The agent shows a widget by writing a fenced block with language `widget` and the ID as its only line. The GUI renders it in place from `GET /__solomon/projects/{project}/chats/{chat}/widgets/{id}` and serves items from the same route with `/{index}` appended. Every read re-hashes the stored copy; a widget whose files changed is reported invalid and must be created again. In the terminal, [`terminalmedia.WidgetWriter`](../../internal/terminalmedia/widget_writer.go) wraps the streamed reply and replaces each top-level widget block with a thumbnail strip, and `/widget <id> [n]` opens a fullscreen carousel (see [Image previews](../user-guide/image-previews.md#widgets)).

HTML widgets show mockups and small interactive pages. `createWidget` takes the page as text in `html` (stored as `page.html`, up to 8 MiB) or as one `.html` item. The GUI fetches it and [`page.ts`](../../gui/src/chat/widgets/page.ts) prepends a Content-Security-Policy without network access, the theme's CSS variables, a [guard](#network-and-isolation) and a small bridge, then [`PageWidget`](../../gui/src/chat/widgets/PageWidget.tsx) runs it in an `iframe` sandboxed to scripts and forms with an opaque origin. The `iframe` loads an empty page from `GET /__solomon/widget-frame` ([`widgetframe`](../../internal/server/widgetframe/frame.go)), which writes in itself the first page that the GUI sends to it. The bridge reports the content height (the frame grows until it fills the space between the top bar and the composer, then scrolls inside), hands `http(s)` and `mailto:` links to the browser, and provides `solomon.reply(text)`, which writes text in the chat's composer without sending it. Replies and links need a recent user action inside the widget and a random key that the bridge keeps private. A page that navigates away is closed. The page state lives only while the widget is mounted. The server sends stored items with `Content-Security-Policy: sandbox`, so opening their URL directly runs no script. The terminal prints the path of the stored page, or of each stored video, instead of a preview.

### Network and isolation

A page has one way out, `solomon.fetch(url)`, which sends a GET without credentials and resolves to a standard `Response`. The page must declare each address in the `network` list of `createWidget`, with a URL and an intent:

- A URL has no query, because any query is allowed on the declared path. A final `/*` covers every path below it.
- The bridge passes the request to the GUI, which calls `POST …/widgets/{id}/fetch`. [`widget_network.go`](../../internal/server/widget_network.go) checks the list, the blocked domains and the chat's [web permissions](../user-guide/configuration.md#agent-permissions). The approval card shows the widget title and the intent of the endpoint. Each redirect goes through the same checks.
- [`networkhttp.NewPublicTransport`](../../internal/networkhttp/public.go) connects only to public addresses. It checks the resolved IP address, so a DNS name cannot lead to the daemon or to the local network. It ignores HTTP proxies.
- A widget can have 4 requests in progress and make 60 a minute. A response can take 30 seconds and 5 MiB. After a denial, the widget cannot ask for the same endpoint again until it is loaded again.

An approved host receives whatever the page puts in the URL, including text from the conversation that the agent wrote in the page.

The `frame-src` of the GUI document allows only the widget frame, so a widget cannot load another page through `location`, a form or a meta refresh. When the GUI is open at an IPv6 address, which a policy cannot name, the rule allows every page of the daemon. Chromium still connects to the address before it applies the rule. The widget frame therefore has its own `Connection-Allowlist` header, which allows no address and which the widget inherits.

The Content-Security-Policy does not stop WebRTC or connection hints (`preconnect`, `dns-prefetch`), and WebKit connects to the address of a link that it then refuses to open. So a guard ([`isolation.js`](../../gui/src/chat/widgets/isolation.js)) runs before the page:

- It removes the WebRTC interfaces and turns DNS prefetch off.
- It removes `iframe`, `frame` and `link` elements from markup. A script can still create an `iframe` with `srcdoc`, as the mockup and comparison pages do; the guard is added to that page too. `javascript:` frame addresses are neutralized.
- It cancels the default action of every click on a link, also when the page stops the event. The bridge then hands the address to the browser. Shadow roots are always open, so that the guard sees the links in them.
- It enforces the same rules through Trusted Types where the engine supports them.

WebRTC is also turned off outside the page, where the engine allows it:

| Engine | Block |
|--------|-------|
| Chrome, Edge and WebView2 152 or later | `Connection-Allowlist` header of the widget frame, and of the GUI document ([`frontend.go`](../../internal/server/frontend.go)) for the other frames |
| macOS desktop app | private WebKit preference ([`webrtc_darwin.go`](../../gui/desktop/app/webrtc_darwin.go)) |
| Linux desktop app | WebKitGTK has no WebRTC |
| Firefox and Safari | only the guard |

The header of the GUI document allows every address, because a shorter list would also stop remote images, external links and reports. The widget policy contains `webrtc 'block'` for the engines that will support it.

The guard is JavaScript that runs in the page it protects, so it is a second barrier and not a complete sandbox. `widgetGuard.test.mjs` and `widgetConnections.test.mjs` list the known ways around it.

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

`generateImage`, `cropImage` and `generateVideo` keep their results in `chats/<chat>/media/`, next to the chat's widgets, so the project folder is not touched. Tools name these files `chat://<name>`: the scheme always resolves to the media of the current conversation (delegated chats share their main chat's folder), survives the rename of a new chat, and works at every Files access level. File tools can read such a path, `createWidget` and `cropImage` accept it, and file mutations reject it as a destination; the shell does not know it.

The deferred `exportMedia` tool ([`export_media.go`](../../internal/agent/tools/export_media.go)) saves copies of a widget or of `chat://` files. The destination defaults to the project folder and goes through the same boundary as other writes: the project with Files `workspace`, the home directory with `user`, anywhere with `system`. Existing files are never overwritten (names in a folder get a number), and exports are tracked as file changes. 

An exported page opens on its own in a browser, without network access. [`standalone`](../../internal/widgets/standalone/page.go) puts it in a sandboxed `iframe` with the default theme and with the policy ([`policy.txt`](../../gui/src/chat/widgets/policy.txt)) and guard that it has in the chat. `solomon.reply` does nothing and `solomon.fetch` always fails, so live data does not update. A click on a link shows its address in a bar, and only a click there opens it. A file has no HTTP headers, so Chromium can still open a connection, without a request, to an address that the page tries to load through `location`, a form or a meta refresh. The name of the host could carry data to its DNS server.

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
