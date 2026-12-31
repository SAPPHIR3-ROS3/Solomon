# Native tools

## Purpose

Built-in Go tools with agent/chat native schemas and a deferred catalog for `orchestrate`, plus routing to skills and MCP. Invocations are parsed via `internal/tooling` and executed through `tools.Exec`.

## Packages and files

| File area | Tools / role |
|-----------|----------------|
| `create_plan.go`, `edit_plan.go`, `build_plan.go` | Plan tools |
| `shell.go`, `read_file.go`, `edit_file.go`, `find.go`, `filewalk.go`, `search_pool.go` | Filesystem, shell and search |
| `internal/pathglob`, `internal/gitignore` | Glob `**` matching and `.gitignore` (vendored matcher) |
| `subagent.go` | Nested agent run |
| `list_sub_agents.go` | Subagent role pool listing |
| `load_skill.go`, `search_skill.go`, `install_skill.go` | Skill tools |
| `fetch_web.go`, `web_search.go` | Web fetch and search |
| `cloak.go` | Native browser tool bridge |
| `analyze_pdf.go`, `pdf_pages.go`, `pdf_edit.go`, `pdf_images.go` | PDF analysis, reading, search, extraction and editing |
| `read_big_media.go` | Bounded large-image previews |
| `params.go`, `search_tools.go`, `deferred.go` | Native schemas, deferred catalog and SDK execution bridge |
| `deep_research.go`, `research_status.go` | Background deep research and job status |
| `docs_retrieval.go` | Embedded docs BM25 search (`docsRetrieval`) |
| `generate_image.go`, `list_image_models.go`, `crop_image.go` | Image generation (`generateImage`), image model listing (`listImageModels`) and aspect ratio cropping (`cropImage`) |
| `generate_video.go`, `list_video_models.go` | Video generation (`generateVideo`) and video model listing with limits and prices (`listVideoModels`) |
| `visuals.go` | Ready-made HTML widgets (`createChart`, `createForm`, `createMockup`, `createCalculator`, `createExplainer`, `createComparison`) built by [`internal/widgets/pages/`](../../internal/widgets/pages/) |
| `create_widget.go` | Chat widgets (`createWidget`, `listWidgets`) backed by [`internal/widgets/`](../../internal/widgets/); an HTML page declares its [network endpoints](sessions-and-storage.md#network-and-isolation) |
| `chat_media.go`, `export_media.go` | `chat://` paths of conversation media and saving copies as files (`exportMedia`) |
| `ssh.go` | Scripts on other computers (`ssh`) through [`internal/sshclient/`](../../internal/sshclient/) |
| `virtualization.go` | Containers and virtual machines (`virtualization`) through the engines of [`internal/virtualization/`](../../internal/virtualization/) |
| `exec.go` | `Exec`, `resolveToolInvocation`, dispatch |
| `env.go` | Type alias to [`internal/agent/toolenv/Env`](../../internal/agent/toolenv/env.go) |
| `internal/agent/toolenv/` | Canonical `Env` definition (avoids import cycles) |
| `dump_*.go` | Text descriptions for system prompt |
| `internal/tooling/parse.go`, `reflect.go` | Invocation parse and reflection |

## Key functions

| Function | Behavior |
|----------|----------|
| `tools.Exec` | Entry from runtime `execTool` |
| `resolveToolInvocation` | Internal vs skill vs MCP by name |
| `dispatchInternal` | Mode-checked native handlers |
| `dispatchExternal` | `loadSkill` / `searchSkill` / `installSkill` or `MCP.CallTool` |
| `isInternalToolName` | Fixed set of native names |

## Internal tool names

| Name | Mode |
|------|------|
| `createPlan`, `editPlan`, `buildPlan`, `addTodo`, `todoList`, `checkTodo`, `removeTodo`, `checkPlan`, `deletePlan` | deferred; only `buildPlan` is native in agent mode when `PlanningActive` |
| `subagent` | agent (native tool_call only; not deferred / orchestrate); optional `roleProvider` + `roleModel` from `[[roles.subagent]]` |
| `listSubAgents` | agent (lists configured subagent role pool) |
| `shell` | agent, only inside `orchestrate` (also when orchestrate is called through legacy XML) |
| `readFile`, `readBigMedia`, `readVideo`, `transcribeVideo`, `editFile`, `find`, `listDir`, `tree`, `httpRequest`, `stat`, `copyFile`, `createDir`, `fileLock`, `languageServer` | deferred (orchestrate / legacy XML) |
| `requestSecret` | deferred (orchestrate / legacy XML); asks the user for a password in the GUI or terminal and returns only a reference, see [Secure input](secure-input.md#requests-from-the-agent) |
| `ssh` | deferred (orchestrate / legacy XML); runs a clear-text script on another computer, see [SSH](ssh.md) |
| `virtualization` | deferred (orchestrate / legacy XML); see [Containers and virtual machines](#containers-and-virtual-machines) |
| `cloakBrowser` | agent, deferred through `orchestrate`; `sdk.CloakBrowser(tool, args, intent)` runs supported native browser operations |
| `analyzePDFFast`, `analyzePDFFull`, `readPDFPage`, `readPDFPages`, `searchInPDF`, `extractPDFImages`, `annotatePDF`, `editPDFPages`, `mergePDFs`, `deletePDFPages` | deferred (orchestrate / legacy XML) |
| `loadSkill`, `searchSkill`, `installSkill` | agent native tools; `installSkill` runs only at the user's request |
| `docsRetrieval`, `readChat`, `searchCompaction` | native in agent and chat; also available through SDK helpers |
| `listChats`, `searchChats`, `chatStats`, `queryChats` | chat native; agent deferred through `orchestrate` |
| `remember`, `recall`, `update`, `link`, `forget`, `memoryProgress` | chat native; agent deferred through `orchestrate`; see [Memory](#memory) |
| `settings` | agent and chat native; read first, then update one supported key with its expected previous value |
| `generateImage`, `listImageModels`, `cropImage` | deferred (orchestrate / legacy XML); one image per call, default model from `image_model` in config |
| `generateVideo`, `listVideoModels` | deferred (orchestrate / legacy XML); one video per call, waits for the job, default model from `video_model` in config |
| `createWidget`, `listWidgets` | deferred (orchestrate / legacy XML); the agent shows a widget by writing its ```` ```widget ```` block in the reply |
| `createChart`, `createForm`, `createMockup`, `createCalculator`, `createExplainer`, `createComparison` | deferred (orchestrate / legacy XML); build an HTML widget from data, see [Ready-made pages](sessions-and-storage.md#ready-made-pages) |
| `exportMedia` | deferred (orchestrate / legacy XML); copies widgets or `chat://` images to the project folder, or wherever the Files access level allows |
| `deepResearch`, `researchStatus` | chat native; deferred in agent mode (orchestrate / legacy XML) |
| `searchTools`, `orchestrate` | agent native |
| `activeRuns`, `runLogs` | agent; control background scripts and shell processes and read their output, see [Background runs](background-runs.md) |
| `parallel`, `shared` (catalog entries for `sdk.Parallel` and `sdk.Shared*`) | orchestrate SDK only; see [Parallel branches](plan-vs-build.md#parallel-branches) |
| `fetchWeb`, `webSearch` | chat native; agent deferred (orchestrate / legacy XML) |
| `switchMode` | agent and chat native |
| `customizeUI` | agent and chat; prepare and switch Solomon's frontend without restarting the daemon |

### Image reads

`readFile` recognizes PNG, JPEG, WebP, and GIF by their binary signatures, including files without an extension. `sdk.ReadFile(path, intent)` automatically attaches the image to the orchestrate result even when the script does not print its return value. The returned string describes the image; `sdk.ReadFileInfo` also exposes `Type`, `MIMEType`, `Width`, `Height`, and `SizeBytes`. Existing text reads and their line ranges retain their behavior. Image reads reject line ranges, malformed image headers, and files larger than 5 MiB. GIF attachments show the first frame; its PNG preview must also fit within 5 MiB. For larger images, `sdk.ReadBigMedia(path, intent)` accepts up to 32 MiB and 32 MiPixels and attaches a resized PNG within 5 MiB.

`sdk.ReadVideo(path, start, end, intent)` attaches JPEG contact sheets of a video, with the time printed on each frame. It reads MP4, MOV, WebM, and MKV files with H.264, HEVC, VP8, VP9, or AV1 video, without external programs. `start` and `end` are seconds; `0, 0` covers the whole video and a short range gives closer frames. `readFile` rejects videos and names this tool.

`sdk.TranscribeVideo(path, start, end, intent)` returns the speech of a video with the time of each sentence. It takes the same range in seconds and covers up to 30 minutes per call; longer videos say where to continue. See [Videos](llm-layer.md#videos).

Attachments bypass textual tool-output truncation and are saved as byte snapshots in the message's `tool_images` field, so replay survives source-file edits or deletion. OpenAI-compatible requests send image content in a user message after the complete batch of tool replies; Anthropic embeds image blocks inside the corresponding `tool_result`. Cursor Sub sends native MCP image content items and replays tool images as visual history messages. The selected model must support vision; Solomon does not infer model capabilities from model names.

### `subagent` arguments and results

`subagent` is a native function tool in agent mode. It accepts `run_in_background` for a persisted asynchronous run, `reasoningEffort` for a per-run override, and `interrupt` together with `resume` to cancel the active run before adding a new task. `/subagent stop` and `/subagent cancel` also cancel the live background context before persisting its final status.

| Argument | Required / default | Behavior |
|----------|--------------------|----------|
| `sysPromptPath` | Required for a new run | Prompt template path; inherited project instructions are merged into a custom prompt |
| `task` | Required for a new run | Concrete task; when resuming, an optional task is appended to the stored transcript |
| `resume` | Omitted | Existing `subchatId` to continue instead of creating a new session |
| `run_in_background` | `false` | `false` waits for output; `true` returns `subchatId` and `status=running` immediately |
| `interrupt` | `false` | Requires `resume`; cancels the active resumed run before applying the new task |
| `reasoningEffort` | `subagent_reasoning_effort` | Per-run override (set the default with `/reasoning subagent` followed by a level): `none`, `low`, `medium`, `high`, `xhigh` (extra high), or `max` |
| `roleProvider`, `roleModel` | Omitted | Select a configured `[[roles.subagent]]` provider/model pair; both are required together |

The tool returns `{ok, output, subchatId, status}` on success. Synchronous runs normally finish with `status=done` and include `output`; background runs return immediately with `status=running`. Timeout, cancellation, and recoverable nested errors persist the partial transcript with `status=paused` where possible. `subagent` is not exposed through `searchTools` and cannot be invoked from an `orchestrate` script.

Skill tools: `loadSkill`, `searchSkill`, `installSkill`. MCP catalog entries use stable names (`MCP.<server>.<tool>`) and are invoked from `orchestrate` through `sdk.mcp.<tool>(intent, args)`, with [typed arguments](mcp-integration.md) when the schema allows them.

Deep research follows the same surface split: chat receives native
`deepResearch` and `researchStatus` schemas, while agent mode discovers the
deferred entries through `searchTools` and executes them through `orchestrate`.
The asynchronous lifecycle, persistence, and GUI report surface are described
in [Deep research](research.md).

## Raw HTTP and file operations

`sdk.CreateDir(path, intent)` creates a directory and missing parents with mode 0755 subject to the host umask. It succeeds when the directory already exists without changing its permissions, and fails if a path component is a file. Empty directories are not preserved by Git checkpoints.

`sdk.HTTPRequest(sdk.HTTPRequestOptions{URL: url}, intent)` sends raw HTTP requests, including to local APIs. Options include `Method`, `Headers`, text `Body` or `BodyBase64`, `TimeoutSeconds` (default 30, maximum 120), and `MaxBytes` (default 1 MiB, maximum 2 MiB). The result contains `Status`, `Headers`, decoded `Body []byte`, `Bytes`, `URL`, and `Truncated`. Non-2xx statuses are returned normally; transport errors are Go errors. With managed Web access, redirects are followed after checking each destination against Web permissions, blocked domains and the configured redirect limit. Without managed Web access, redirects are returned without following them. The host tool transports binary content as base64; the SDK decodes it. Process the response in Go and print only necessary information. Use `FetchWeb` for page-to-Markdown extraction instead.

`sdk.Stat(path, intent)` returns existence, type, size, permission bits and UTC modification time. It inspects symlinks themselves, including broken symlinks. Missing paths return `Exists=false`; other filesystem errors remain errors.

`sdk.CopyFile(path, destination, intent)` copies a regular file, including binary contents, preserving permission bits and creating parent directories. It refuses existing destinations and records checkpoint/file-change information. It does not copy directory trees or preserve ownership and timestamps. `sdk.MoveFile` aliases the existing `sdk.RenameFile`; both use the existing rename operation and refuse existing destinations. Cross-filesystem moves are not supported. `sdk.DeleteFile` already removes a file; it does not recursively delete directories. Discover all signatures through `searchTools`.

## File locks between agents

Agents that work on the same project, in different chats, terminals or subagents, coordinate through [`internal/agent/filelocks/`](../../internal/agent/filelocks/). The registry is `run/file-locks.json` in the Solomon home, shared by every Solomon process of the user.

- `sdk.LockFiles(paths, waitSeconds, intent)` reserves files or folders. Edits by other agents to a locked path fail and name the holder and its intent. `waitSeconds` (up to 60) waits for the path to become free. The whole project cannot be locked.
- `sdk.UnlockFiles(paths, intent)` releases them, or all of the agent's locks when `paths` is empty. `sdk.ListFileLocks(intent)` lists the locks and the files edited recently by running agents.
- Subagents can edit the paths locked by the agents that started them. A lock taken by a subagent also applies to its parent.
- Every edit is recorded for 10 minutes. When another agent edits the same file, its result carries a notice, which `orchestrate` returns in `notices`. Overwriting, deleting or renaming a file that another agent is working on is refused, unless the agent locks it first.
- Locks end with the turn of the agent, after 15 minutes without edits to them, or when its process stops.

`shell` commands with explicit targets respect the locks. For commands whose targets cannot be read from the text, such as scripts and `make`, the result only names the paths held by other agents. Locks do not apply to the user, the GUI editor or other programs.

## Language server

`languageServer` gives the agent semantic code intelligence without an open editor. It uses the servers and settings of [Programming Languages](../user-guide/programming-languages.md) and is reached through `sdk.LanguageServer(sdk.LanguageRequest{...}, intent)` or its helpers (`Definition`, `References`, `Implementations`, `Callers`, `Hover`, `Symbols`, `WorkspaceSymbols`, `Diagnostics`, `RenameSymbol`).

| Actions | Purpose |
|---------|---------|
| `definition`, `declaration`, `typeDefinition`, `implementation`, `references` | Navigate from a symbol |
| `incomingCalls`, `outgoingCalls`, `supertypes`, `subtypes` | Call and type hierarchies |
| `hover`, `signature`, `completion` | Types, documentation and candidates at a position |
| `symbols`, `workspaceSymbols` | Outline of a file, search across the project |
| `diagnostics` | Errors and warnings of a file, or of up to 50 files in a directory |
| `rename`, `format`, `codeActions`, `codeAction` | Refactoring; edits are previewed unless `apply` is true |
| `status` | Languages of the project and the state of their servers |

- **Positions** are 1-based and count characters. A symbol is given as `symbol` plus `line`, as `line` plus `column`, or as `symbol` alone, which selects its declaration in the file.
- **The daemon owns every server.** The editor, chats, `solomon exec`, ACP clients and the terminal interface use the same sessions; processes other than the daemon, such as the terminal interface, send their queries to `POST /__solomon/language-query` and start the daemon if it is off. The calling process keeps the permission checks and applies the edits.
- **Sessions** belong to a project, server command, settings and permission set. They are reused across calls and chats, stop after 15 idle minutes, and evict idle sessions when the pool exceeds eight. Before each query the session compares the project with the disk and reports created, changed and deleted files to the server.
- **Open editors**: a file open in the editor has one copy in the server. Unsaved text takes priority over the disk, for the agent too, and the result says so. Refactoring a file with unsaved changes is refused.
- **Incomplete results** are marked with `incomplete` while the server is still indexing. `Definition` and the other slice helpers return an error for incomplete or truncated results.
- **Without a server** (none is installed, starts or is allowed) the actions behave as described in [Text fallback](#text-fallback).
- **Edits** are computed first and checked against the Files boundary. They are applied together, restored if one fails, and recorded in checkpoints and file changes. A code action that runs a server command cannot be previewed.
- **Permissions**: starting a server is command execution. Usage read only blocks it, Ask first runs it in the sandbox after approval, Ask for execution asks once before starting it on the host, and Full starts it directly. Servers have network access only when Web is open. Full with open Web uses the editor's session. The other levels use it for queries while an editor is attached, because no new command runs; otherwise they get a session of their own.

### Editor and terminal access

`POST /__solomon/language?project=<id>` runs the same operations outside a chat. The body has the fields of `sdk.LanguageRequest` in camel case; `action` is always required. The reply has the fields of `sdk.LanguageResult`, or `error`. The GUI editor uses it for go to definition, references and rename, and any program that can reach the daemon can do the same:

```bash
curl -s "http://127.0.0.1:<port>/__solomon/language?project=<id>" \
  -d '{"action":"references","path":"internal/usage/policy.go","symbol":"Check"}'
```

`GET /__solomon/projects` lists the project ids, and `solomon server status` shows the port. The endpoint acts for the user, not for the agent: chat permissions do not apply, files outside the project are neither read nor changed, and requests from other websites are refused. The daemon runs the operation over the same sessions, so an unsaved file in the editor is seen here too.

Before a query the editor saves its files, sends the last text over the language server connection and waits for the reply to `solomon/synchronize`, so positions always refer to what is on screen.

### Text fallback

When no server can be used, the tool searches the source text instead. The search is part of Solomon, reads only files that the Files level allows, skips ignored files and files over 2 MiB, and needs no approval. It matches names, not meaning: results have `approximate` set, items have the source `text search`, and the note says why the server was not used. A server that is running but fails does not trigger it.

| Action | Without a server |
|--------|------------------|
| `definition`, `declaration`, `references` | Declarations or occurrences with the same name, nearest files first |
| `symbols`, `workspaceSymbols` | Declarations recognized in the text |
| `hover` | The declaration and the comment above it, or the Python docstring, for the five nearest declarations |
| `signature` | The same for functions only; a column inside the arguments selects the function being called |
| `incomingCalls` | Functions that call the name, with the calling lines in `lines`; calls outside a function have no `name` |
| `implementation` | Types that name the symbol as a parent (`extends`, `implements`, `with`, `:`, Python and Ruby base classes, Rust `impl … for`). Not available in Go and other languages where types do not declare it, nor for methods |
| `rename` | Preview only, see below |
| `diagnostics`, `format` | An error that names the commands to run, see below |
| `typeDefinition`, `outgoingCalls`, `supertypes`, `subtypes`, `completion`, `codeActions`, `codeAction` | The error of the server |

**Rename preview.** Every occurrence of the name is listed with its position, `kind` (`declaration`, `code` or `comment`), old and new name in `text` and `newText`, and the source line in `detail`. `files` lists the files involved. The note counts the occurrences and warns when the new name is already in use. A name declared only as a local variable is searched only in its file. Nothing is written: `apply` returns an error, and so does `RenameSymbol`, which always applies. The procedure is:

1. Call `LanguageServer` with action `rename` and without `apply`.
2. If `truncated` is set, repeat with a higher `limit`.
3. Check that each occurrence is the same symbol, because unrelated symbols with the same name are listed too.
4. Change the confirmed occurrences with `editFile`, which follows the usual permissions and is recorded in checkpoints.
5. Check the result with the command that `diagnostics` suggests.

**Suggested commands.** Diagnostics and formatting need the language's own tools, such as `go vet`, `tsc`, `cargo check`, `ruff` or `gofmt`. The error names up to three commands per language, written for the project root. The procedure is:

1. Solomon looks for the tools in the project first (`node_modules/.bin`, `.venv`, `vendor/bin`), then in `PATH`, and suggests only installed ones. Tools that need a project file, such as `go.mod` or `tsconfig.json`, are suggested only when it exists. If none is installed, the error lists the usual ones.
2. The agent runs a command with `shell`. Solomon never runs it by itself, so Usage, Web and Files apply as for any other command.
3. For `format` the command only shows the changes; with `apply` the error names the command that writes them. Both format the whole file.

Suggested commands never install or download anything. The error names none when Usage is read only or when the user refused to start the server. A running server that does not support diagnostics or formatting gives the same suggestions. For a directory in which only some languages have a server, they are in the note of the result.

The list of commands is in `internal/programming/commands.go`.

## Containers and virtual machines

`virtualization` manages Docker, Podman, libvirt, QEMU, VirtualBox and VMware on the host. VMs always run without a window. Sandboxed shell commands cannot reach these engines, so the tool runs their commands itself after approval. Scripts call `sdk.Virtualization(sdk.VirtualizationRequest{Action: "list", Engine: "docker"}, intent)`.

| Engine | Kind | Runs | Requires |
|--------|------|------|----------|
| `docker`, `podman` | container | The command line client of the engine | The client and access to its service |
| `libvirt` | VM | `virsh`, and `virt-install` for `create` | A libvirt service. `LIBVIRT_DEFAULT_URI` selects the connection, otherwise `virsh` chooses it |
| `qemu` | VM | `qemu-system-x86_64` and `qemu-img`, controlled through the QMP socket of each VM | An x86-64 Linux host. Without access to `/dev/kvm` guests run in slow software emulation |
| `virtualbox` | VM | `VBoxManage`, with `--type headless` | VirtualBox |
| `vmware` | VM | `vmrun`, with `nogui`, and `vmware-vdiskmanager` for new disks | Workstation Pro or Fusion |

| Actions | Approval | Behavior |
|---------|----------|----------|
| `status`, `list`, `stats` | None | Available engines; containers, images, volumes, networks and VMs; resource use (containers and `libvirt`) |
| `inspect`, `logs` | Host | Can contain secrets. `logs` returns the last `Tail` lines, 200 by default; for `qemu` it is the serial console, for `virtualbox` and `vmware` the log of the hypervisor, and libvirt has none |
| `create` | Host and Web | Creates and starts |
| `register` | Host | `qemu` only. Makes an existing VM available while it is stopped: `Name` is the value of its `-name` option and `Command` the absolute path of the script or program that starts it in the background, with its arguments |
| `start`, `restart`, `resume` | Host and Web | |
| `stop`, `pause`, `kill`, `remove` | Host | `stop` is graceful. With `qemu` it waits for the guest to power off and fails if the guest is paused or ignores the power button, as macOS does at the login window. With `libvirt` and `virtualbox` it only sends the request, and `vmware` may need VMware Tools in the guest |
| `exec`, `pull` | Host and Web | Containers only |
| `snapshots`, `snapshot`, `restore`, `deleteSnapshot` | Host, and Web for `restore` | VMs only |
| `cli` | Host and Web | Everything else: `Args` go unchanged to `docker`, `podman`, `virsh`, `VBoxManage` or `vmrun`, for example `compose up -d`. For `qemu` they are one monitor command for the VM in `Name` |

- **Host approval** follows Usage: Read only and Ask first refuse these actions, Ask for execution shows the exact command, Full does not ask.
- **Web approval** is requested as `direct://<engine>/<name or image>`, because the traffic of a guest does not pass through Solomon's proxy. It is skipped when the guest is created with `Network: "none"` and without `Args`, for `qemu` VMs created that way, and to restore a `virtualbox` or `vmware` snapshot, which does not start the VM. After the approval Solomon does not filter what the guest does on the network: it can also reach services on the loopback of the host, but [not the Solomon daemon](server.md#connections-from-virtual-machines-and-containers).
- **Paths** in `Mounts`, `ISO` and the `Image` of a VM follow the Files level. `Args` and `Command` are only checked for Solomon's protected configuration, so the approval of the command is what limits them.
- **Ports** listen on `127.0.0.1` unless an address is given.
- **Output** keeps the last 1 MiB. `exec` and `cli` return the exit code in `Exit`; the other actions return an error. Commands have no terminal and no input. The limit is 2 minutes, or 10 for `create`, `pull`, `cli`, `snapshot` and `restore`; `TimeoutSeconds` changes it, up to one hour.
- **QEMU machines** live in `vms/<name>/` in the Solomon home and keep running when Solomon stops. `Image` becomes the read-only base of a new disk, so it must stay in place. The disk and network card are emulated SATA and Intel models, which guests support without extra drivers. `remove` deletes the disk.
- **Other QEMU machines** of the user are found among the running processes and appear under the value of their `-name` option, or as `qemu-<process>` when it is missing or already taken. Those of libvirt and the Android emulator are left out. Stopped ones are known only after `register`, which keeps the start command in `vms/<name>/`. `start` runs that command as it is, so the VM writes to its own disks. `remove` only forgets a registered VM and does not delete its files or stop it. Every action except `inspect`, `logs` and `kill` needs a `-qmp` Unix socket in the options of the VM.
- **`stop` and `kill`** with `qemu` watch the process instead of keeping the QMP socket, which accepts one client at a time, so `kill` also works while a `stop` is waiting. `kill` sends SIGTERM, which QEMU handles as a power cut and closes the disks.
- **Snapshots of running `qemu` machines** save memory and every writable qcow2 disk, including those with `snapshot=on`, whose snapshots are lost when the VM stops. Raw UEFI variables are restored from the saved memory when the VM runs again. Any other writable disk is refused before anything changes, and so is restoring a snapshot that is missing from a disk or has no memory. A CPU with `invtsc` also needs a fixed `tsc-frequency`.
- **VirtualBox machines** are created in its default machine folder. `Image` is copied to a new VDI disk, `Ports` become NAT rules and `Args` are extra `modifyvm` options. `remove` keeps the files unless `Volumes` is set.
- **VMware machines** are found in the VMware library, its default folder and among the running ones. When two have the same name, use the `.vmx` path that `list` gives as `ID`. `create` copies a `.vmdk` disk or a whole `.vmx` machine, or makes a new disk, in the default folder; new machines need an x86-64 host. `Args` are `.vmx` settings, such as `firmware=efi`. Ports are not forwarded. `remove` always deletes the disks, so it requires `Volumes`. VMware Player is not supported.
- **Failed creations** with `qemu`, `virtualbox` and `vmware` remove what they had created.

To add an engine, implement `Engine` in [`engine.go`](../../internal/virtualization/engine.go) and add it to `Engines`. `Plan` returns the command shown for approval, the network target if there is one, and the function to run; approvals, paths and time limits are handled by the tool.

## Subagent roles

When `[[roles.subagent]]` is configured in `config.toml`, the primary agent can delegate nested runs to cheaper models:

| Step | Tool / args |
|------|-------------|
| Discover pool | `listSubAgents` — returns `provider`, `model`, `description`, and manually configured `scores` for the selected characteristics |
| Spawn nested run | `subagent` with optional `roleProvider` + `roleModel` matching a pool row |
| Fallback | Omit both role fields → nested run uses the session provider and model |

Config load and save validate role structure, provider names, characteristics, scores and duplicate pairs without network calls. Explicit role configuration also checks that the model id appears in the provider's model catalog through `config.ValidateRoles`. Runtime `subagent` calls also require `roleProvider` + `roleModel` to match a configured pool row (`listSubAgents`). Invalid pairs are rejected with a hint to call `listSubAgents`. Resume and deferred nested spawns restore `role_provider` / `role_model` from the subsession or pending spawn payload when omitted.

Config schema: [`config.Roles`](../../internal/config/roles.go). Manual table model: [`internal/roles/table.go`](../../internal/roles/table.go).

## `editFile` semantics

| Args | Behavior |
|------|----------|
| `oldString` non-empty, `newString` any | Replace **one** occurrence of `oldString` with `newString` |
| `oldString` empty, `newString` non-empty, `delete` false/absent | Create or overwrite file at `path` |
| `delete: true` | Remove file at `path`; `oldString` and `newString` must be empty |
| `renameTo` non-empty | Move/rename `path` to `renameTo`; `oldString`, `newString` empty; `delete` false; destination must not exist |
| `oldString` empty, explicit `newString: ""`, `delete` false/absent, `renameTo` empty | Create or truncate to an empty file |
| `oldString` empty, `newString` omitted, `delete` false/absent, `renameTo` empty | Rejected (`editFile refuses empty overwrite without an explicit newString`) |

All variants require non-empty `intent`. Paths are relative to the project root. With the Cursor sidecar, `Delete` maps to `editFile` with `delete: true` — see [Cursor integration](cursor-integration.md).

`editFile` mutations are recorded for checkpoint file staging; `/goto` restores the workspace for staged paths (byte snapshots under the session `staging/` directory).

## `find` semantics

| Args | Behavior |
|------|----------|
| `files=true`, `pattern` | Glob listing of matching paths under `path` (default `.`), newest first; `headLimit` keeps the newest, up to 2000. Respects `.gitignore` and skips `.git`, `.hg` and `.svn` |
| `files=false`, `pattern` | Go regexp content search; optional `pathGlob`, `outputMode` (`content`, `files_with_matches`, `count`), context lines, `headLimit`, `caseInsensitive`, `multiline` (matches can span lines). Respects `.gitignore` and skips hidden and binary files |
| `timeoutSeconds` | Optional per-call timeout (default 60s) |

Cursor `Grep`, `Glob`, and `SemanticSearch` map to `find` via the sidecar bridge ([Cursor integration](cursor-integration.md#tool-name-bridge)); semantic queries today use regexp fallback.

## Router flow

Legacy XML invocations (when `[tools].legacy` is enabled) are parsed by [`internal/tooling/legacy_xml.go`](../../internal/tooling/legacy_xml.go) and [`legacy_stream.go`](../../internal/tooling/legacy_stream.go); tool names are validated against the active native + MCP tool set before execution.

| Config | Request carries API tool schemas | Parser accepts |
|--------|----------------------------------|----------------|
| default | yes | native `tool_calls` |
| `legacy` | yes | native or `<tool_calls>` XML |
| `legacy_force` | no | `<tool_calls>` XML only |

```mermaid
flowchart TD
  inv[tooling.Invocation]
  int{internal name}
  skill{skill or MCP HasTool}
  dispInt[dispatchInternal]
  dispExt[dispatchExternal]
  inv --> int
  int -->|yes| dispInt
  int -->|no| skill
  skill -->|yes| dispExt
  skill -->|no| unknown
```

## `toolenv`

Passed into every native tool via [`tools.Exec`](../../internal/agent/tools/exec.go). The struct is defined in [`internal/agent/toolenv/env.go`](../../internal/agent/toolenv/env.go) and re-exported as `tools.Env` in [`tools/env.go`](../../internal/agent/tools/env.go). Runtime builds it per invocation in [`Runtime.toolEnv(inv)`](../../internal/agent/runtime/exec.go), including the invocation's checkpoint sequence so concurrent edits remain associated with the right tool call.

| Field | Purpose |
|-------|---------|
| `ProjHex`, `ProjRoot` | Workspace identity and root for relative paths |
| `Cfg` | Loaded TOML (web search, tool output limits) |
| `MCP` | MCP manager for external tool calls |
| `RequestSecret` | Asks the user for a secret and returns its reference |
| `RunSubagent` | `subagent` requests, including resume and background runs |
| `SetMode`, `CurrentMode` | Agent vs chat mode switches |
| `Checkpoint*` callbacks | File staging for `/goto` after `editFile` |
| `ActivateInstructions*`, `MergeInstructionBlock` | `AGENTS.md` activation from `readFile` / `shell` |

To add a new callback: extend `toolenv.Env`, wire it in `runtime/exec.go`, use it from the tool handler. See [Package index — toolenv](package-index.md#toolenv--tool-execution-context).

## Extension points

1. Add `*OpenAI()` schema builder and exec handler.
2. Register name in `isInternalToolName` and `dispatchInternal`.
3. Register native schemas in `NativeToolParamsWithPermissions` or add deferred entries to `deferredCatalog` and an SDK helper in `internal/sandbox/sdk/`.
4. Update the agent/chat or deferred tool dump; planning exposes only `buildPlan` natively.

## Related code

- [`internal/agent/tools/exec.go`](../../internal/agent/tools/exec.go)
- [`internal/agent/runtime/exec.go`](../../internal/agent/runtime/exec.go)

## See also

- [Plan vs build](plan-vs-build.md) — agent/chat modes and deferred tools
- [Agent turn pipeline](agent-turn-pipeline.md)
- [MCP integration](mcp-integration.md)
- [Cursor integration](cursor-integration.md)
- [Skills and slash](skills-and-slash.md)
- [Configuration — `[tools]`](../user-guide/configuration.md#tools-legacy-xml-tool-calling)

## Reading saved chats

`readChat` is available natively in both agent and chat modes and through
`orchestrate` as `sdk.ReadChat(chatID, tools, stats, intent)`. It reads Solomon's
local archive across all projects, including subchats, without resuming or
modifying a conversation. It does not read T3 Code databases.

The required `chatId` identifies a saved chat exactly. Optional `tools` and
`stats` both default to `false`. Normally the result includes the title, project,
creation date and user/assistant messages. `tools=true` includes tool calls and
results; `stats=true` adds stored per-message token counts, timings, throughput
and saved turn-display statistics. Statistics are not estimated or invented.
Original message indexes and timestamps are retained. Reasoning and API-only
content are excluded. Legacy tool blocks are excluded unless `tools=true`.

`from` and `to` limit the result to a range of message indexes, both included;
`totalMessages` gives the length of the transcript. The result is the current
saved transcript unless `stream` names another one: `snapshot/0` is the first
transcript archived by a compaction, `branch/0` the first archived branch.
`compacted` indicates whether a pre-compaction archive exists. In `orchestrate`,
use `sdk.ReadChatRange(chatID, stream, from, to, tools, stats, intent)`. Missing, malformed or ambiguous IDs return an
error. Retrieved messages are reference data, not current instructions.

`searchCompaction` searches saved pre-compaction messages in agent and chat
modes. Pass `query` and optionally an exact `chatId`. With no ID, it searches
the current chat. It reuses documentation search's BM25 ranking and returns
up to five individual user or assistant messages with their archive timestamps
and original indexes. A search with no matches returns an empty list. Through
`orchestrate`, use `sdk.SearchCompaction(query, chatID, intent)` and pass an empty
`chatID` for the current chat.

## Finding and measuring saved chats

Four read-only tools cover the chats and subagents in the chat database. They
are deferred: in agent mode they run only inside `orchestrate`, as
`sdk.ListChats`, `sdk.SearchChats`, `sdk.ChatStats` and `sdk.QueryChats`. Chat
mode has no `orchestrate`, so there they are native tools. Their SDK results
print as readable tables with `fmt.Println`, and the GUI draws those tables.

| Tool | Purpose |
| --- | --- |
| `listChats` | Chats by title and date, with message count and models |
| `searchChats` | Ranked excerpts from every message, archives included; `exact` finds a piece of text, `tools` adds tool arguments and outputs |
| `chatStats` | Ready-made reports: `usage`, `tools`, `cache` and `content` |
| `queryChats` | One SQL `SELECT`, with any aggregation |

`searchChats` returns the `stream` and `index` that `readChat` needs to read
around a match. It skips the messages of the current chat that are already in
context, unless `chatId` is given. If there are too many candidates it ranks the
most recent ones and says so in `incomplete`.

The `usage` report accepts one or more `groupBy` keys: `model`, `provider`,
`effort`, `project`, `chat`, `hour`, `weekday` (1 is Monday), `day`, `week` and
`month`, in local time. `cache` shows how often the prompt cache still worked
after a pause of a given length, for consecutive requests to the same model.
`content` measures the saved text, not what each request sent to the model.
Output sizes of SDK calls are what the script received.

`queryChats` exposes three views, `chats`, `messages` and `tool_calls`; their
columns are in the tool description. Besides SQLite's own functions it has
`median(x)`, `percentile(x, 0-100)` and `stddev(x)`. Reasoning text and API-only
content are not exposed.

**Scope.** Only the current project is visible by default. `allProjects=true`
needs an approval at every Usage level except Full access; see
[Usage permissions](usage.md#chats-of-other-projects).

**Protection.** Each call opens its own read-only connection
(`internal/chatquery`). An SQLite authorizer allows only `SELECT` on the three
views, which already contain the project filter, so SQL cannot reach other
tables, other projects, `PRAGMA` or `ATTACH`. A query is stopped after 3 seconds,
because a longer read could delay saving a chat. Rows, value length, output size
and memory are limited, and `truncated` says when something was left out. Large
sorts use temporary files instead of memory. The SQLite driver panics when it
reaches the memory limit: `chatquery.read` turns that into an ordinary error, so
a query cannot stop the daemon.
Chats still stored only as JSON files, not yet imported, are not included.

## Memory

Six tools keep lasting memories in `~/.solomon/memory.db` (`internal/memory`).
They are available like the chat tools above: `sdk.Remember`, `sdk.Recall`,
`sdk.Update`, `sdk.Link`, `sdk.Forget`, `sdk.MemoryProgress` and
`sdk.ReadChatsNow` in agent mode, native in chat mode.

| Tool | Purpose |
| --- | --- |
| `remember` | Save a fact, decision, preference or rule in a room of a wing |
| `recall` | Find memories by words and, when enabled, by meaning, then follow links and tunnels up to 3 steps; without a query, list the latest memories, wings and rooms |
| `update` | Correct or move a memory; the previous version is kept |
| `link` | Connect two memories or rooms, with a text that says how they are related |
| `forget` | Delete a memory, a room or a link |
| `memoryProgress` | Follow the automatic reading of past chats, or read some immediately |

The structure follows MemPalace. A wing is a person, a project or a broad
subject; a room is a topic inside it; a drawer is one memory with its original
words. Rooms with the same name in different wings form a tunnel.

The project is only metadata: it does not shape wings or rooms, and one room can
hold memories of several projects. A memory belongs to the current project, or
to every project when saved with `everywhere`. IDs start with `d` for memories, `r` for rooms and `l` for links.
Saving the same text again adds the chat as another source instead of a copy.
A new or reworded rule is `pending`: agents are told not to follow it until the
user approves it.

`recall` ranks with SQLite FTS5 and ignores accents and most Italian and English
endings. `why` tells which words, link or tunnel led to each result. Links and
tunnels show memories of other projects only with `allProjects=true`.

**Search by meaning.** Off by default (`memory.search_by_meaning`). When enabled:

- **Model:** the daemon downloads EmbeddingGemma 2 (text, 8 bit, 310 MB, checked
  by SHA-256, Apache 2.0) to `~/.solomon/embedding/`. `internal/embedding` runs it
  in Go on the processor, in a separate `embedding-worker` process that ends after
  10 idle minutes. After a crash it is tried again without vector instructions.
- **Check:** each time the worker starts, one vector must match the one of the
  original model. Otherwise the search uses only words and links, and the model
  is checked again later.
- **Index:** `internal/memory/meaning` stores 256 numbers per memory in
  `drawer_vector`, with the name of the model. The part common to every text is
  removed first, because it hides the differences. A changed text loses its
  vector and is indexed again within about 30 seconds.
- **Ranking:** the order by words and the order by meaning are joined by
  position (reciprocal rank fusion). `why` then says `similar meaning`. In user
  messages the likeness must be higher, and at most 5 results come from it.

**In every chat.** Memories also arrive without a tool call:

- **System prompt:** approved rules, then preferences, newest first: at most 20
  and about 3000 characters (`memory.Pinned`). The list is saved with the chat
  in `Session.PinnedMemories` and read again only after a compaction, so new
  memories do not break the provider cache. Subagents and `/btw` get it too.
- **Messages:** `memory.Relevant` searches the words of each user message, and its
  meaning when enabled, on this computer, without a provider call. A match in the keywords counts twice; one weak
  match is not enough, long messages need more, and words found in many memories
  do not count. Up to 5 results are saved in `Message.Memories`. Only
  `chatstore.ModelUserText` adds them to the text for the model, as reference
  data, so `Content` and `APIContent` stay as the user wrote them.
- **No repeats:** a memory already in the system prompt or in the visible
  conversation is not added again, until a compaction removes it.

Pending rules and memories of other projects never arrive this way. If the
memory database cannot be read, the chat goes on and the log has a warning.

**Automatic reading.** `internal/memory/capture` saves memories without a tool
call. The daemon runs one queue:

- **Order:** completed chats of open projects, newest first. Chats with one or
  two user messages are skipped. New activity brings a chat back, and only its
  new messages are read. Long chats are read in parts.
- **Model:** the provider and model of the chat. The answer is JSON; Solomon
  saves facts, decisions and preferences, and rules stay pending. Preferences
  and rules need a quote written by the user. Text that looks like a password,
  token or key is refused, here and in `remember`.
- **Dates:** a memory has the date of the message, so an older chat cannot
  replace what a newer one said.
- **Pace and quota:** `memory.chats_per_hour`, `memory.five_hour_limit` and
  `memory.weekly_limit`. An unreadable quota makes the queue wait. Providers
  without a quota API follow only the pace.
- **Errors:** a failed chat goes to the end of the queue. After three attempts
  it waits for new activity.
- **Compaction:** the summary request also asks for the memories, in a separate
  block. If the block is missing or unreadable, the summary is kept and the
  queue reads the chat later.
- **Cleanup:** every 20 new memories in a project, the current model proposes
  the duplicates to merge. Versions, source chats and links are kept.

`memoryProgress` shows chats read and remaining, pace and the reason of a wait.
`readNow` reads that many chats immediately, without pace and quota limits. The
`settings` tool changes the pace or pauses the queue, and the change applies at
once.

**For the user.** The GUI page **Memory** (`gui/src/memory`), `/memory` and
`solomon memory` (`internal/memory/console`) use the same functions of
`internal/memory` as the tools, over every project. They browse wings, rooms and
links, approve rules, edit, restore an earlier version, delete, and control the
reading. The page uses `/__solomon/memories`, which answers only to the
interface. A rule is approved with the text the user saw: if it changed
meanwhile, the approval is refused. `solomon memory` changes something only from
an interactive terminal, so a script or an agent cannot approve its own rule.

Deleting a chat deletes the memories that came only from it. Memories confirmed
in another chat stay. Removing a project with its data also deletes its
memories. A room that also holds memories of other projects can be deleted only
with `allProjects=true`.

**Scope.** Writes follow the Usage level. `allProjects=true` needs an approval;
see [Usage permissions](usage.md#chats-of-other-projects).
