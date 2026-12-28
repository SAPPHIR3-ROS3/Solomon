# Startup and CLI

## Purpose

Documents how the `solomon` binary boots, branches on subcommands, and constructs the interactive runtime.

## Packages and files

| Package / file | Responsibility |
|----------------|----------------|
| `cmd/solomon/main.go` | Entry: logging, CLI branches, daemon-backed TUI client |
| `cmd/solomon/exec.go` | `exec` / `temp exec` client: flags, credentials of the caller, exit code |
| `internal/daemon/` | Client side of the daemon: state, discovery, start on demand, HTTP and WebSocket calls |
| `internal/daemon/console/` | Protocol and terminal side of commands that run in the daemon (`exec`, `add`, `remove`) |
| `cmd/solomon/server/` | Detached local server lifecycle (`start`/`status`/`stop`/`restart`/`logs`) |
| `internal/server/` | Local HTTP host: health, Vite proxy, process lifecycle |
| `internal/agent/cievents` | CI event schema, JSONL/collector sinks, exit codes |
| `internal/config/exec_resolve.go` | Saved config first; caller env/env-file provider fallback for machine exec |
| `internal/prompt` | Embedded `.tmpl` defaults, disk store, startup SHA review |
| `internal/paths` | `SolomonHome()` → `~/.solomon`, `PromptTemplatesDir()` |
| `internal/config` | Load/save TOML, onboard setup, provider resolve, model pick |
| `internal/project` | `Resolve(wd)` → canonical root + 64-char hex id |
| `internal/logging` | Structured logs in `~/.solomon/logs.db`; detached output under `logs/` |
| `internal/chatstore` | Empty or loaded `Session` passed into runtime |
| `internal/agent/runtime` | `NewRuntime`, `InitMCP`, `Run`, `RunPromptOnce` |

## Key functions

| Function | File | Behavior |
|----------|------|----------|
| `main` | `cmd/solomon/main.go` | Early command dispatch; daemon-backed TUI; logging and setup in the PTY child |
| `runExecCLI` | `cmd/solomon/exec.go` | Send the prompt to the daemon and print its events |
| `daemon.Ensure` | `internal/daemon/client.go` | Start callback set to `server.EnsureDaemon` by the CLI |
| `config.ReadExecProvider` / `config.ExecConfig` | `internal/config/exec_resolve.go` | Read caller credentials; prefer complete saved daemon config for `--json`/`--jsonl` |
| `prompt.InstallTemplates` | `internal/prompt/install.go` | SHA review + sync before writing `prompts/templates/` (`make install`) |
| `paths.PromptTemplatesDir` | `internal/paths/paths.go` | `~/.solomon/prompts/templates/` |
| `providersetup.RunInitialSetup` | `internal/providersetup/onboard.go` | First-run / incomplete LLM setup (required provider) |
| `providersetup.RunOnboardWizard` | `internal/providersetup/onboard.go` | General preferences plus provider-specific setup (optional skips on re-run) |
| `config.NeedsOnboard` | `internal/config/onboard.go` | True when the selected provider, base URL, credentials or model is missing |
| `config.ResolveProvider` | `internal/config/config.go` | Active provider from `current.*` |
| `project.Resolve` | `internal/project/project.go` | Map cwd → `(root, hex)` |
| `agentruntime.NewRuntime` | `runtime/core.go` | OpenAI client, default `Mode: "agent"` |
| `Runtime.InitMCP` | `runtime/mcp.go` | Start MCP manager from config |
| `Runtime.Run` | `runtime/repl_run.go` + `runtime/repl/` | Interactive loop |
| `Runtime.RunPromptOnce` | `runtime/core.go` | Single user message + turns |

## Startup flow

```mermaid
flowchart LR
  start[Run solomon]
  mode{CLI mode}
  client[daemon TUI client]
  child[daemon PTY child]
  load[Load config and initialize readline]
  setup[RunInitialSetup if needed]
  tpl[prompt.StartupTemplates]
  proj[Resolve directory and restore terminal chat]
  repl[NewRuntime / Run]
  execOnce[daemon console / exec]
  other[Other CLI command]
  start --> mode
  mode -->|default or tui or attach| client --> child --> load
  load --> setup --> tpl --> proj --> repl
  mode -->|exec or temp exec| execOnce
  mode -->|maintenance| other
```

## CLI branches (early exit)

Before initial setup, `main` handles:

- `solomon server ...` → detached local server lifecycle; bypasses interactive provider setup
- `solomon debug profile` → captures daemon profiles; see [Profiling](../development/profiling.md)
- `solomon add ...`, `solomon remove skill <name>` → run in the daemon over the `/__solomon/console` WebSocket; questions appear in the terminal
- `solomon exec` / `solomon temp exec` → `runExecCLI`, same WebSocket (human or `--json` / `--jsonl`; readline skipped in machine mode; **no** `StartupTemplates` — use interactive REPL to accept template edits)
- `solomon acp` → relays stdio to the ACP server in the daemon
- `solomon upgrade` → the daemon checks for the release and reserves the update; the command starts the coordinator, which stops the daemon
- `solomon nightly [on|off]` → select or inspect the update channel through the daemon
- `solomon support ...`, `solomon vault ...`, `solomon storage verify-legacy-projects|verify-legacy-chats` → diagnostics, vault management and legacy-storage verification

After initial setup on the **interactive REPL path** (the daemon-launched
`--daemon-tui` child), `prompt.StartupTemplates` runs before the session loop:
copies missing `.tmpl` files, then prompts only when on-disk content diverges
from a saved `[prompt_templates]` SHA (tampering after accept). Template
upgrades from a new binary are synced during `make install` via `solomon
templates install` (SHA check before writing files). See [Configuration](../user-guide/configuration.md#prompt_templates-system-prompt-templates).

Interactive entry points:

- default — `solomon` attaches to a daemon-owned PTY running `Runtime.Run`
- `solomon tui [directory]` / `solomon attach [directory]` — explicit aliases for the same client
- REPL `/temp` — ephemeral in-memory chat ([`commands.TempChat`](../../internal/agent/commands/resume.go))

## Session construction at boot

The daemon-launched PTY child allocates an empty `chatstore.Session` (placeholder checkpoint fields, empty messages), then tries to restore the chat linked to `SOLOMON_TERMINAL_ID` for that project. The REPL or `/resume` otherwise loads or assigns ids; see [Sessions and storage](sessions-and-storage.md).

## Extension points

- New global CLI subcommands: implement the behavior in `internal/server` and add a branch in `main` that calls it through `internal/daemon` (mirror `add`/`remove`).
- Boot-time defaults: `NewRuntime` and `config.Root` fields.

## Related code

- [`cmd/solomon/main.go`](../../cmd/solomon/main.go)
- [`internal/config/config.go`](../../internal/config/config.go)
- [`internal/project/project.go`](../../internal/project/project.go)

## See also

- [Runtime and REPL](runtime-and-repl.md)
- [Configuration](../user-guide/configuration.md)
- [Building and releases](../development/building-and-releases.md)
