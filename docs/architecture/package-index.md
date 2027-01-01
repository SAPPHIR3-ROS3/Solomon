# Package index

Canonical map of every Go package under `internal/` and `cmd/`, plus non-Go integration roots. The GUI (`gui/`), the desktop app (`gui/desktop/`) and the terminal UI (`tui/`) are outside this map. Use this when you need to find where something lives before reading code.

**Tiers**

| Tier | Meaning |
|------|---------|
| Core | Entry, runtime loop, LLM, persistence — start here for turn/REPL bugs |
| Feature | Tools, slash, skills, MCP, checkpoints — behavior you extend |
| Support | Config, paths, UX helpers, search, auth plumbing |
| Integration | Cursor sidecar, updater, provider wizards |

Deep dives stay in linked articles; this file is the single checklist.

## Core

| Path | Role | Article |
|------|------|---------|
| `cmd/sandbox-worker/` | Sandbox process used when the parent binary is built with the race detector | [Plan vs build](plan-vs-build.md) |
| `cmd/solomon/` | Binary entry: CLI flags, wizard, `Runtime` bootstrap | [Startup and CLI](startup-and-cli.md) |
| `cmd/solomon/server/` | Detached local server lifecycle commands and log reader | [Local server](server.md) |
| `cmd/solomon/server/detach/` | Platform-specific process detachment for the local server | [Local server](server.md) |
| `cmd/solomon/debug/` | `solomon debug profile` command | [Profiling](../development/profiling.md) |
| `cmd/solomonh/` | Privileged helper: machine-wide agent permission policy, secrets vault, network filter and their services | [Agent permissions](../user-guide/configuration.md#agent-permissions) |
| `cmd/solomonh/agentpermissions/` | Agent permission policy, protected storage, elevation and local test marker; Solomon reads the policy from here | [Agent permissions](../user-guide/configuration.md#agent-permissions) |
| `cmd/solomonh/install/` | Protected installation of the signed or locally built helper, and verification against the signed release | [Agent permissions](../user-guide/configuration.md#agent-permissions) |
| `cmd/solomonh/wfp/` | Windows Filtering Platform service run by the helper, and the client the web proxy uses | [Agent permissions](../user-guide/configuration.md#agent-permissions) |
| `cmd/solomonh/vaultsvc/` | Secrets vault service in the helper: per-user vaults, protected daemon launch, caller verification | [Vault](vault.md) |
| `cmd/solomonh/vaultsvc/machosign/` | Ad-hoc signature with the hardened runtime for the macOS daemon copy | [Vault](vault.md#hardening) |
| `cmd/solomonh/service/` | Runs and installs the system service of the helper: Windows service, systemd unit, OpenRC script, start on request, launchd daemon | [Vault](vault.md) |
| `internal/acp/` | ACP transport, session lifecycle, model configuration and client integration | [ACP integration](../user-guide/acp.md) |
| `internal/acp/bridge/` | `solomon acp`: relays stdio to the daemon and resumes sessions after it restarts | [ACP integration](../user-guide/acp.md) |
| `internal/catalog/` | Model catalog of the configured providers, discovered and cached by the daemon | [LLM layer](llm-layer.md) |
| `internal/daemon/` | Client side of the daemon: state, discovery, start on demand, calls | [Local server](server.md) |
| `internal/daemon/console/` | Commands that run in the daemon and print in a terminal | [Startup and CLI](startup-and-cli.md) |
| `internal/daemon/release/` | Update state and actions of the daemon, for terminal clients | [Local server](server.md) |
| `internal/modelreasoning/` | Automatic provider reasoning capability decoding and model-scoped metadata cache | [ACP integration](../user-guide/acp.md) |
| `internal/server/` | Local HTTP host: web GUI, chat, project, settings, update, vault and console APIs, process lifecycle | [Local server](server.md) |
| `internal/server/editor/` | ACP server hosted by the daemon: sessions, prompts, permissions | [ACP integration](../user-guide/acp.md) |
| `internal/server/customization/` | Customization HTTP APIs for rules, skills, models, and agents | [Local server](server.md) |
| `internal/server/guest/` | Refuses connections that virtual machines and containers make through the host loopback | [Local server](server.md#connections-from-virtual-machines-and-containers) |
| `internal/server/httpx/` | Shared HTTP request decoding and response helpers | [Local server](server.md) |
| `internal/server/quota/` | Provider quota parsing and reset APIs | [Local server](server.md) |
| `internal/server/quota/announced/` | Announced ChatGPT reset tracking and source agreement | [Local server](server.md) |
| `internal/server/sleepinhibitor/` | Platform sleep inhibition during active runs | [Local server](server.md) |
| `internal/server/tcppeer/` | Finds the process on the client end of a local TCP connection | [Local server](server.md#connections-from-virtual-machines-and-containers) |
| `internal/server/terminal/` | Terminal sessions, process adapters, and HTTP endpoints | [Local server](server.md) |
| `internal/server/widgetframe/` | Empty page, closed to the network, that receives an HTML widget | [Network and isolation](sessions-and-storage.md#network-and-isolation) |
| `internal/server/clone/` | Git repository cloning and discovery of GitHub, Git credential helper, and SSH identities | [Local server](server.md) |
| `internal/guicustom/` | Local daemon client for chat-driven GUI customization without restarting sessions | [Local server](server.md#development-frontend) |
| `internal/agent/runtime/` | REPL, turns, session I/O, MCP init, Cursor hooks | [Runtime hub](runtime.md) |
| `internal/agent/filelocks/` | Registry of the files that running agents reserve or edit | [Native tools](native-tools.md#file-locks-between-agents) |
| `internal/agent/runs/` | Registry, logs and result delivery of background scripts and shell processes | [Background runs](background-runs.md) |
| `internal/agent/shellscope/` | Files that a shell command may change, read from its text | [Agent turn pipeline](agent-turn-pipeline.md#tool-call-batches) |
| `internal/agent/subagent/` | Active subagent registry and lifecycle tracking | [Runtime hub](runtime.md) |
| `internal/agent/runtime/btw/` | Transient `/btw` side questions and output buffering | [Agent turn pipeline](agent-turn-pipeline.md#btw-side-stream) |
| `internal/agent/runtime/btw/input/` | Terminal acquisition for `/btw` listener input | [Agent turn pipeline](agent-turn-pipeline.md#btw-side-stream) |
| `internal/agent/runtime/btw/listener/` | Streaming-time `/btw` trigger listener | [Agent turn pipeline](agent-turn-pipeline.md#btw-side-stream) |
| `internal/agent/runtime/turnloop/` | Agent turn loop: stream, tool exec, compaction, interrupt | [Agent turn pipeline](agent-turn-pipeline.md) |
| `internal/agent/runtime/toolbatch/` | Concurrent execution of requested native tool batches | [Agent turn pipeline](agent-turn-pipeline.md#tool-call-batches) |
| `internal/agent/runtime/repl/` | REPL loop, readline wiring | [Runtime — REPL](runtime-repl.md) |
| `internal/agent/runtime/repl/editor/` | Multiline raw-mode editor (keys, render, history, `@` picker) | [Runtime — REPL](runtime-repl.md) |
| `internal/agent/runtime/repl/replhl/` | Input syntax highlighting (`@`, shell lines) | [Runtime — REPL](runtime-repl.md) |
| `internal/agent/runtime/repl/shellhist/` | Shell command history for `!` replay | [Runtime — REPL](runtime-repl.md) |
| `internal/agent/runtime/repl/shelllex/` | Shell line lexer for highlighting/completion | [Runtime — REPL](runtime-repl.md) |
| `internal/agent/runtime/replcomplete/` | Tab completion (slash, `@`, paths) | [Runtime — REPL](runtime-repl.md) |
| `internal/agent/runtime/multiline/` | Terminal modes, input readiness, paste and key sequence translation | [Runtime — REPL](runtime-repl.md) |
| `internal/llm/` | Streaming chat facade, usage, backend factory | [LLM layer](llm-layer.md) |
| `internal/llm/anthropic/` | Anthropic Messages API adapter | [LLM layer](llm-layer.md) |
| `internal/llm/apitype/` | Shared request/response type helpers | [LLM layer](llm-layer.md) |
| `internal/llm/images/` | Image placeholders and tool image attachments | [LLM layer](llm-layer.md) |
| `internal/llm/images/token/` | Image token encoding and placeholder expansion | [LLM layer](llm-layer.md) |
| `internal/llm/promptparts/` | Prompt token split helpers for usage display | [LLM layer](llm-layer.md) |
| `internal/llm/ratelimit/` | Shared parsing of Claude rate-limit reset notices | [LLM layer](llm-layer.md) |
| `internal/llm/stream/` | OpenAI completion streaming (`StreamText`, `StreamAssistantTurn`) | [LLM layer](llm-layer.md) |
| `internal/llm/streamio/` | Writers for assistant content and reasoning output | [LLM layer](llm-layer.md) |
| `internal/llm/transport/` | Provider HTTP error type and `Retry-After` parsing | [LLM layer](llm-layer.md) |
| `internal/tokcount/` | Tiktoken `o200k_base` prompt estimates (messages, tools, vision) | [LLM layer](llm-layer.md) |
| `internal/chatquery/` | Read-only listing, search, statistics and SQL on saved chats | [Native tools](native-tools.md#finding-and-measuring-saved-chats) |
| `internal/chatstore/` | Chat persistence, legacy session migration, and media references | [Sessions and storage](sessions-and-storage.md) |
| `internal/database/` | SQLite schemas, connection reuse, event storage, and backups | [Sessions and storage](sessions-and-storage.md) |
| `internal/project/` | Project hex id, workspace root resolution | [Sessions and storage](sessions-and-storage.md) |
| `internal/paths/` | `~/.solomon` layout helpers | [Sessions and storage](sessions-and-storage.md) |
| `internal/config/` | TOML config load/merge | [Configuration](../user-guide/configuration.md) |
| `internal/config/guisettings/` | GUI settings document and persistence | [Configuration](../user-guide/configuration.md) |
| `internal/prompt/` | System prompt render (`RenderAgent`, `RenderChat`) | [Plan vs build](plan-vs-build.md) |
| `internal/prompt/templates/` | Embedded `.tmpl` defaults (copied to `~/.solomon/prompts/templates/` at runtime) | [Plan vs build](plan-vs-build.md), [Configuration](../user-guide/configuration.md#prompt_templates-system-prompt-templates) |
| `internal/prompt/shellutils/` | OS-specific shell hints in templates | [Supporting packages](supporting-packages.md) |

## Feature

| Path | Role | Article |
|------|------|---------|
| `internal/agent/tools/` | Native tools (agent/chat), router `Exec` | [Native tools](native-tools.md) |
| `internal/agent/toolenv/` | `Env` struct — callbacks and deps passed into every tool | [Native tools](native-tools.md#toolenv) |
| `internal/agent/filedigest/` | Facts and lines of the files kept in a compaction summary | [Agent turn pipeline](agent-turn-pipeline.md#files-after-a-compaction) |
| `internal/agent/slash/` | Slash line parse and dispatch | [Skills and slash](skills-and-slash.md) |
| `internal/agent/commands/` | Slash command implementations | [Skills and slash](skills-and-slash.md) |
| `internal/agent/commands/connect/` | `/connect` provider wizard | [Startup and CLI](startup-and-cli.md) |
| `internal/agent/cievents/` | JSON/JSONL event schema for `exec --json` | [Runtime — orchestration](runtime-orchestration.md) |
| `internal/tooling/` | `Invocation` type, legacy `<tool_calls>` XML | [Native tools](native-tools.md) |
| `internal/sandbox/` | SDK sources embedded in the binary | [Plan vs build](plan-vs-build.md) |
| `internal/sandbox/compile/` | Go source → WASM for `orchestrate` scripts | [Plan vs build](plan-vs-build.md) |
| `internal/sandbox/host/` | wazero host module, SDK RPC bridge | [Plan vs build](plan-vs-build.md) |
| `internal/sandbox/ipc/` | JSON line protocol for worker ↔ parent | [Plan vs build](plan-vs-build.md) |
| `internal/sandbox/parent/` | Spawn and drive `sandbox-worker` subprocess | [Plan vs build](plan-vs-build.md) |
| `internal/sandbox/run/` | wazero runtime, WASM module cache, `sdk.Parallel` branches and shared store | [Plan vs build](plan-vs-build.md) |
| `internal/sandbox/sdk/` | Script-facing API (`ReadFile`, `Shell`, …) | [Plan vs build](plan-vs-build.md) |
| `internal/sandbox/worker/` | `solomon sandbox-worker` serve loop | [Plan vs build](plan-vs-build.md) |
| `internal/tooloutput/` | Tool result truncation, compression, history cuts and spill to `temp/` | [Supporting packages](supporting-packages.md) |
| `internal/compression/` | JSON, log and search compressors ported from Headroom | [Agent turn pipeline](agent-turn-pipeline.md#tool-output-compression) |
| `internal/imagegen/` | Image generation through provider image APIs | [LLM layer](llm-layer.md) |
| `internal/videogen/` | Video generation through asynchronous video APIs and video model detection | [LLM layer](llm-layer.md) |
| `internal/speech/` | Speech model download, transcription queue and `speech-worker` process | [LLM layer](llm-layer.md#videos) |
| `internal/whisper/` | Whisper speech recognition in Go | [LLM layer](llm-layer.md#videos) |
| `internal/embedding/` | EmbeddingGemma 2 text model in Go: file reader, tokenizer and layers | [Native tools](native-tools.md#memory) |
| `internal/neural/` | Matrix and vector kernels shared by the local models, with AVX2 and NEON assembly | [LLM layer](llm-layer.md#videos) |
| `internal/localmodel/` | Download checked by SHA-256 and worker process shared by the local models | [LLM layer](llm-layer.md#videos) |
| `internal/vectors/` | Text in, vector out: model download, check and `embedding-worker` process | [Native tools](native-tools.md#memory) |
| `internal/video/` | Video reading: frames, sound peaks, contact sheets and transcripts | [LLM layer](llm-layer.md#videos) |
| `internal/widgets/pages/` | HTML pages for charts, forms, mockups, calculators, explainers and comparisons | [Sessions and storage](sessions-and-storage.md#ready-made-pages) |
| `internal/widgets/standalone/` | Exported HTML widgets that open on their own, without network access | [Chat media](sessions-and-storage.md#chat-media) |
| `internal/widgets/` | Chat widgets: hashed copies of media shown inside replies | [Sessions and storage](sessions-and-storage.md) |
| `internal/imagepreview/` | Fractional block image rendering | [Image previews](../user-guide/image-previews.md) |
| `internal/mediaartifact/` | Media descriptors and persistent snapshots | [Image previews](../user-guide/image-previews.md) |
| `internal/pdfinspect/` | PDF analysis, rendering, extraction, and editing with embedded PDFium WebAssembly | [Native tools](native-tools.md) |
| `internal/terminalmedia/` | Terminal media presentation, widget strips and carousel | [Image previews](../user-guide/image-previews.md) |
| `internal/isolation/` | Native and OCI process isolation backends | [Usage permissions](usage.md) |
| `internal/gitrun/` | Git commands of the daemon, without repository programs outside the sandbox | [Usage permissions](usage.md) |
| `internal/usage/` | Usage levels and exact-action approvals | [Usage permissions](usage.md) |
| `internal/virtualization/` | Docker, Podman, libvirt, QEMU, VirtualBox and VMware engines: command plans, listings and limits | [Native tools](native-tools.md#containers-and-virtual-machines) |
| `internal/virtualization/qemu/` | QEMU machines kept by Solomon or started outside it: disks, start commands, processes and QMP monitor | [Native tools](native-tools.md#containers-and-virtual-machines) |
| `internal/approvalwait/` | Context hook that reports when a tool call is waiting for a user approval | [Usage permissions](usage.md) |
| `internal/mcp/` | MCP client manager and OpenAI adapter | [MCP integration](mcp-integration.md) |
| `internal/mcp/argtypes/` | Generate typed Go arguments from MCP tool schemas | [MCP integration](mcp-integration.md) |
| `internal/cloak/` | Go-owned native CloakBrowser client and minimal official Playwright shim | [MCP integration](mcp-integration.md#native-cloakbrowser-fallback) |
| `internal/skills/` | Skill registry, install, search | [Skills and slash](skills-and-slash.md) |
| `internal/checkpoint/` | Checkpoint sequences, labels, goto | [Checkpoints](checkpoints.md) |
| `internal/checkpoint/staging/` | Byte snapshots for file restore | [Checkpoints](checkpoints.md) |
| `internal/filechanges/` | Git snapshots of files changed during a chat turn | [Checkpoints](checkpoints.md) |
| `internal/instructions/` | `AGENTS.md` / fallbacks loader | [Supporting packages](supporting-packages.md) |
| `internal/search/` | Legacy web search backends plus the internal Exa/Parallel router and monthly balance state | [Supporting packages](supporting-packages.md) |
| `internal/webfetch/` | Legacy HTTP fetch plus internal Exa/Parallel/native CloakBrowser fetch adapters and router | [Supporting packages](supporting-packages.md) |
| `internal/weblimit/` | Web backend rate-limit detection, reset handling, and browser suspensions | [MCP integration](mcp-integration.md) |
| `internal/webaccess/` | Web permission decisions for HTTP, browser, shell, MCP, and WebSocket traffic | [Agent permissions](../user-guide/configuration.md#agent-permissions) |
| `internal/webbridge/` | Isolated local bridge that applies the web policy to browser and WebSocket traffic | [Agent permissions](../user-guide/configuration.md#agent-permissions) |
| `internal/webbridge/tunnel/` | Policy-checked SOCKS5 tunnel for TCP and UDP, sandbox relay and SSH wrappers | [Usage](usage.md#non-http-protocols) |
| `internal/research/` | Research engine: asynchronous jobs, parsing, quality checks, LLM integration | [Deep research](research.md) |
| `internal/research/html/` | HTML rendering templates for research results | [Deep research](research.md) |
| `internal/roles/` | Manual subagent score catalog, table formatting, and role lookup | [Native tools](native-tools.md#subagent-roles) |
| `internal/roles/benchmarks/` | Disabled automatic benchmark score storage, refresh, and publishing | [Native tools](native-tools.md#subagent-roles) |
| `internal/roles/scoring/` | Disabled automatic benchmark normalization and aggregation helpers | [Native tools](native-tools.md#subagent-roles) |
| `internal/pathglob/` | Glob `**` matching for `find` | [Native tools](native-tools.md) |
| `internal/plan/` | Plan file read, write, sections, todos, status | [Plan vs build](plan-vs-build.md) |
| `internal/gitignore/` | `.gitignore` matcher for `find` | [Native tools](native-tools.md) |
| `internal/licenses/` | Embedded catalog of third-party licenses for `/license` and Settings → Licenses | [Supporting packages](supporting-packages.md#third-party-licenses) |
| `internal/atmention/` | `@` file/folder tags and picker scoring | [Runtime — REPL](runtime-repl.md) |
| `internal/docs/` | Embedded docs corpus, BM25 retrieval for `docsRetrieval` and `/docs` | [Supporting packages](supporting-packages.md) |
| `internal/bm25/` | BM25, BM25F and BM25+ ranking shared by docs, skill search and tool output compression | [Supporting packages](supporting-packages.md) |
| `internal/versionkey/` | Numeric version keys extracted from model and release names | [Supporting packages](supporting-packages.md) |
| `internal/vault/keeper/` | Starts a signed release that opens the vault for a daemon solomonh refuses | [Vault](vault.md#vault-keeper) |
| `internal/vault/proxyca/` | Persistent proxy CA: per-user root and short-lived intermediates, Windows `LocalMachine\Root` store | [Vault](vault.md) |
| `internal/vault/` | Solomon client and protocol for the solomonh secrets vault, daemon cache, placeholders | [Vault](vault.md) |
| `internal/vault/vaultfile/` | Encrypted `secrets.vault` format, master password, export and import | [Vault](vault.md) |

## Support

| Path | Role | Article |
|------|------|---------|
| `internal/processconsole/` | Hidden Windows consoles for background rebuild commands and their subprocesses | [Building and releases](../development/building-and-releases.md) |
| `internal/portrelay/` | Ports of sandboxed background processes on `localhost` | [Background runs](background-runs.md#ports) |
| `internal/processidentity/` | Process creation identity for safe lifecycle cleanup on Linux, macOS and Windows | [Building and releases](../development/building-and-releases.md) |
| `internal/lifecycle/` | Linux, Windows and macOS daemon/client update coordination and recovery | [Building and releases](../development/building-and-releases.md) |
| `internal/sourcebuild/` | Detached `make hot-install` coordinator for rebuilding a running Solomon from a source checkout | [Building and releases](../development/building-and-releases.md#rebuild-from-inside-solomon) |
| `internal/installprogress/` | Terminal checklist of `make hot-install`: step markers, download bars, sapphire palette | [Building and releases](../development/building-and-releases.md) |
| `internal/npmdeps/` | Readiness check of installed npm packages against the whole lockfile | [Building and releases](../development/building-and-releases.md) |
| `internal/logging/` | Logs in SQLite with a file fallback, notifications and diagnostics | [Supporting packages](supporting-packages.md) |
| `internal/fifolock/` | Context-aware mutexes that serve waiters in arrival order | [Agent turn pipeline](agent-turn-pipeline.md#tool-call-batches) |
| `internal/sshclient/` | OpenSSH client for `sdk.SSH`: destinations, script delivery, password prompt | [SSH](ssh.md) |
| `internal/readable/` | Commands as the user must read them: decoded PowerShell payloads, visible control characters | [SSH](ssh.md#encoded-commands) |
| `internal/secureinput/` | Hidden terminal input for passwords and keys, redacted secret type, keyboard lock | [Secure input](secure-input.md) |
| `internal/secretrequest/` | Secrets the agent asks the user for: pending requests, references and values held in memory | [Secure input](secure-input.md#requests-from-the-agent) |
| `internal/networkhealth/` | Finds and repairs connection failures to remote providers | [LLM layer](llm-layer.md#api-resilience) |
| `internal/support/` | Daemon-independent anonymous diagnostic report for `solomon support` | [Local server](server.md#lifecycle) |
| `internal/support/delivery/` | Sends anonymous reports, saves the undelivered ones and sends them later | [Report delivery](server.md#report-delivery) |
| `internal/support/launcher/` | Runs the support report as a separate process | [Local server](server.md#lifecycle) |
| `internal/musl/` | Tells musl systems such as Alpine from glibc ones, for the desktop asset and the browser | [Supporting packages](supporting-packages.md) |
| `internal/memory/` | Lasting memories: rooms, links, versions, sources, search by words and meaning | [Native tools](native-tools.md#memory) |
| `internal/memory/capture/` | Queue that reads past chats into memories, extraction, cleanup and progress | [Native tools](native-tools.md#memory) |
| `internal/memory/console/` | `/memory` and `solomon memory` commands | [Native tools](native-tools.md#memory) |
| `internal/memory/meaning/` | Daemon loop that prepares the model and indexes memories by meaning | [Native tools](native-tools.md#memory) |
| `internal/memoryprofile/` | Bounded anonymous memory metrics for the daemon and verified Solomon desktop processes | [Memory diagnostics](../development/memory-diagnostics.md) |
| `internal/profiling/` | On-demand pprof captures of the daemon: HTTP handler and client | [Profiling](../development/profiling.md) |
| `internal/systemlanguage/` | Detects the operating system language used as the default reply language | [Configuration](../user-guide/configuration.md) |
| `internal/termcolor/` | Lipgloss palette, usage line, `NO_COLOR` | [Supporting packages](supporting-packages.md) |
| `internal/peercred/` | Process and user at the other end of a Unix socket | [Vault](vault.md) |
| `internal/childproc/` | Starts ordinary child processes when the daemon is hardened: with the user token on Windows, from the readable copy on Linux | [Vault](vault.md#hardening) |
| `internal/clipboard/` | Cross-platform paste of images and files in the REPL, dropped images | [Supporting packages](supporting-packages.md) |
| `internal/programming/` | Language server command discovery, automatic server catalog, language identification, protocol message framing and suggested command line checkers and formatters | [Local server](server.md) |
| `internal/programming/broker/` | The daemon's single pool of language servers: agent queries, editor connections, approval and sandboxed start | [Native tools](native-tools.md#language-server) |
| `internal/programming/session/` | Persistent language server sessions shared by editors and the agent: document sync, unsaved buffers, queries, diagnostics and workspace edits | [Native tools](native-tools.md#language-server) |
| `internal/programming/textual/` | Approximate declarations, documentation, callers, implementations and name occurrences from source text, used without a language server | [Native tools](native-tools.md#text-fallback) |
| `internal/desktopgit/` | Machine-readable Git history and status parsing for the desktop bridge | [Supporting packages](supporting-packages.md) |
| `internal/title/` | Chat title slug and LLM refinement | [Supporting packages](supporting-packages.md) |
| `internal/modelsapi/` | List models from provider API | [Supporting packages](supporting-packages.md) |
| `internal/networkhttp/` | Refresh HTTP connection pools when system routes change and before retries; transport limited to public addresses | [Supporting packages](supporting-packages.md) |
| `internal/networkpolicy/` | Persist interface selection, identify network devices, and control Solomon access through interfaces and Tailscale MagicDNS | [Interface and terminal](../user-guide/interface-and-terminal.md) |
| `internal/modelsdev/` | Public models.dev catalog and its normalization | [Supporting packages](supporting-packages.md) |
| `internal/logo/` | ASCII banner | [Supporting packages](supporting-packages.md) |
| `internal/auth/anthropic/claude/` | Anthropic SDK client, Claude Code version lookup/cache, and the older OAuth login that Claude Sub no longer uses | [LLM layer](llm-layer.md) |
| `internal/auth/openai/codex/` | ChatGPT Sub OAuth, token refresh | [LLM layer](llm-layer.md) |
| `internal/auth/openai/codex/chat/` | Codex chat request shaping | [LLM layer](llm-layer.md) |
| `internal/auth/cursor/` | Cursor Sub OAuth, model catalog, direct Agent endpoint | [LLM layer](llm-layer.md#cursor-sub-direct-agent-connection) |
| `internal/auth/oauthutil/` | Shared OAuth browser and PKCE utilities | [Supporting packages](supporting-packages.md) |
| `internal/providersetup/` | Provider setup for the first run, onboarding and `/connect` | [Supporting packages](supporting-packages.md) |
| `internal/providerui/` | Provider connection bridge for the desktop UI | [Supporting packages](supporting-packages.md) |

## Integration

| Path | Role | Article |
|------|------|---------|
| `internal/integrations/claude/` | Official Claude SDK sidecar process and CLI login | [LLM layer](llm-layer.md) |
| `internal/integrations/cursor/` | Sidecar install paths, process manager, embed | [Cursor integration](cursor-integration.md) |
| `internal/integrations/cursor/agent/` | Cursor Agent SDK runtime wrapper (Go) | [Cursor integration](cursor-integration.md) |
| `internal/updater/` | GitHub release check, install, restart | [Supporting packages](supporting-packages.md) |
| `integrations/claude/` | Node.js sidecar for the official Claude Agent SDK, with a Go embed file | [LLM layer](llm-layer.md) |
| `integrations/cursor/` | Node.js OpenAI-compatible proxy (not Go) | [Cursor integration](cursor-integration.md) |
| `test/` | Integration and unit tests (package `test`; platform subfolders use their own package names) | [Testing](../development/testing.md) |

## `toolenv` — tool execution context

Native tools receive an [`Env`](../../internal/agent/toolenv/env.go) built by [`Runtime.toolEnv(inv)`](../../internal/agent/runtime/exec.go). The type lives in `internal/agent/toolenv/`; `internal/agent/tools/env.go` re-exports it as `tools.Env` so handlers stay in the `tools` package without import cycles.

| Field | Set by runtime | Used for |
|-------|----------------|----------|
| `ProjHex`, `ProjRoot` | session project | Path resolution, spill paths |
| `Cfg` | loaded TOML | Web search merge, tool limits |
| `MCP` | `InitMCP` | `dispatchExternal` MCP calls |
| `RunSubagent` | turn loop | `subagent` requests, including resume and background runs |
| `SetMode`, `CurrentMode` | REPL / tools | Agent vs chat mode guards |
| `CheckpointStageProjAbs`, `CheckpointBeforeProjAbs`, `CheckpointRecordEdit`, `CheckpointCpSeq` | checkpoint hooks | `editFile` staging for `/goto` |
| `ActivateInstructionsFromAbsPath`, `ActivateInstructionsFromShellCommand`, `MergeInstructionBlock` | instructions loader | `readFile` / `shell` activating `AGENTS.md` |

When adding a tool that needs runtime state, extend `toolenv.Env` first, wire fields in `runtime/exec.go` `toolEnv(inv)`, then read them from the handler in `internal/agent/tools/`.

## Alphabetical quick reference

| Path | Tier |
|------|------|
| `cmd/sandbox-worker/` | Core |
| `cmd/solomon/` | Core |
| `cmd/solomon/debug/` | Core |
| `cmd/solomon/server/` | Core |
| `cmd/solomon/server/detach/` | Core |
| `cmd/solomonh/` | Core |
| `cmd/solomonh/agentpermissions/` | Core |
| `cmd/solomonh/install/` | Core |
| `cmd/solomonh/service/` | Core |
| `cmd/solomonh/vaultsvc/` | Core |
| `cmd/solomonh/vaultsvc/machosign/` | Core |
| `cmd/solomonh/wfp/` | Core |
| `integrations/claude/` | Integration |
| `integrations/cursor/` | Integration |
| `internal/acp/` | Core |
| `internal/acp/bridge/` | Core |
| `internal/agent/cievents/` | Feature |
| `internal/agent/commands/` | Feature |
| `internal/agent/commands/connect/` | Feature |
| `internal/agent/filedigest/` | Core |
| `internal/agent/filelocks/` | Core |
| `internal/agent/runs/` | Core |
| `internal/agent/runtime/` | Core |
| `internal/agent/runtime/btw/` | Core |
| `internal/agent/runtime/btw/input/` | Core |
| `internal/agent/runtime/btw/listener/` | Core |
| `internal/agent/runtime/multiline/` | Core |
| `internal/agent/runtime/repl/` | Core |
| `internal/agent/runtime/repl/editor/` | Core |
| `internal/agent/runtime/repl/replhl/` | Core |
| `internal/agent/runtime/repl/shellhist/` | Core |
| `internal/agent/runtime/repl/shelllex/` | Core |
| `internal/agent/runtime/replcomplete/` | Core |
| `internal/agent/runtime/toolbatch/` | Core |
| `internal/agent/runtime/turnloop/` | Core |
| `internal/agent/shellscope/` | Core |
| `internal/agent/slash/` | Feature |
| `internal/agent/subagent/` | Core |
| `internal/agent/toolenv/` | Feature |
| `internal/agent/tools/` | Feature |
| `internal/approvalwait/` | Feature |
| `internal/atmention/` | Feature |
| `internal/auth/anthropic/claude/` | Support |
| `internal/auth/cursor/` | Support |
| `internal/auth/oauthutil/` | Support |
| `internal/auth/openai/codex/` | Support |
| `internal/auth/openai/codex/chat/` | Support |
| `internal/bm25/` | Feature |
| `internal/catalog/` | Core |
| `internal/chatquery/` | Core |
| `internal/chatstore/` | Core |
| `internal/checkpoint/` | Feature |
| `internal/checkpoint/staging/` | Feature |
| `internal/childproc/` | Support |
| `internal/clipboard/` | Support |
| `internal/cloak/` | Feature |
| `internal/compression/` | Feature |
| `internal/config/` | Core |
| `internal/config/guisettings/` | Core |
| `internal/daemon/` | Core |
| `internal/daemon/console/` | Core |
| `internal/daemon/release/` | Core |
| `internal/database/` | Core |
| `internal/desktopgit/` | Support |
| `internal/docs/` | Feature |
| `internal/embedding/` | Feature |
| `internal/fifolock/` | Support |
| `internal/readable/` | Support |
| `internal/secretrequest/` | Feature |
| `internal/secureinput/` | Support |
| `internal/sshclient/` | Feature |
| `internal/filechanges/` | Feature |
| `internal/gitignore/` | Feature |
| `internal/gitrun/` | Feature |
| `internal/guicustom/` | Core |
| `internal/imagegen/` | Feature |
| `internal/imagepreview/` | Feature |
| `internal/instructions/` | Feature |
| `internal/integrations/claude/` | Integration |
| `internal/integrations/cursor/` | Integration |
| `internal/integrations/cursor/agent/` | Integration |
| `internal/isolation/` | Feature |
| `internal/licenses/` | Feature |
| `internal/installprogress/` | Support |
| `internal/lifecycle/` | Support |
| `internal/llm/` | Core |
| `internal/llm/anthropic/` | Core |
| `internal/llm/apitype/` | Core |
| `internal/llm/images/` | Core |
| `internal/llm/images/token/` | Core |
| `internal/llm/promptparts/` | Core |
| `internal/llm/ratelimit/` | Core |
| `internal/llm/stream/` | Core |
| `internal/llm/streamio/` | Core |
| `internal/llm/transport/` | Core |
| `internal/localmodel/` | Feature |
| `internal/logging/` | Support |
| `internal/logo/` | Support |
| `internal/mcp/` | Feature |
| `internal/mcp/argtypes/` | Feature |
| `internal/mediaartifact/` | Feature |
| `internal/memory/` | Core |
| `internal/memory/capture/` | Core |
| `internal/memory/console/` | Core |
| `internal/memory/meaning/` | Core |
| `internal/memoryprofile/` | Support |
| `internal/modelreasoning/` | Core |
| `internal/modelsapi/` | Support |
| `internal/modelsdev/` | Support |
| `internal/musl/` | Support |
| `internal/networkhttp/` | Support |
| `internal/networkpolicy/` | Support |
| `internal/neural/` | Feature |
| `internal/npmdeps/` | Support |
| `internal/pathglob/` | Feature |
| `internal/paths/` | Core |
| `internal/pdfinspect/` | Feature |
| `internal/peercred/` | Support |
| `internal/plan/` | Feature |
| `internal/portrelay/` | Support |
| `internal/processconsole/` | Support |
| `internal/processidentity/` | Support |
| `internal/profiling/` | Support |
| `internal/programming/` | Support |
| `internal/programming/broker/` | Support |
| `internal/programming/session/` | Support |
| `internal/programming/textual/` | Support |
| `internal/project/` | Core |
| `internal/prompt/` | Core |
| `internal/prompt/shellutils/` | Core |
| `internal/prompt/templates/` | Core |
| `internal/providersetup/` | Support |
| `internal/providerui/` | Support |
| `internal/research/` | Feature |
| `internal/research/html/` | Feature |
| `internal/roles/` | Feature |
| `internal/roles/benchmarks/` | Feature |
| `internal/roles/scoring/` | Feature |
| `internal/sandbox/` | SDK sources embedded in the binary | [Plan vs build](plan-vs-build.md) |
| `internal/sandbox/compile/` | Feature |
| `internal/sandbox/host/` | Feature |
| `internal/sandbox/ipc/` | Feature |
| `internal/sandbox/parent/` | Feature |
| `internal/sandbox/run/` | Feature |
| `internal/sandbox/sdk/` | Feature |
| `internal/sandbox/worker/` | Feature |
| `internal/search/` | Feature |
| `internal/server/` | Core |
| `internal/server/clone/` | Core |
| `internal/server/customization/` | Core |
| `internal/server/editor/` | Core |
| `internal/server/guest/` | Core |
| `internal/server/httpx/` | Core |
| `internal/server/quota/` | Core |
| `internal/server/quota/announced/` | Core |
| `internal/server/sleepinhibitor/` | Core |
| `internal/server/tcppeer/` | Core |
| `internal/server/terminal/` | Core |
| `internal/server/widgetframe/` | Core |
| `internal/skills/` | Feature |
| `internal/sourcebuild/` | Support |
| `internal/speech/` | Feature |
| `internal/support/` | Support |
| `internal/support/delivery/` | Support |
| `internal/support/launcher/` | Support |
| `internal/systemlanguage/` | Support |
| `internal/termcolor/` | Support |
| `internal/terminalmedia/` | Feature |
| `internal/title/` | Support |
| `internal/tokcount/` | Core |
| `internal/tooling/` | Feature |
| `internal/tooloutput/` | Feature |
| `internal/updater/` | Integration |
| `internal/usage/` | Feature |
| `internal/vault/` | Feature |
| `internal/vault/keeper/` | Feature |
| `internal/vault/proxyca/` | Feature |
| `internal/vault/vaultfile/` | Feature |
| `internal/vectors/` | Feature |
| `internal/versionkey/` | Feature |
| `internal/video/` | Feature |
| `internal/videogen/` | Feature |
| `internal/virtualization/` | Feature |
| `internal/virtualization/qemu/` | Feature |
| `internal/webaccess/` | Feature |
| `internal/webbridge/` | Feature |
| `internal/webbridge/tunnel/` | Feature |
| `internal/webfetch/` | Feature |
| `internal/weblimit/` | Feature |
| `internal/widgets/` | Feature |
| `internal/widgets/pages/` | Feature |
| `internal/widgets/standalone/` | Feature |
| `internal/whisper/` | Feature |
| `test/` | Integration |

## See also

- [Overview](overview.md) — design tenets and dependency graph
- [Supporting packages](supporting-packages.md) — support-package entry points
- [Cookbook](../development/cookbook.md) — change recipes
