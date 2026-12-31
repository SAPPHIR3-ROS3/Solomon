# Configuration

Solomon stores user settings in `~/.solomon/config.toml`. MCP servers use a separate file (see [MCP integration](../architecture/mcp-integration.md)).

## Main file

The terminal welcome logo can be customized with `~/.solomon/banner/ascii/logo.txt`
and an optional `~/.solomon/banner/colors/colors.txt`, without changing the
configuration or recompiling.
See [Custom welcome logo](terminal-setup.md#custom-welcome-logo) for the format,
size limits, and fallback behavior.

Path: `~/.solomon/config.toml`. Schema: [`config.Root`](../../internal/config/config.go).

### Agent permissions

```toml
[agent_permissions]
files = "workspace"
web = "ask"
usage = "ask-execution"
backend = "internal"
```

- `files` accepts `none`, `workspace`, `user`, or `system`. The composer can request a level up to the daemon maximum for the next turn. The daemon rejects unknown levels and requests above the maximum. Files attached to a chat are always available to its tools and sandboxed commands. Your home directory and its configuration (Git, GitHub CLI, SSH) are passed to sandboxed commands only at `user` or `system`. Your Git name and email are the exception: commits can use them at every level. Tools installed there, such as Node.js in `~/.local/bin`, are also available only at those levels.
- `web` accepts `none`, `ask`, `ask-new-links`, or `open`. The stored value `ask-new-sites` is read as `ask-new-links`.
- `usage` accepts `read-only`, `ask`, `ask-execution`, or `full`.
- `backend` selects `internal` (default), `docker`, or `podman`. It selects the sandbox, not the Files/Web/Usage maximums.

On Linux, Files set to User or System lets GitHub CLI read its configuration. Credentials stored in the host keyring remain outside the sandbox, even if you attach the configuration file. If `gh` works in your terminal but gets HTTP 401 in Solomon, ask the agent to run the command on the host. Select **Usage → Ask for execution**, then approve the host command and any Web request to `api.github.com`. For proxy, DNS or Web errors, check the full `gh auth status` output before changing credentials.

On Windows, AppContainer uses a restricted PATH, so an installed `gh.exe` may only be available to host commands. Files access exposes configuration files, while the host credential store requires host execution. The same Usage approval applies, and managed Web access requires the `SolomonWFP` service.

Files, Web and Usage defaults and maximums live in the machine-wide policy. Without a trusted revision the daemon uses the compiled defaults and maximums (Files `workspace`, Web `ask` with maximum `ask-new-links`, Usage `ask-execution`). The composer can choose a level within that maximum for one turn. Shell and MCP calls retain their existing pre-execution checks on recognized paths to the protected configuration.

The installers and `make hot-install` try to install the signed `solomonh` asset from the current public release. They request administrator authorization only after verifying the download. If the release has no helper or authorization is declined, Solomon installation can finish and the existing permission policy stays in effect. The helper is installed at the following protected location:

| Platform | Installed helper | Protected policy |
| --- | --- | --- |
| Linux | `/usr/local/libexec/solomon/solomonh` | `/etc/solomon-agent-permissions/policy.json` |
| macOS | `/Library/PrivilegedHelperTools/org.solomon.solomonh` | `/private/var/db/solomon-agent-permissions/policy.json` |
| Windows | `Program Files\Solomon\solomonh.exe` | `HKLM\SOFTWARE\SolomonAgentPermissions` |

On Linux and macOS the binary and parent directories must be root-owned and non-writable by groups and other users. On Windows the binary and its parent directories must use administrator-owned ACLs that permit writes only to Administrators, SYSTEM or TrustedInstaller. Keep the installation protected from ordinary user processes.

From an interactive elevated terminal, run the installed helper with `permission files user` to change the maximum or `permission files workspace default` to change the default. Lowering the maximum also lowers the default if needed. The helper displays both values before asking for confirmation and requires the signed current release online before saving. An interrupted or rejected change keeps the previous revision.

All helper code lives under `cmd/solomonh/`: the entry point, the policy and its protected storage (`agentpermissions/`, which Solomon also reads), the protected installation and release verification (`install/`), the secrets vault (`vaultsvc/`), the service that runs it (`service/`) and the Windows filtering service (`wfp/`). `make hot-install` installs the signed helper of the current release. On Windows the same step registers the `SolomonWFP` service on the protected copy in `Program Files\Solomon`, replacing older registrations or stray `solomonh wfp-service` processes, and repairs it when it is missing or stopped. On Linux with systemd or OpenRC and on macOS it installs and repairs the vault service (`solomonh.service`, `/etc/init.d/solomonh`, `org.solomon.solomonh`); on other Linux systems Solomon asks for the administrator password to start it, once per boot, unless the system runs `/usr/local/libexec/solomon/start-vault` as root at boot (on WSL: `command=` in the `[boot]` section of `/etc/wsl.conf`). There, `sudo <installed helper> uninstall` removes the service, the helper, the protected daemon copies and the permission policy; vaults stay in `~/.solomon/vault`. To test changes under `cmd/solomonh/`, run `make unsigned-hot-install` on Linux, macOS or Windows: it performs the same installation, but builds the helper from the current checkout and installs it with administrator authorization (it sets `SOLOMON_TEST_UNSIGNED_HELPER=1`, which also works directly). Only that installed build can use the protected, digest-bound test marker to skip online release verification. Installing a signed helper removes the marker, so the next plain `make hot-install` replaces the local helper with the release's; use `make unsigned-hot-install` for every installation while working on the helper. Both work from a Solomon terminal, and the test mode is not passed on to the restarted daemon. Rebuilds started from Settings, `/rebuild` or `solomon server rebuild` have no terminal for the password prompt and never install a local helper.

A full release is not needed for a helper change: new signed revisions of the helper are published inside the current release (see [Helper revisions](../development/building-and-releases.md#helper-revisions)). Solomon accepts every signed revision of the current release and offers the newest one when the installed helper differs. An update of Solomon itself always includes an outdated helper. `helper_update` chooses how: `manual` (default) shows a download button with a small shield in the GUI and the update in the terminal welcome banner, installed with `/upgrade` or `solomon upgrade`. `automatic` downloads it in the background and immediately requests administrator authorization, with the system dialog in the GUI and with `sudo` at the next terminal startup. A dismissed automatic request is not repeated until the daemon restarts; the button remains available. Set it in **Settings → Advanced → solomonh updates** or with `/autoupdate helper on|off`. When the GitHub API rate limit is reached, every Solomon process (daemon, terminals, CLI) skips release checks until the reset time GitHub reports, stored in `~/.solomon/run/github-rate-limit`; set `GH_TOKEN` for a higher limit.

Solomon Desktop uses the same helper from **Settings → Access → Permissions**, with a native confirmation followed by system elevation. Linux desktop elevation requires a system polkit agent and `pkexec`. The browser settings view can display the policy; use the installed helper from an elevated administrator terminal if desktop elevation is unavailable. The approval assumes the system requires real user authorization for elevation and does not grant passwordless elevation to agent processes.


| Field | Role |
| ----- | ---- |
| `current.provider`, `current.model` | Default model for new GUI and terminal chats; ACP and `exec` keep theirs in `surfaces/acp.toml` and `surfaces/exec.toml` |
| `image_model.provider`, `image_model.model` | Default image-generation model; when unset, uses the first available image model, preferring the chat provider |
| `video_model.provider`, `video_model.model` | Default video-generation model; when unset, a generation request must specify one |
| `SOLOMON_SPEECH_MODEL` (environment) | Path of another multilingual Whisper model in ggml `q5_1` format, such as `ggml-small-q5_1.bin`: more accurate and about three times slower than the default |
| `model_modes.<provider>.<model>` | Saved `reasoning_effort` and `fast_mode` for each model, restored when switching models |
| `providers.<name>` | Named provider blocks (`base_url`, `api_key`, `api_protocol`, …) |
| `recent_models.<name>` | Recent model ids per provider |
| `[gui.background]`, `[gui.chat]`, `[gui.models]`, `[gui.docs]` | GUI preferences grouped like the Settings page |
| `[programming_languages.<id>]` | Language history and LSP preferences; see [Programming Languages](programming-languages.md) |
| `user_name` | Shown / used in-session |
| `subagent_timeout_minutes` | Subagent time budget in minutes (default `20`; settings range `1`–`180`) |
| `subagent_max_depth` | Nested subagent depth limit (default `4`; settings range `1`–`32`) |
| `[api_resilience]` | LLM HTTP retry, backoff, circuit breaker, timeouts (optional; defaults in code) |
| `reasoning_effort` | Main chat reasoning profile (`none`, `minimal`, `low`, `medium`, `high`, `xhigh`/Extra high, or `max`); unset leaves the provider default |
| `subagent_reasoning_effort` | Default reasoning profile for nested runs; tool calls may override it |
| `log_level`, `max_response_tokens` | Log verbosity (default `info`) and output cap (unset: provider default); settings accept `1`–`1048576` tokens |
| `show_thinking`, `show_usage_stats` | Reasoning preview (default `false`) / usage footer (default `true`) |
| `show_file_changes` | File-change display (default `true`) |
| `anonymize` | Use a neutral system prompt without Solomon product identity (default `false`) |
| `[tools].legacy`, `[tools].legacy_force` | Legacy XML tool calling (global); see below |
| `[tools].cursor_internal_tools` | **Deprecated** — always normalized to `false`; `/cursortools off` confirms; see [Cursor integration](#cursor-integration-tool-execution) |
| `response_language` | Reply language; when empty, follows the system language (English if it cannot be detected) |
| `compaction_threshold_tokens` | Auto compaction threshold; a new message compacts from 85% of it (default `131072`; values below `32768` use the default; settings maximum `1048576`) |
| `skill_search_min_normalized_score` | BM25 minimum for skill search (default `0.05`; range `0`–`1`, `0` disables the cutoff) |
| `sidebar_version` | Chat sidebar of the GUI and the prototype terminal: `v2` (default) is the inbox with a shared **Completed** section, `v1` the classic list. Same as **Settings → Chat → Inbox side panel** and `/sidebar v1\|v2` in the prototype terminal |
| `complete_chats_after_days` | Days without activity before a chat moves to **Completed** in the GUI sidebar (**Settings → Chat → Complete inactive chats**). Default `7`; `0` disables it. Pinned chats never move |
| `sandbox.environment` | Names of extra environment variables that sandboxed commands can read, for example `["GH_TOKEN"]`. Agents can see their values. Locale, time zone, editor and toolchain directories are always passed (default empty) |
| `tool_output.max_bytes`, `tool_output.max_lines` | Tool result truncation before LLM (defaults 65536 / 2048) |
| `tool_output.compress` | Shorten long logs, searches and JSON lists for the model, and cut older outputs as the context grows (default `true`) |
| `memory.capture` | Read completed chats and compactions into memories automatically (default `false`). Enable in **Memory** or **Settings → Chat → Automatic memories**. No model download required. |
| `memory.model` | Background reading and review model: `provider/model` or `chat` (default: original chat model for reading, current model for review). Compaction uses the chat model. |
| `memory.chats_per_hour` | Pace of the automatic reading (default `2`; range `1`–`60`). Also in the **Memory** page |
| `memory.five_hour_limit`, `memory.weekly_limit` | Percentage of the provider quota above which the reading waits (defaults `60` and `80`; range `1`–`100`) |
| `memory.search_by_meaning` | Find memories also when they use other words or another language (default `false`). Turning it on downloads a 310 MB model, which runs on this computer and uses about as much memory while searching. Also **Settings → Chat → Search memories by meaning** and `/memory meaning on` |
| `web_search_engine` | Default engine for the **`webSearch`** tool and native `fetchWeb` backend selection (omit for `duckduckgo`) |
| `research_max_rounds`, `research_max_urls_per_round`, `research_max_content_chars` | Deep-research limits; defaults `8`, `3`, and `15000` |
| `[web_fetch]` | HTTP fetch headers, blocked domains, and redirect cap (optional) |
| `[server].dev_mode`, `[server].dev_directory` | Default server development mode and GUI source directory; editable in Advanced, applied at the next server start/restart |
| `server_port` | Stable TCP port for the local Solomon server (default `64000`; `SOLOMON_SERVER_PORT` overrides and is persisted). The server listens on all IPv4 interfaces; `SOLOMON_SERVER_HOST=127.0.0.1` keeps it on loopback |
| `fast_mode` | Provider-specific fast mode for ChatGPT Sub, Claude Sub, Cursor Sub and Cursor API (default `true`; toggle with `/fast`) |
| `install_layout` | Update package layout: `split` (default) or `standalone`, selected in Advanced settings |
| `helper_update` | `manual` (default) or `automatic`: how new signed `solomonh` revisions are installed. Automatic still requires administrator authorization (toggle with `/autoupdate helper`). |
| `update_channel` | `stable` (default) or `nightly`: which releases are offered as updates (**Settings → General → Update channel**, `solomon nightly on\|off` or `/nightly on\|off`). Selecting `nightly` installs the newest nightly; going back to `stable` keeps the installed build until a newer stable release |
| `autoupdate` | Download newer releases of the channel in the background (**Settings → General → Auto update**, or `/autoupdate`). Default `false`. A development build is never replaced automatically by the daemon; one whose commit is ahead of the latest release is not reported as needing an update either |
| `autoupgrade` | Also install the downloaded release and restart: at REPL startup, in the same terminal, or in the background once no chat or terminal is active (**Settings → General → Auto upgrade**, or `/autoupgrade`). Default `true`; it only applies while `autoupdate` is on. A release whose automatic installation fails is not tried again on its own |
| `doc_search_min_normalized_score` | BM25 minimum for `/docs` and `docsRetrieval` (default `0.05`; range `0`–`1`) |
| `doc_search_full_article_score` | Normalized score threshold for returning a full article on short queries (default `0.9`; range `0`–`1`) |
| `[export].path` | Optional absolute directory for `/export` markdown files (default root `~/.solomon/exported/`) |
| `[[roles.subagent]]` | Optional economical model pool for nested subagents (see below) |
| `[prompt_templates]` | SHA256 per edited system prompt template (see below) |

### GUI preferences

The `gui` section belongs to the graphical interface and follows its Settings
sections. `[gui.background].keep_awake` prevents system sleep while the daemon runs (default `false`). The page lives at `/settings`; General, Chat, Models, Advanced, and Docs stay on that page.
The daemon reads and writes it through `GET /__solomon/gui-settings` and
`PATCH /__solomon/gui-settings`; changes persist in this same file, including for the
native client. Settings writes preserve unrelated backend settings and do not contact providers.

General contains **User name** (`user_name`) followed by **Response language**
(`response_language`). Advanced exposes `compaction_threshold_tokens`,
`subagent_timeout_minutes`, `subagent_max_depth`, `log_level`, `research_timeout_seconds`, the three `research_max_*` limits,
`tool_output.compress`, and `tool_output.max_bytes` / `tool_output.max_lines`. These settings remain in
their existing runtime TOML locations; they are not duplicated under `gui`.
General and Advanced save valid edits automatically after a short typing pause
or when leaving a field. Save failures retain the entered value and offer Retry.
Log level changes take effect at the next application startup.

Advanced also contains **Dev server**, **Server port**, and **GUI source directory**.
The dev switch and source path are stored under `[server]`; the port remains at
root `server_port`. Configure a GUI directory containing `package.json` and `src`
before enabling development mode. Source paths must be absolute or start with `~/`.
The repository root is also accepted and resolves to its `gui` directory. Windows
paths copied with surrounding quotes are accepted and saved without the quotes.
Saving these settings does not restart the running server. The next
`solomon server start`, `solomon server run`, or `solomon server restart` applies
the saved mode. Explicit `start normal` or `start dev <gui-directory>` arguments
override the saved mode for that invocation. `SOLOMON_SERVER_PORT` still takes
precedence over the saved port.

Provider quotas are available in Models settings and through the horizontal quota
bars to the left of the notification bell in Home and chat. When ChatGPT or Claude
reports available banked resets, **Use available reset** opens a confirmation before
consuming one. **Cancel** or Escape leaves the reset unused. After confirmation,
Solomon refreshes the quota windows and available count; failed requests can be
retried without consuming the same reset twice.

Bars with a known window (ChatGPT, Claude and Cursor) carry a tick at the usage an
even pace would have reached by now. More than five points above it, the excess
turns red with **Slow down**; more than five below, the gap turns green with
**Go faster**. A full bar is red and reads **Out of usage**.

Claude subscription usage comes from the official Agent SDK and the Claude CLI
login, and is read at most once every twenty minutes. When Claude does not return
it, Solomon keeps showing the last values and waits before asking again; this does
not affect chats. The SDK does not report banked resets, so Solomon reads those
separately, and the usage bars stay available when that check fails.

```toml
server_port = 64000

[server]
dev_mode = true
dev_directory = "/path/to/Solomon/gui"
```


```toml
[gui.chat]
auto_close_tool_calls = false
start_tool_calls_collapsed = false
start_reasoning_collapsed = false
floating_letters = false
floating_letters_density = "medium"
composer_quota_bars = true

[gui.models.hidden_models]
OpenAI = ["model-hidden-from-selector"]

[gui.docs]
```

`auto_close_tool_calls` collapses tool activity when the model's run ends.
`start_tool_calls_collapsed` controls its initial state independently. Both default
to `false`. The first load migrates existing chat preferences from browser storage
only if the corresponding config key is absent. After a successful save, the GUI
removes those browser keys and uses the config as the source of truth.

`start_reasoning_collapsed` starts reasoning sections closed (default `false`).
`floating_letters` enables the floating-text animation (default `false`);
`floating_letters_density` accepts `low`, `medium` (default), `high`, or `max`.
`composer_quota_bars` shows usage bars in the composer (default `true`).

Model visibility is saved under `gui.models.hidden_models`. Old root-level
`hidden_models` and `model-visibility.json` values are migration inputs until the
first GUI write. Once `gui.models` exists, it takes precedence, including when no
models are hidden. `gui.docs` reserves the documentation section; it currently has
no editable preferences. Provider credentials and the active runtime model remain
in their backend sections.

### `[prompt_templates]` (system prompt templates)

Editable copies of the embedded system prompts live under `~/.solomon/prompts/templates/` (`agent.tmpl`, `chat.tmpl`, `title.tmpl`, `summarize.tmpl`, `summarize_system.tmpl`, `images.tmpl`, `atmention.tmpl`). Solomon copies missing files from the binary on first run. Legacy `plan.tmpl` and `build.tmpl` are removed automatically on startup.

| Situation | SHA compared against |
|-----------|----------------------|
| First edit (no entry in config) | SHA256 of the embedded default in the Solomon binary |
| After you accept a prior edit | SHA256 stored under `[prompt_templates]` in this file |

On **interactive** REPL startup, if a file on disk differs from its `[prompt_templates]` SHA (tampering after a prior accept), Solomon prints `&lt;name&gt; template has been modified` and prompts as above. Drift from a newer binary is handled during `make install` (`solomon templates install`) before files are written.

**Non-interactive** use (pipes, scripts, CI — stdin not a TTY): Solomon exits with an error listing modified templates and the absolute paths to `config.toml` and `prompts/templates/`. Fix by running `solomon` in a terminal to review changes, or update `[prompt_templates]` SHAs to match the files on disk.

Example after accepting a custom `agent.tmpl`:

```toml
[prompt_templates]
agent = "a1b2c3…"
```

Architecture: [Startup and CLI](../architecture/startup-and-cli.md), [Plan vs build](../architecture/plan-vs-build.md). Data layout: [data-layout.md](data-layout.md).

### `[export]` (chat markdown exports)

Optional override for where `/export` writes markdown transcripts. When omitted, Solomon uses `~/.solomon/exported/`.

| Key | Role |
|-----|------|
| `path` | Absolute directory; files land at `{path}/{YYYY-MM-DD}/{basename}.md` |

Example:

```toml
[export]
path = "/Users/me/solomon-exports"
```

`/export` reads this section but does not modify it. Behaviour (basename slug, duplicate suffixes, `/export last` guard, image appendix): [Usage and commands — `/export`](usage-and-commands.md#export-chat-transcript).

### Subagent roles

Optional pool of provider/model pairs for economical nested subagents (`[[roles.subagent]]` in TOML). The primary agent lists entries with the native `listSubAgents` tool, compares `description` and manually assigned `scores`, then passes the chosen `provider` and `model` to `subagent` via `roleProvider` and `roleModel`. Automatic benchmark score refresh and auto-fill are temporarily disabled. When both role fields are omitted, the subagent uses the **session** provider and model.

Configure one to five score characteristics in `[roles.table]`, then assign each score directly under `[roles.subagent.scores]`. Scores must be integers from `0` to `100`; a missing selected score is shown as unclassified and is never filled automatically. `/add subagent` guides both table setup and score entry.

Config load and save validate local structure: each row requires non-empty `provider` and `model`, a configured `[providers.<name>]`, valid manual scores, a score table, and a unique provider+model pair. Explicit role setup also checks the provider's live model list and requires network access and valid credentials. Routine config load and save do not contact providers.

| Key | Role |
|-----|------|
| `provider` | Named provider from `[providers.<name>]` |
| `model` | Model id on that provider |
| `description` | Short hint for the primary agent when choosing from the pool |
| `scores` | User-assigned `0`–`100` values keyed by a characteristic selected in `[roles.table]` |

Example:

```toml
[roles.table]
characteristics = ["reasoning", "cost", "speed"]

[[roles.subagent]]
provider = "openrouter"
model = "qwen-..."
description = "Fast codebase exploration"

[roles.subagent.scores]
reasoning = 75
cost = 90
speed = 85

[[roles.subagent]]
provider = "groq"
model = "llama-..."
description = "Cheap single-file tasks"

[roles.subagent.scores]
reasoning = 65
cost = 95
speed = 92
```

Agent tools: [Native tools — subagent roles](../architecture/native-tools.md#subagent-roles). Feature overview: [Subagent delegation](../features.md#subagent-delegation).

### `[tools]` (legacy XML tool calling)

Optional text-based tool protocol for models/backends without reliable native function calling. Persisted globally in `config.toml` (also toggled in-session with `/legacytools`).

| Key | Role |
|-----|------|
| `legacy` | When `true`, the model **may** use legacy `<tool_calls>` XML in assistant text (native API tools remain available unless force is on). |
| `legacy_force` | When `true`, native API tool_calls are disabled and the model **must** use legacy XML for tool invocations. Implies `legacy = true`. |

Example:

```toml
[tools]
legacy = true
legacy_force = false
```

Legacy root keys `legacy_tools` / `legacy_tools_force` are still read once for migration, then rewritten under `[tools]` on save.

| Combination | Effect |
|-------------|--------|
| both off | Native API tool_calls only |
| `legacy = true`, `force` off | Native preferred; model may also use `<tool_calls>` XML |
| `legacy_force = true` | Native API tools omitted from requests; model must use XML |

On-screen tool lines show intent on its own line, then `Tool: name …` (same for native and legacy). Syntax or JSON errors trigger an automatic retry turn with a correction message.

Wire format (assistant text):

```xml
<tool_calls>
<tool name="stat">
<intent>Inspect module metadata</intent>
<args>{"path":"go.mod"}</args>
</tool>
</tool_calls>
```

Rules: one `<tool_calls>` block per reply that invokes tools; optional prose before the block; no text after `</tool_calls>`; each `<args>` must be valid JSON matching the tool schema. Unknown tool names are rejected like malformed XML.

Architecture: [Agent turn pipeline](../architecture/agent-turn-pipeline.md#legacy-xml-tool-calling), [Native tools](../architecture/native-tools.md).

### Cursor integration (tool execution)

When the active provider is **Cursor API**, Solomon starts a local OpenAI-compatible **sidecar** and keeps **all tool execution in Go** on your project root.

### Cursor Sub (subscription)

Choose **`/connect` → Cursor Sub** to sign in to a Cursor subscription in your browser. Solomon stores the subscription session in its own `config.toml`, discovers the models available to that account, and sends requests directly to Cursor's subscription Agent endpoint. It does not need the Cursor desktop app, Cursor CLI, Node.js, or the optional Cursor API sidecar.

Cursor Sub uses the same Solomon turn loop as the other providers: streamed text and reasoning, model-specific fast/reasoning settings, images, native Solomon tool calls and their results, conversation history, and token usage. Tools run in Solomon, with the same project permissions and confirmation rules as for other providers. The available model list depends on the signed-in subscription.

If authentication expires or model requests return an authentication error, run **`/connect` → Cursor Sub** again to refresh the browser sign-in. Cursor Sub credentials are separate from credentials in a local Cursor installation.

For implementation details and test commands, see [Cursor Sub direct endpoint](../architecture/llm-layer.md#cursor-sub-direct-agent-connection).

| Key | Effective value | Role |
|-----|-----------------|------|
| `cursor_internal_tools` | **`false` always** | Deprecated. Cursor built-in tools (Read, Shell, …) are blocked; Composer uses registered Solomon tools (`orchestrate`, `searchTools`, `searchSkill`, `loadSkill`, …). Config load/save forces `false`; `/cursortools on` is rejected. |

Example (recommended — omit the key or set explicitly):

```toml
[tools]
cursor_internal_tools = false
```

**Setup:** `/connect` → Cursor API (requires Node.js). **Status:** `/integrations` (URL, health, install path). **Fast mode:** `/fast` when the provider supports it. **Confirm native-tools policy:** `/cursortools off` (listed in `/help` only after Cursor API is configured).

Sidecar env (set by Solomon at start): `CURSOR_API_PROXY_OBS=1` (structured proxy JSON in `~/.solomon/logs/cursor-sidecar.log`). `CURSOR_API_ALLOW_INTERNAL_TOOLS` is never set.

Architecture (fail-closed layers, HTTP API, tool bridge, debug): **[Cursor integration](../architecture/cursor-integration.md)**.

Implementation paths: [`integrations/cursor/`](../../integrations/cursor/), [`internal/integrations/cursor/`](../../internal/integrations/cursor/).

You can edit the file directly, use first-run or `/onboard` (OpenAI or Anthropic Compatible API), or manage providers and models in the REPL with `/connect` and `/models`.

### LLM providers

| Setup | `api_protocol` | Notes |
|-------|----------------|--------|
| `/onboard` or `/connect` → OpenAI Compatible API | `openai` (default) | Any OpenAI Chat Completions-compatible `base_url` |
| `/onboard` or `/connect` → Anthropic Compatible API | `anthropic` | Messages API (`POST …/v1/messages`); models loaded from the provider API |
| `/connect` → ChatGPT Sub | `openai` | OAuth; Codex middleware |
| `/connect` → Claude Sub | `anthropic` | Official Claude CLI login; chats run through the Claude Agent SDK |
| `/connect` → Cursor Sub | `openai` | Browser sign-in; direct subscription Agent endpoint, no Cursor app or CLI dependency |
| `/connect` → Cursor API | `openai` | Optional sidecar; see [Cursor integration](#cursor-integration-tool-execution) |

Claude Sub uses the login of the official Claude CLI. If you are already signed in with a subscription, `/connect` uses that login; otherwise it starts the CLI's own sign-in. An installed `claude` command is preferred; without one, Solomon uses the CLI bundled with the Agent SDK. Chats need Node.js 22.18 or newer. The CLI keeps and refreshes its own credentials. See [LLM layer](../architecture/llm-layer.md#claude-sub-and-the-anthropic-sdk).

Provider block fields: `base_url`, `api_key`, optional `api_protocol` (`openai` | `anthropic`). Anthropic official base: `https://api.anthropic.com` (normalized on save).

For ChatGPT Sub, Solomon automatically reads the stable `latest` version of
`@openai/codex` from the npm registry and uses it in its Codex requests. This does
not require npm or install any package. The version is cached for six hours in
`codex-client-version.json` under `SOLOMON_HOME` (normally `~/.solomon`). Refreshing
models in Settings also refreshes this version. If the registry is unavailable
or takes longer than three seconds, Solomon keeps the cached version, or uses
its built-in fallback if no version has been saved yet.

Model visibility switches in Settings save in the background to
`gui.models.hidden_models` in `config.toml`, using the migration described above.
Refreshing the catalog, selecting a model, or refreshing authentication cannot
overwrite them. The switches remain usable while saving; a failed save is shown as an error.

### REPL slash commands and config fields

Many slash commands write back to `config.toml` on save:

| Slash command | Config field | Notes |
|---------------|--------------|-------|
| `/name` | `user_name` | `/name clear` removes |
| `/language` | `response_language` | `/language clear` resets to the system language; custom rules and instruction files may stay in another language — see [Project instructions](project-instructions.md) |
| `/reasoning` | `reasoning_effort` | Main chat default |
| `/reasoning subagent [level\|reset]` | `subagent_reasoning_effort` | Show or save the subagent default, or reset it to the built-in default (`none`); a per-run `reasoningEffort` takes precedence |
| `/thinking` | `show_thinking` | Streamed reasoning preview |
| `/stats` | `show_usage_stats` | Token line after assistant turns |
| `/max_response` | `max_response_tokens` | Assistant output cap |
| `/timeout` | `subagent_timeout_minutes` | Range 1–180 |
| `/log` | `log_level` | `error`, `warning`, `info`, `debug`, `result` |
| `/threshold` | `compaction_threshold_tokens` | Auto `/summarize` when prompt tokens reach the limit, or 85% of it on a new message |
| `/legacytools` | `[tools].legacy`, `[tools].legacy_force` | Global, not per session |
| `/cursortools` | Deprecated Cursor native tools flag — always off; `/cursortools off` confirms (Cursor API configured) |
| `/fast` | `fast_mode` | Only when the active provider supports fast mode |
| `/autoupdate` | `autoupdate` | Download newer releases in the background |
| `/autoupgrade` | `autoupgrade` | Install downloaded releases without asking |
| `/nightly` | `update_channel` | Follow nightly or stable releases |
| `/autoupdate helper` | `helper_update` | Install new `solomonh` revisions automatically (`automatic`) or on request (`manual`) |

Commands such as `/configbackup`, `/update`, `/upgrade`, and `/version` do not add new config keys; `/onboard` overwrites wizard-managed provider fields.

### `[api_resilience]` (optional)

Overrides defaults from [`EffectiveAPIResilience`](../../internal/config/api_resilience.go). Omitted keys keep built-in defaults.

| Key | Default | Role |
|-----|---------|------|
| `max_retries` | `6` | Maximum attempts per request (clamped to 10). When omitted, failures that take long (timeouts, silence, empty answers) and local servers that do not answer stop after 3 |
| `base_delay_ms` | `1000` | Initial backoff before retry |
| `max_delay_ms` | `30000` | Cap on wait between retries |
| `jitter` | `true` | Randomize delay up to half the computed wait |
| `connect_timeout_sec` | `30` | TCP connect and response-header timeout (cap `300`) |
| `read_timeout_sec` | `0` (off) | Whole-request timeout for non-stream calls only (cap `3600`) |
| `circuit_open_sec` | `60` | After exhausting retries, block the host for this duration (cap `600`) |
| `stream_idle_timeout_sec` | `300` | Longest silence allowed while an answer is arriving (cap `3600`, negative = off). When omitted, it is 30 minutes for models on this computer or the local network |
| `offline_wait_sec` | `300` | How long a turn waits for the internet to return before failing (cap `3600`, negative = off) |

Example:

```toml
[api_resilience]
max_retries = 6
base_delay_ms = 1000
circuit_open_sec = 60
```

## Logs

Directory: `~/.solomon/logs`. Seven-day retention; file-only logging by default ([`cmd/solomon/main.go`](../../cmd/solomon/main.go)).

## Web search (`webSearch`)

The **`webSearch`** tool uses **`web_search_engine`** from `config.toml`. If empty or omitted, **`duckduckgo`** remains the compatibility default during the migration. Set it to **`internal`** to use the Exa/Parallel router with the native CloakBrowser fallback; `fetchWeb` uses the corresponding MCP fetch adapters and native fallback. Per-call **`engine`** and **`extras`** override merged config ([`MergeWebSearchExtras`](../../internal/agent/tools/web_search.go)).

Obscura is an optional backend. Solomon installers and upgrades never download
it. If you install the `obscura` executable on Solomon's `PATH`, Solomon starts
it on demand with an authenticated loopback CDP endpoint. It prefers Obscura
for browser tools and the native web fallback, including chats that enforce
the web policy. Those chats start the executable inside the browser network
namespace. A separate `SOLOMON_OBSCURA_CDP_URL` is ignored there, because that
server is outside the namespace. If Obscura is absent, fails to initialize,
or cannot intercept requests under the Web policy, Solomon uses CloakBrowser.
Existing pages stay on the backend that created them.

To use a separately managed Obscura instance, set
`SOLOMON_OBSCURA_CDP_URL=ws://127.0.0.1:9222/devtools/browser` in the Solomon
process environment. If the server uses `OBSCURA_CDP_TOKEN`, provide the same
variable to Solomon. This endpoint takes precedence over the executable on
`PATH`. The bridge uses the existing `playwright-core` installation. The virtual
WebAuthn tool returns a planned status
on Obscura until an official release supports virtual authenticators. The heap snapshot tools return a planned status
on Obscura until an official release can export V8 heap snapshots. Obscura performance tools collect per-tab measurements on demand
and report navigation, network events, User Timing and `EventLoopDelay`.
Event loop samples measure timer drift in the main document after any requested
reload. Scheduling and work in other tabs can affect the samples. Native trace insights
(`LongTasks`, `LayoutWork`, `ScriptWork`) and `ignoreCache` are unavailable. With Obscura, `get_css_styles` returns
computed and inline styles, plus candidate rules from accessible stylesheets.
The result reports limitations and prompts the agent to investigate thoroughly
when the task depends on which rule won the cascade. On Obscura v0.2.7, drag
uses mouse movements and supports page handlers for those events. JavaScript
`alert`, `confirm` and `prompt` are not surfaced as dialogs, so the dialog tool
reports planned support when no native dialog is pending. Alert messages
appear in `list_console_messages` while the page script continues immediately.

For `upload_file` on a separately managed instance, use a dedicated Obscura
server bound to loopback with
`OBSCURA_CDP_TOKEN` and `--allow-file-access`. Obscura uses that flag for both
CDP file uploads and `file://` navigation. Solomon validates upload paths
against the workspace as usual and opens an upload CDP session only when the
tool is called.

| `web_search_engine` | Required `config.toml` | Notes |
|--------------------|-------------------------|--------|
| **`duckduckgo`** (default) | None | HTML results; no API key. |
| **`internal`** | Internal Exa/Parallel MCP entries; official CloakBrowser installed by the standard installer | Alternates Exa and Parallel, retries the other backend on failure, and uses native CloakBrowser as the final fallback. Parallel search uses an atomic objective plus unquoted keyword queries of 3-6 words, and `site:` only with a bare domain. Parallel fetch is for a known URL, with an objective of at most 200 characters. No provider key is embedded in Solomon. |
| **`searxng`** | **`web_search_base_url`** | Your SearxNG instance only; no public pool. Per-call **`extras.baseURL`** overrides. |
| **`googlepse`** | **`web_search_api_key`** + **`web_search_cx`** | [Programmable Search Engine](https://developers.google.com/custom-search/v1/overview). **`maxResults`** capped at **10**. |
| **`brave`** | **`web_search_api_key`** | Brave subscription token. Optional **`extras.apiKey`** per call. |
| **`bing`** | **`web_search_api_key`** | Bing Web Search. Optional **`extras.endpoint`** on the tool call only (default in [`bing.go`](../../internal/search/bing.go)); no TOML mapping for endpoint. |

Example snippets:

```toml
web_search_engine = "duckduckgo"

web_search_engine = "internal"

web_search_engine = "searxng"
web_search_base_url = "https://search.example.net"

web_search_engine = "googlepse"
web_search_api_key = "YOUR_API_KEY"
web_search_cx = "YOUR_SEARCH_ENGINE_ID"

web_search_engine = "brave"
web_search_api_key = "YOUR_BRAVE_SUBSCRIPTION_TOKEN"

web_search_engine = "bing"
web_search_api_key = "YOUR_SUBSCRIPTION_KEY"
```

## Deep research

The `deepResearch` tool starts a background project-scoped investigation. The
job combines iterative searches, URL extraction, LLM synthesis, and a final
HTML report. `researchStatus` reads progress by job id. In the REPL, the same
jobs are managed with `/research`; see [Usage — `/research`](usage-and-commands.md#research).

| Key | Default | Role |
|-----|---------|------|
| `research_max_rounds` | `8` | Maximum search/synthesis rounds |
| `research_max_urls_per_round` | `3` | Maximum new URLs read per round; the first discovery round reads twice as many |
| `research_max_content_chars` | `15000` | Maximum extracted Markdown sent to the LLM per URL |
| `research_timeout_seconds` | `0` | Overall research time budget in seconds; `0` uses `subagent_timeout_minutes × 60` (normally `1200`). Settings range `0`–`10800` |
| `subagent_timeout_minutes` | `20` | Research time budget fallback, in minutes |

Example:

```toml
web_search_engine = "internal"
research_max_rounds = 8
research_max_urls_per_round = 3
research_max_content_chars = 15000
```

Research requires a persisted project session and cannot be started from
`solomon temp exec` or `/temp`. The internal web backend is configured through
the host-managed Exa/Parallel entries in `mcp.json`; no API key is placed in a
Solomon build. The standard installer also provisions the native CloakBrowser
fallback. Architecture and persistence details: [Deep research](../architecture/research.md).

## Web fetch (`fetchWeb`)

The optional `[web_fetch]` table controls the legacy HTTP fetcher. When
`web_search_engine = "internal"`, Exa/Parallel MCP fetch adapters and the
native CloakBrowser fallback are selected instead, while these settings still
describe the HTTP compatibility path.

| Key | Default | Role |
|-----|---------|------|
| `user_agent` | HTTP client default | Request `User-Agent` header |
| `accept_language` | `en-US,en;q=0.9` | Request `Accept-Language` header |
| `blocked_domains` | `[]` | Lowercase domains that are refused before the request |
| `max_redirects` | `10` (cap `30`) | Maximum redirects followed by the legacy fetcher |

Example:

```toml
[web_fetch]
user_agent = "Solomon/2026"
accept_language = "en-US,en;q=0.9"
blocked_domains = ["example.invalid"]
max_redirects = 10
```

## MCP configuration file

Path: `~/.solomon/mcp.json`, or the file in `SOLOMON_MCP_CONFIG`. If missing, Solomon starts without MCP servers.

With the secrets vault, credentials written in `env`, `headers` or `oauth.clientSecret` move to the vault and are replaced by a reference such as `${vault:mcp.github.GITHUB_TOKEN}`, resolved automatically. To change one, write the new value over the reference. Removing the entry or the server also deletes its secret from the vault; use `"disabled": true` to keep it. Renaming the server or variable renames the reference. A secret is only sent to the server it was entered for: after changing a server's `url`, or a provider's `base_url` in `config.toml`, enter the secret again. Do not synchronize `config.toml` or `mcp.json` between computers: the secrets stay in the vault of one of them. Move them with `solomon vault export` and `import`. The file in `SOLOMON_MCP_CONFIG` is handled the same way, with separate keys.

In **agent** mode, connected MCP tools are deferred through `orchestrate`. Use `searchTools` to discover their descriptions and arguments, then call them as `sdk.mcp.<tool>(intent, args)`. The arguments are a Go struct checked at compile time when the schema of the tool allows it, otherwise a `map[string]any`; MCP resources and prompts remain host-managed through the MCP manager.

Full schema, JSON example, and runtime behavior: [MCP integration](../architecture/mcp-integration.md).

## See also

- [Usage and commands](usage-and-commands.md)
- [Data layout](data-layout.md)
- [Startup and CLI](../architecture/startup-and-cli.md) — first-run wizard

### Settings tool

The native `settings` tool is available in agent and chat modes. Ask Solomon to
read settings or change a supported preference without editing `config.toml`.
`action: "read"` returns persisted values and an explicit catalog of supported
keys, types, ranges and enum values. A null value means the default is in use.

To change one setting, use `action: "update"`, `key`, `value`, and `expected`
(the value returned by the last read), together with the required `intent`.
The tool rejects unknown arguments, unsupported keys, incorrect types, invalid
ranges and stale expected values before writing. It reloads under the config
lock and saves atomically, preserving unrelated settings. Successful updates
record the setting name, before/after values and tool correlation in the
application log; the normal tool log also records calls and failures.

Supported preferences include response language, user name, reasoning effort,
fast mode, thinking/usage display, anonymization, automatic updates, subagent
timeout, response/compaction token limits and research limits. Providers,
credentials and advanced configuration are deliberately excluded.

Server startup settings (`server_port`, `server.dev_mode`, `server.dev_directory`)
are also supported, but require a daemon restart; the result reports `restart_required`.
GUI chat preferences persist immediately. Other successful changes automatically reload the supported preferences in the active
session, including the compaction threshold and the Cursor backend configuration.
The next model request uses the new values; requests and background jobs already
in progress retain their previous configuration. These live preferences need no restart.
Provider, model and service configuration remain unchanged by this reload.
If live reload fails after persistence, the tool explicitly reports
`persisted: true`, `applied: false` and an error instead of claiming success.
The tool validates changes but cannot guarantee that a model chooses the right
preference; it should be used only for changes requested by the user.
