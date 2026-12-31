import{n as e}from"./rolldown-runtime-sJBDdmOt.js";var t;function n(){return(n=e((()=>{t=`# Portal: Using Solomon

Practical guides for running Solomon, configuring providers, and understanding where data lives on disk.

## Articles

| Article | Summary |
|---------|---------|
| [troubleshooting.md](troubleshooting.md) | Startup, GUI, authentication, MCP, updates and safe diagnostics |
| [installation.md](installation.md) | Install script, \`go install\`, \`make build\`, PATH setup |
| [configuration.md](configuration.md) | \`~/.solomon/config.toml\`, web search engines, logs, \`[tools]\` legacy XML |
| [usage-and-commands.md](usage-and-commands.md) | CLI modes, features, slash commands (incl. \`/research\`, \`/export\`, \`/legacytools\`, \`/cursortools\`) |
| [phone-and-remote-access.md](phone-and-remote-access.md) | HTTPS, reverse proxies, Tailscale, blank screens and reload diagnostics on phones |
| [interface-and-terminal.md](interface-and-terminal.md) | Features available in the GUI, terminal, or both |
| [acp.md](acp.md) | Connect ACP clients to Solomon over stdio |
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
`})))()}var r;function i(){return(i=e((()=>{r="# Agent Client Protocol\n\nRun `solomon acp` to serve stable ACP v1 over stdio. Messages use newline-delimited JSON-RPC 2.0; stdout is reserved for the protocol and diagnostics go to stderr. The command relays messages to the ACP server in the Solomon daemon, which it starts when needed. After a daemon restart, sessions resume with the next message. Tools see the environment of the daemon, not of the editor. Configure T3 Code with executable `solomon` and arguments `[\"acp\"]`.\n\n## Supported agent methods\n\n| Method | Behavior |\n| --- | --- |\n| `initialize` | Negotiate v1 and advertise implemented capabilities |\n| `session/new` | Initialize a provider and an independent conversation at the requested absolute working directory |\n| `session/prompt` | Process text, images, resource links, and embedded resources; stream messages, thoughts, tool calls and results |\n| `session/cancel` | Cancel processing |\n| `$/cancel_request` | Cancel an in-flight request by its request ID |\n| `session/load` | Restore saved context and replay user messages and agent updates before responding |\n| `session/resume` | Restore saved context without replaying updates |\n| `session/list` | List saved sessions, optionally filtered by working directory, with pagination |\n| `session/close` | Cancel active work and release runtime resources while preserving saved history |\n| `session/delete` | Remove a saved conversation from the session history |\n| `session/set_mode` | Select Code or Chat mode |\n| `session/set_model` | Select a provider/model without changing global configuration |\n| `session/set_config_option` | Select a mode, model, reasoning effort, fast mode, or permission level for this conversation |\n\nThe initial session response includes modes and configuration selectors. The adapter discovers the catalogues of configured providers during session setup, with a five-second discovery budget. The active model and configured recent models remain available if a provider cannot be queried. Models are exposed through both `configOptions` and the legacy `models` session field; explicit model selection accepts `provider/model`. Reasoning values are `none`, `minimal`, `low`, `medium`, `high`, `xhigh`, and `max`; individual providers may impose narrower limits. Model finish reasons are mapped to ACP completion, token-limit, and refusal stop reasons.\n\n## Tools and MCP\n\nCode mode uses Solomon's agent tool set. Command execution is available through `sdk.Shell` inside `orchestrate`, with results in the orchestration result. When Web or Usage requires a decision, ACP sends `session/request_permission` to the client. A declined or unanswered request does not authorize the action. Chat mode selects Solomon's chat tool set. The client changes the mode with `session/set_mode` or the `mode` option; `/agent` and `/chat` also change it.\n\nClient-supplied MCP servers support stdio, streamable HTTP, and SSE. Their environment variables and headers are forwarded. Client definitions replace local definitions with the same name. Invalid definitions or client servers that fail to connect fail session creation instead of being silently ignored.\n\nFilesystem access and command execution use Solomon's native tools. ACP's `fs/*` and `terminal/*` methods belong to the client API and are not agent methods that Solomon must expose. The adapter does not require these optional client capabilities.\n\n## Persistence and boundaries\n\nConversations, provider/model selection, reasoning settings, mode, and replay history are stored in the database `$SOLOMON_HOME/data.db` (normally `~/.solomon/data.db`), written atomically and created with owner-only permissions. `acp/sessions` holds the session locks and any older JSON sessions, which remain readable. Images and binary attachments are stored under `acp/attachments`; the copies used for replay are under `media/chat-snapshots`. Authentication uses existing Solomon provider credentials; missing configuration returns ACP's authentication-required error. No separate ACP login/logout method is advertised.\n\nEach conversation has its own context and working directory, and different sessions can run prompts at the same time. Transport errors are reported and disconnecting cancels active work.\n\nAudio prompts are not advertised because Solomon's completion backend has no audio input path. Additional workspace roots and elicitation are likewise not advertised. Unknown methods return method-not-found; malformed requests, unsupported content, and invalid configuration values return protocol errors. ACP v2 is a draft and is not negotiated.\n\nSpecification: https://agentclientprotocol.com/protocol/v1/overview\n\n## Branding\n\nThe classic Solomon crown is supplied without a background in `initialize.result.agentInfo._meta[\"solomon/branding\"].icons`. The icon descriptor includes a self-contained PNG data URI, MIME type, and size; it needs no server or local path on the client. This is an implementation extension through ACP v1's `_meta` mechanism, not a standard icon field. Clients must explicitly support this extension to display it.\n\n`solomon acp --icon` exports the transparent SVG to stdout. The same vector asset is available at `site/assets/mark.svg`. The existing application icons retain their backgrounds. T3 Code currently ignores branding supplied by local ACP agents, so these Solomon-side changes alone do not replace its generic ACP icon.\n\nACP keeps its default model and the reasoning and fast-mode preference of each model in `$SOLOMON_HOME/surfaces/acp.toml`, separate from the GUI, the terminal, and `exec`. The file is created from the global selection the first time ACP is used; after that, changes on either side do not affect the other. Edit `provider` and `model` there to change the model of new sessions. If its provider is removed, the file is created again from the global selection. Reasoning changes update the ACP preference of the selected provider/model. Switching models restores that model's ACP preference and updates the client selector. Environment-only providers retain preferences in the ACP session snapshot. ACP exposes per-model reasoning levels when known, otherwise the classic fallback; an unset effort resolves to an allowed level.\n\nReasoning capabilities are discovered automatically from model catalogue responses without a per-provider opt-in. The shared decoder accepts Codex supported_reasoning_levels, Anthropic capabilities.effort, OpenRouter reasoning.supported_efforts, and Cursor parameter definitions. Claude subscription discovery preserves the official SDK supportedEffortLevels; Cursor subscription discovery also reads declared level variants. Missing or unusable metadata remains unknown rather than implying support for every effort.\n\nACP and the GUI expose only declared levels for known models, including minimal where supported. Models explicitly lacking configurable effort have no reasoning slider or ACP effort option. Unknown models retain none, low, medium, high, xhigh, and max; their label includes (reasoning levels unknown), highlighted in red in Solomon's GUI. ACP clients control their own label styling. Switching models resolves an incompatible saved selection to an allowed provider default, medium when allowed, or the first available level. Provider default remains absent from the selector.\n\n## Fast mode\n\nThe `fast` option uses ACP's `speed` category and appears only when the active provider and model support fast mode: ChatGPT, Claude, and Cursor subscriptions, plus Cursor API. Clients that advertise `session.configOptions.boolean` receive a boolean option; other clients receive a select with `off` and `on`. Fast mode defaults to on, as in the other Solomon interfaces.\n\nChanges apply to the conversation and update the ACP preference for the selected provider/model without changing its reasoning effort. Switching models restores that model's preference and updates the option list. Environment-only providers keep the preference in the session snapshot.\n\n## Permissions\n\nThe `files`, `web`, and `usage` options set the access levels of the conversation. They use the custom `_permissions` category and list only levels up to the maximum authorized by the installed policy; higher levels are rejected. Choosing the policy default makes the conversation follow that default. The choice is saved with the session. If the client supplied no MCP servers, changing a level restarts the locally configured ones.\n\n## Usage and cost\n\nAfter each model response, Solomon sends `usage_update` with the tokens in context and the context window of the model. If the window is unknown, the compaction threshold is used. The cumulative session cost in USD, including subagents and summaries, is present only when the provider reports it.\n\n## Plans\n\nChanges to the active plan are sent after tool calls and slash commands. Clients that advertise the `plan` capability receive `plan_update` and `plan_removed`; other clients receive the standard `plan` update, with an empty list when the plan is removed.\n\n## Slash commands\n\nSolomon advertises its slash commands and installed skills through `available_commands_update`; `/help` lists them. Send a command as the prompt text. Command output arrives as agent messages without entering the model context, while a skill starts a normal agent turn; confirmations use `session/request_permission`. `/models <provider/model>` switches only the current conversation. Commands that change saved settings update the global configuration without changing the globally selected model.\n\n`/btw` runs as a normal prompt, so it is available only when the session is idle. These commands are not available through ACP:\n\n- `/clear`, `/new`, `/temp`, `/resume`, `/exit`, and `/quit`: the client manages conversations.\n- `/password`: it needs the hidden input of the terminal.\n- `/connect`, `/disconnect`, `/onboard`, `/upgrade`, and `/nightly`: run them in the Solomon terminal.\n"})))()}var a;function o(){return(o=e((()=>{a='# Configuration\n\nSolomon stores user settings in `~/.solomon/config.toml`. MCP servers use a separate file (see [MCP integration](../architecture/mcp-integration.md)).\n\n## Main file\n\nThe terminal welcome logo can be customized with `~/.solomon/banner/ascii/logo.txt`\nand an optional `~/.solomon/banner/colors/colors.txt`, without changing the\nconfiguration or recompiling.\nSee [Custom welcome logo](terminal-setup.md#custom-welcome-logo) for the format,\nsize limits, and fallback behavior.\n\nPath: `~/.solomon/config.toml`. Schema: [`config.Root`](../../internal/config/config.go).\n\n### Agent permissions\n\n```toml\n[agent_permissions]\nfiles = "workspace"\nweb = "ask"\nusage = "ask-execution"\nbackend = "internal"\n```\n\n- `files` accepts `none`, `workspace`, `user`, or `system`. The composer can request a level up to the daemon maximum for the next turn. The daemon rejects unknown levels and requests above the maximum. Files attached to a chat are always available to its tools and sandboxed commands. Your home directory and its configuration (Git, GitHub CLI, SSH) are passed to sandboxed commands only at `user` or `system`. Your Git name and email are the exception: commits can use them at every level. Tools installed there, such as Node.js in `~/.local/bin`, are also available only at those levels.\n- `web` accepts `none`, `ask`, `ask-new-links`, or `open`. The stored value `ask-new-sites` is read as `ask-new-links`.\n- `usage` accepts `read-only`, `ask`, `ask-execution`, or `full`.\n- `backend` selects `internal` (default), `docker`, or `podman`. It selects the sandbox, not the Files/Web/Usage maximums.\n\nOn Linux, Files set to User or System lets GitHub CLI read its configuration. Credentials stored in the host keyring remain outside the sandbox, even if you attach the configuration file. If `gh` works in your terminal but gets HTTP 401 in Solomon, ask the agent to run the command on the host. Select **Usage → Ask for execution**, then approve the host command and any Web request to `api.github.com`. For proxy, DNS or Web errors, check the full `gh auth status` output before changing credentials.\n\nOn Windows, AppContainer uses a restricted PATH, so an installed `gh.exe` may only be available to host commands. Files access exposes configuration files, while the host credential store requires host execution. The same Usage approval applies, and managed Web access requires the `SolomonWFP` service.\n\nFiles, Web and Usage defaults and maximums live in the machine-wide policy. Without a trusted revision the daemon uses the compiled defaults and maximums (Files `workspace`, Web `ask` with maximum `ask-new-links`, Usage `ask-execution`). The composer can choose a level within that maximum for one turn. Shell and MCP calls retain their existing pre-execution checks on recognized paths to the protected configuration.\n\nThe installers and `make hot-install` try to install the signed `solomonh` asset from the current public release. They request administrator authorization only after verifying the download. If the release has no helper or authorization is declined, Solomon installation can finish and the existing permission policy stays in effect. The helper is installed at the following protected location:\n\n| Platform | Installed helper | Protected policy |\n| --- | --- | --- |\n| Linux | `/usr/local/libexec/solomon/solomonh` | `/etc/solomon-agent-permissions/policy.json` |\n| macOS | `/Library/PrivilegedHelperTools/org.solomon.solomonh` | `/private/var/db/solomon-agent-permissions/policy.json` |\n| Windows | `Program Files\\Solomon\\solomonh.exe` | `HKLM\\SOFTWARE\\SolomonAgentPermissions` |\n\nOn Linux and macOS the binary and parent directories must be root-owned and non-writable by groups and other users. On Windows the binary and its parent directories must use administrator-owned ACLs that permit writes only to Administrators, SYSTEM or TrustedInstaller. Keep the installation protected from ordinary user processes.\n\nFrom an interactive elevated terminal, run the installed helper with `permission files user` to change the maximum or `permission files workspace default` to change the default. Lowering the maximum also lowers the default if needed. The helper displays both values before asking for confirmation and requires the signed current release online before saving. An interrupted or rejected change keeps the previous revision.\n\nAll helper code lives under `cmd/solomonh/`: the entry point, the policy and its protected storage (`agentpermissions/`, which Solomon also reads), the protected installation and release verification (`install/`), the secrets vault (`vaultsvc/`), the service that runs it (`service/`) and the Windows filtering service (`wfp/`). `make hot-install` installs the signed helper of the current release. On Windows the same step registers the `SolomonWFP` service on the protected copy in `Program Files\\Solomon`, replacing older registrations or stray `solomonh wfp-service` processes, and repairs it when it is missing or stopped. On Linux with systemd or OpenRC and on macOS it installs and repairs the vault service (`solomonh.service`, `/etc/init.d/solomonh`, `org.solomon.solomonh`); on other Linux systems Solomon asks for the administrator password to start it, once per boot, unless the system runs `/usr/local/libexec/solomon/start-vault` as root at boot (on WSL: `command=` in the `[boot]` section of `/etc/wsl.conf`). There, `sudo <installed helper> uninstall` removes the service, the helper, the protected daemon copies and the permission policy; vaults stay in `~/.solomon/vault`. To test changes under `cmd/solomonh/`, run `make unsigned-hot-install` on Linux, macOS or Windows: it performs the same installation, but builds the helper from the current checkout and installs it with administrator authorization (it sets `SOLOMON_TEST_UNSIGNED_HELPER=1`, which also works directly). Only that installed build can use the protected, digest-bound test marker to skip online release verification. Installing a signed helper removes the marker, so the next plain `make hot-install` replaces the local helper with the release\'s; use `make unsigned-hot-install` for every installation while working on the helper. Both work from a Solomon terminal, and the test mode is not passed on to the restarted daemon. Rebuilds started from Settings, `/rebuild` or `solomon server rebuild` have no terminal for the password prompt and never install a local helper.\n\nA full release is not needed for a helper change: new signed revisions of the helper are published inside the current release (see [Helper revisions](../development/building-and-releases.md#helper-revisions)). Solomon accepts every signed revision of the current release and offers the newest one when the installed helper differs. An update of Solomon itself always includes an outdated helper. `helper_update` chooses how: `manual` (default) shows a download button with a small shield in the GUI and the update in the terminal welcome banner, installed with `/upgrade` or `solomon upgrade`. `automatic` downloads it in the background and immediately requests administrator authorization, with the system dialog in the GUI and with `sudo` at the next terminal startup. A dismissed automatic request is not repeated until the daemon restarts; the button remains available. Set it in **Settings → Advanced → solomonh updates** or with `/autoupdate helper on|off`. When the GitHub API rate limit is reached, every Solomon process (daemon, terminals, CLI) skips release checks until the reset time GitHub reports, stored in `~/.solomon/run/github-rate-limit`; set `GH_TOKEN` for a higher limit.\n\nSolomon Desktop uses the same helper from **Settings → Access → Permissions**, with a native confirmation followed by system elevation. Linux desktop elevation requires a system polkit agent and `pkexec`. The browser settings view can display the policy; use the installed helper from an elevated administrator terminal if desktop elevation is unavailable. The approval assumes the system requires real user authorization for elevation and does not grant passwordless elevation to agent processes.\n\n\n| Field | Role |\n| ----- | ---- |\n| `current.provider`, `current.model` | Default model for new GUI and terminal chats; ACP and `exec` keep theirs in `surfaces/acp.toml` and `surfaces/exec.toml` |\n| `image_model.provider`, `image_model.model` | Default image-generation model; when unset, uses the first available image model, preferring the chat provider |\n| `video_model.provider`, `video_model.model` | Default video-generation model; when unset, a generation request must specify one |\n| `SOLOMON_SPEECH_MODEL` (environment) | Path of another multilingual Whisper model in ggml `q5_1` format, such as `ggml-small-q5_1.bin`: more accurate and about three times slower than the default |\n| `model_modes.<provider>.<model>` | Saved `reasoning_effort` and `fast_mode` for each model, restored when switching models |\n| `providers.<name>` | Named provider blocks (`base_url`, `api_key`, `api_protocol`, …) |\n| `recent_models.<name>` | Recent model ids per provider |\n| `[gui.background]`, `[gui.chat]`, `[gui.models]`, `[gui.docs]` | GUI preferences grouped like the Settings page |\n| `[programming_languages.<id>]` | Language history and LSP preferences; see [Programming Languages](programming-languages.md) |\n| `user_name` | Shown / used in-session |\n| `subagent_timeout_minutes` | Subagent time budget in minutes (default `20`; settings range `1`–`180`) |\n| `subagent_max_depth` | Nested subagent depth limit (default `4`; settings range `1`–`32`) |\n| `[api_resilience]` | LLM HTTP retry, backoff, circuit breaker, timeouts (optional; defaults in code) |\n| `reasoning_effort` | Main chat reasoning profile (`none`, `minimal`, `low`, `medium`, `high`, `xhigh`/Extra high, or `max`); unset leaves the provider default |\n| `subagent_reasoning_effort` | Default reasoning profile for nested runs; tool calls may override it |\n| `log_level`, `max_response_tokens` | Log verbosity (default `info`) and output cap (unset: provider default); settings accept `1`–`1048576` tokens |\n| `show_thinking`, `show_usage_stats` | Reasoning preview (default `false`) / usage footer (default `true`) |\n| `show_file_changes` | File-change display (default `true`) |\n| `anonymize` | Use a neutral system prompt without Solomon product identity (default `false`) |\n| `[tools].legacy`, `[tools].legacy_force` | Legacy XML tool calling (global); see below |\n| `[tools].cursor_internal_tools` | **Deprecated** — always normalized to `false`; `/cursortools off` confirms; see [Cursor integration](#cursor-integration-tool-execution) |\n| `response_language` | Reply language; when empty, follows the system language (English if it cannot be detected) |\n| `compaction_threshold_tokens` | Auto compaction threshold; a new message compacts from 85% of it (default `131072`; values below `32768` use the default; settings maximum `1048576`) |\n| `skill_search_min_normalized_score` | BM25 minimum for skill search (default `0.05`; range `0`–`1`, `0` disables the cutoff) |\n| `sidebar_version` | Chat sidebar of the GUI and the prototype terminal: `v2` (default) is the inbox with a shared **Completed** section, `v1` the classic list. Same as **Settings → Chat → Inbox side panel** and `/sidebar v1\\|v2` in the prototype terminal |\n| `complete_chats_after_days` | Days without activity before a chat moves to **Completed** in the GUI sidebar (**Settings → Chat → Complete inactive chats**). Default `7`; `0` disables it. Pinned chats never move |\n| `sandbox.environment` | Names of extra environment variables that sandboxed commands can read, for example `["GH_TOKEN"]`. Agents can see their values. Locale, time zone, editor and toolchain directories are always passed (default empty) |\n| `tool_output.max_bytes`, `tool_output.max_lines` | Tool result truncation before LLM (defaults 65536 / 2048) |\n| `tool_output.compress` | Shorten long logs, searches and JSON lists for the model, and cut older outputs as the context grows (default `true`) |\n| `memory.capture` | Read completed chats and compactions into memories automatically (default `false`). Enable in **Memory** or **Settings → Chat → Automatic memories**. No model download required. |\n| `memory.model` | Background reading and review model: `provider/model` or `chat` (default: original chat model for reading, current model for review). Compaction uses the chat model. |\n| `memory.chats_per_hour` | Pace of the automatic reading (default `2`; range `1`–`60`). Also in the **Memory** page |\n| `memory.five_hour_limit`, `memory.weekly_limit` | Percentage of the provider quota above which the reading waits (defaults `60` and `80`; range `1`–`100`) |\n| `memory.search_by_meaning` | Find memories also when they use other words or another language (default `false`). Turning it on downloads a 310 MB model, which runs on this computer and uses about as much memory while searching. Also **Settings → Chat → Search memories by meaning** and `/memory meaning on` |\n| `web_search_engine` | Default engine for the **`webSearch`** tool and native `fetchWeb` backend selection (omit for `duckduckgo`) |\n| `research_max_rounds`, `research_max_urls_per_round`, `research_max_content_chars` | Deep-research limits; defaults `8`, `3`, and `15000` |\n| `[web_fetch]` | HTTP fetch headers, blocked domains, and redirect cap (optional) |\n| `[server].dev_mode`, `[server].dev_directory` | Default server development mode and GUI source directory; editable in Advanced, applied at the next server start/restart |\n| `server_port` | Stable TCP port for the local Solomon server (default `64000`; `SOLOMON_SERVER_PORT` overrides and is persisted). The server listens on all IPv4 interfaces; `SOLOMON_SERVER_HOST=127.0.0.1` keeps it on loopback |\n| `fast_mode` | Provider-specific fast mode for ChatGPT Sub, Claude Sub, Cursor Sub and Cursor API (default `true`; toggle with `/fast`) |\n| `install_layout` | Update package layout: `split` (default) or `standalone`, selected in Advanced settings |\n| `helper_update` | `manual` (default) or `automatic`: how new signed `solomonh` revisions are installed. Automatic still requires administrator authorization (toggle with `/autoupdate helper`). |\n| `update_channel` | `stable` (default) or `nightly`: which releases are offered as updates (**Settings → General → Update channel**, `solomon nightly on\\|off` or `/nightly on\\|off`). Selecting `nightly` installs the newest nightly; going back to `stable` keeps the installed build until a newer stable release |\n| `autoupdate` | Download newer releases of the channel in the background (**Settings → General → Auto update**, or `/autoupdate`). Default `false`. A development build is never replaced automatically by the daemon; one whose commit is ahead of the latest release is not reported as needing an update either |\n| `autoupgrade` | Also install the downloaded release and restart: at REPL startup, in the same terminal, or in the background once no chat or terminal is active (**Settings → General → Auto upgrade**, or `/autoupgrade`). Default `true`; it only applies while `autoupdate` is on. A release whose automatic installation fails is not tried again on its own |\n| `doc_search_min_normalized_score` | BM25 minimum for `/docs` and `docsRetrieval` (default `0.05`; range `0`–`1`) |\n| `doc_search_full_article_score` | Normalized score threshold for returning a full article on short queries (default `0.9`; range `0`–`1`) |\n| `[export].path` | Optional absolute directory for `/export` markdown files (default root `~/.solomon/exported/`) |\n| `[[roles.subagent]]` | Optional economical model pool for nested subagents (see below) |\n| `[prompt_templates]` | SHA256 per edited system prompt template (see below) |\n\n### GUI preferences\n\nThe `gui` section belongs to the graphical interface and follows its Settings\nsections. `[gui.background].keep_awake` prevents system sleep while the daemon runs (default `false`). The page lives at `/settings`; General, Chat, Models, Advanced, and Docs stay on that page.\nThe daemon reads and writes it through `GET /__solomon/gui-settings` and\n`PATCH /__solomon/gui-settings`; changes persist in this same file, including for the\nnative client. Settings writes preserve unrelated backend settings and do not contact providers.\n\nGeneral contains **User name** (`user_name`) followed by **Response language**\n(`response_language`). Advanced exposes `compaction_threshold_tokens`,\n`subagent_timeout_minutes`, `subagent_max_depth`, `log_level`, `research_timeout_seconds`, the three `research_max_*` limits,\n`tool_output.compress`, and `tool_output.max_bytes` / `tool_output.max_lines`. These settings remain in\ntheir existing runtime TOML locations; they are not duplicated under `gui`.\nGeneral and Advanced save valid edits automatically after a short typing pause\nor when leaving a field. Save failures retain the entered value and offer Retry.\nLog level changes take effect at the next application startup.\n\nAdvanced also contains **Dev server**, **Server port**, and **GUI source directory**.\nThe dev switch and source path are stored under `[server]`; the port remains at\nroot `server_port`. Configure a GUI directory containing `package.json` and `src`\nbefore enabling development mode. Source paths must be absolute or start with `~/`.\nThe repository root is also accepted and resolves to its `gui` directory. Windows\npaths copied with surrounding quotes are accepted and saved without the quotes.\nSaving these settings does not restart the running server. The next\n`solomon server start`, `solomon server run`, or `solomon server restart` applies\nthe saved mode. Explicit `start normal` or `start dev <gui-directory>` arguments\noverride the saved mode for that invocation. `SOLOMON_SERVER_PORT` still takes\nprecedence over the saved port.\n\nProvider quotas are available in Models settings and through the horizontal quota\nbars to the left of the notification bell in Home and chat. When ChatGPT or Claude\nreports available banked resets, **Use available reset** opens a confirmation before\nconsuming one. **Cancel** or Escape leaves the reset unused. After confirmation,\nSolomon refreshes the quota windows and available count; failed requests can be\nretried without consuming the same reset twice.\n\nBars with a known window (ChatGPT, Claude and Cursor) carry a tick at the usage an\neven pace would have reached by now. More than five points above it, the excess\nturns red with **Slow down**; more than five below, the gap turns green with\n**Go faster**. A full bar is red and reads **Out of usage**.\n\nClaude subscription usage comes from the official Agent SDK and the Claude CLI\nlogin, and is read at most once every twenty minutes. When Claude does not return\nit, Solomon keeps showing the last values and waits before asking again; this does\nnot affect chats. The SDK does not report banked resets, so Solomon reads those\nseparately, and the usage bars stay available when that check fails.\n\n```toml\nserver_port = 64000\n\n[server]\ndev_mode = true\ndev_directory = "/path/to/Solomon/gui"\n```\n\n\n```toml\n[gui.chat]\nauto_close_tool_calls = false\nstart_tool_calls_collapsed = false\nstart_reasoning_collapsed = false\nfloating_letters = false\nfloating_letters_density = "medium"\ncomposer_quota_bars = true\n\n[gui.models.hidden_models]\nOpenAI = ["model-hidden-from-selector"]\n\n[gui.docs]\n```\n\n`auto_close_tool_calls` collapses tool activity when the model\'s run ends.\n`start_tool_calls_collapsed` controls its initial state independently. Both default\nto `false`. The first load migrates existing chat preferences from browser storage\nonly if the corresponding config key is absent. After a successful save, the GUI\nremoves those browser keys and uses the config as the source of truth.\n\n`start_reasoning_collapsed` starts reasoning sections closed (default `false`).\n`floating_letters` enables the floating-text animation (default `false`);\n`floating_letters_density` accepts `low`, `medium` (default), `high`, or `max`.\n`composer_quota_bars` shows usage bars in the composer (default `true`).\n\nModel visibility is saved under `gui.models.hidden_models`. Old root-level\n`hidden_models` and `model-visibility.json` values are migration inputs until the\nfirst GUI write. Once `gui.models` exists, it takes precedence, including when no\nmodels are hidden. `gui.docs` reserves the documentation section; it currently has\nno editable preferences. Provider credentials and the active runtime model remain\nin their backend sections.\n\n### `[prompt_templates]` (system prompt templates)\n\nEditable copies of the embedded system prompts live under `~/.solomon/prompts/templates/` (`agent.tmpl`, `chat.tmpl`, `title.tmpl`, `summarize.tmpl`, `summarize_system.tmpl`, `images.tmpl`, `atmention.tmpl`). Solomon copies missing files from the binary on first run. Legacy `plan.tmpl` and `build.tmpl` are removed automatically on startup.\n\n| Situation | SHA compared against |\n|-----------|----------------------|\n| First edit (no entry in config) | SHA256 of the embedded default in the Solomon binary |\n| After you accept a prior edit | SHA256 stored under `[prompt_templates]` in this file |\n\nOn **interactive** REPL startup, if a file on disk differs from its `[prompt_templates]` SHA (tampering after a prior accept), Solomon prints `&lt;name&gt; template has been modified` and prompts as above. Drift from a newer binary is handled during `make install` (`solomon templates install`) before files are written.\n\n**Non-interactive** use (pipes, scripts, CI — stdin not a TTY): Solomon exits with an error listing modified templates and the absolute paths to `config.toml` and `prompts/templates/`. Fix by running `solomon` in a terminal to review changes, or update `[prompt_templates]` SHAs to match the files on disk.\n\nExample after accepting a custom `agent.tmpl`:\n\n```toml\n[prompt_templates]\nagent = "a1b2c3…"\n```\n\nArchitecture: [Startup and CLI](../architecture/startup-and-cli.md), [Plan vs build](../architecture/plan-vs-build.md). Data layout: [data-layout.md](data-layout.md).\n\n### `[export]` (chat markdown exports)\n\nOptional override for where `/export` writes markdown transcripts. When omitted, Solomon uses `~/.solomon/exported/`.\n\n| Key | Role |\n|-----|------|\n| `path` | Absolute directory; files land at `{path}/{YYYY-MM-DD}/{basename}.md` |\n\nExample:\n\n```toml\n[export]\npath = "/Users/me/solomon-exports"\n```\n\n`/export` reads this section but does not modify it. Behaviour (basename slug, duplicate suffixes, `/export last` guard, image appendix): [Usage and commands — `/export`](usage-and-commands.md#export-chat-transcript).\n\n### Subagent roles\n\nOptional pool of provider/model pairs for economical nested subagents (`[[roles.subagent]]` in TOML). The primary agent lists entries with the native `listSubAgents` tool, compares `description` and manually assigned `scores`, then passes the chosen `provider` and `model` to `subagent` via `roleProvider` and `roleModel`. Automatic benchmark score refresh and auto-fill are temporarily disabled. When both role fields are omitted, the subagent uses the **session** provider and model.\n\nConfigure one to five score characteristics in `[roles.table]`, then assign each score directly under `[roles.subagent.scores]`. Scores must be integers from `0` to `100`; a missing selected score is shown as unclassified and is never filled automatically. `/add subagent` guides both table setup and score entry.\n\nConfig load and save validate local structure: each row requires non-empty `provider` and `model`, a configured `[providers.<name>]`, valid manual scores, a score table, and a unique provider+model pair. Explicit role setup also checks the provider\'s live model list and requires network access and valid credentials. Routine config load and save do not contact providers.\n\n| Key | Role |\n|-----|------|\n| `provider` | Named provider from `[providers.<name>]` |\n| `model` | Model id on that provider |\n| `description` | Short hint for the primary agent when choosing from the pool |\n| `scores` | User-assigned `0`–`100` values keyed by a characteristic selected in `[roles.table]` |\n\nExample:\n\n```toml\n[roles.table]\ncharacteristics = ["reasoning", "cost", "speed"]\n\n[[roles.subagent]]\nprovider = "openrouter"\nmodel = "qwen-..."\ndescription = "Fast codebase exploration"\n\n[roles.subagent.scores]\nreasoning = 75\ncost = 90\nspeed = 85\n\n[[roles.subagent]]\nprovider = "groq"\nmodel = "llama-..."\ndescription = "Cheap single-file tasks"\n\n[roles.subagent.scores]\nreasoning = 65\ncost = 95\nspeed = 92\n```\n\nAgent tools: [Native tools — subagent roles](../architecture/native-tools.md#subagent-roles). Feature overview: [Subagent delegation](../features.md#subagent-delegation).\n\n### `[tools]` (legacy XML tool calling)\n\nOptional text-based tool protocol for models/backends without reliable native function calling. Persisted globally in `config.toml` (also toggled in-session with `/legacytools`).\n\n| Key | Role |\n|-----|------|\n| `legacy` | When `true`, the model **may** use legacy `<tool_calls>` XML in assistant text (native API tools remain available unless force is on). |\n| `legacy_force` | When `true`, native API tool_calls are disabled and the model **must** use legacy XML for tool invocations. Implies `legacy = true`. |\n\nExample:\n\n```toml\n[tools]\nlegacy = true\nlegacy_force = false\n```\n\nLegacy root keys `legacy_tools` / `legacy_tools_force` are still read once for migration, then rewritten under `[tools]` on save.\n\n| Combination | Effect |\n|-------------|--------|\n| both off | Native API tool_calls only |\n| `legacy = true`, `force` off | Native preferred; model may also use `<tool_calls>` XML |\n| `legacy_force = true` | Native API tools omitted from requests; model must use XML |\n\nOn-screen tool lines show intent on its own line, then `Tool: name …` (same for native and legacy). Syntax or JSON errors trigger an automatic retry turn with a correction message.\n\nWire format (assistant text):\n\n```xml\n<tool_calls>\n<tool name="stat">\n<intent>Inspect module metadata</intent>\n<args>{"path":"go.mod"}</args>\n</tool>\n</tool_calls>\n```\n\nRules: one `<tool_calls>` block per reply that invokes tools; optional prose before the block; no text after `</tool_calls>`; each `<args>` must be valid JSON matching the tool schema. Unknown tool names are rejected like malformed XML.\n\nArchitecture: [Agent turn pipeline](../architecture/agent-turn-pipeline.md#legacy-xml-tool-calling), [Native tools](../architecture/native-tools.md).\n\n### Cursor integration (tool execution)\n\nWhen the active provider is **Cursor API**, Solomon starts a local OpenAI-compatible **sidecar** and keeps **all tool execution in Go** on your project root.\n\n### Cursor Sub (subscription)\n\nChoose **`/connect` → Cursor Sub** to sign in to a Cursor subscription in your browser. Solomon stores the subscription session in its own `config.toml`, discovers the models available to that account, and sends requests directly to Cursor\'s subscription Agent endpoint. It does not need the Cursor desktop app, Cursor CLI, Node.js, or the optional Cursor API sidecar.\n\nCursor Sub uses the same Solomon turn loop as the other providers: streamed text and reasoning, model-specific fast/reasoning settings, images, native Solomon tool calls and their results, conversation history, and token usage. Tools run in Solomon, with the same project permissions and confirmation rules as for other providers. The available model list depends on the signed-in subscription.\n\nIf authentication expires or model requests return an authentication error, run **`/connect` → Cursor Sub** again to refresh the browser sign-in. Cursor Sub credentials are separate from credentials in a local Cursor installation.\n\nFor implementation details and test commands, see [Cursor Sub direct endpoint](../architecture/llm-layer.md#cursor-sub-direct-agent-connection).\n\n| Key | Effective value | Role |\n|-----|-----------------|------|\n| `cursor_internal_tools` | **`false` always** | Deprecated. Cursor built-in tools (Read, Shell, …) are blocked; Composer uses registered Solomon tools (`orchestrate`, `searchTools`, `searchSkill`, `loadSkill`, …). Config load/save forces `false`; `/cursortools on` is rejected. |\n\nExample (recommended — omit the key or set explicitly):\n\n```toml\n[tools]\ncursor_internal_tools = false\n```\n\n**Setup:** `/connect` → Cursor API (requires Node.js). **Status:** `/integrations` (URL, health, install path). **Fast mode:** `/fast` when the provider supports it. **Confirm native-tools policy:** `/cursortools off` (listed in `/help` only after Cursor API is configured).\n\nSidecar env (set by Solomon at start): `CURSOR_API_PROXY_OBS=1` (structured proxy JSON in `~/.solomon/logs/cursor-sidecar.log`). `CURSOR_API_ALLOW_INTERNAL_TOOLS` is never set.\n\nArchitecture (fail-closed layers, HTTP API, tool bridge, debug): **[Cursor integration](../architecture/cursor-integration.md)**.\n\nImplementation paths: [`integrations/cursor/`](../../integrations/cursor/), [`internal/integrations/cursor/`](../../internal/integrations/cursor/).\n\nYou can edit the file directly, use first-run or `/onboard` (OpenAI or Anthropic Compatible API), or manage providers and models in the REPL with `/connect` and `/models`.\n\n### LLM providers\n\n| Setup | `api_protocol` | Notes |\n|-------|----------------|--------|\n| `/onboard` or `/connect` → OpenAI Compatible API | `openai` (default) | Any OpenAI Chat Completions-compatible `base_url` |\n| `/onboard` or `/connect` → Anthropic Compatible API | `anthropic` | Messages API (`POST …/v1/messages`); models loaded from the provider API |\n| `/connect` → ChatGPT Sub | `openai` | OAuth; Codex middleware |\n| `/connect` → Claude Sub | `anthropic` | Official Claude CLI login; chats run through the Claude Agent SDK |\n| `/connect` → Cursor Sub | `openai` | Browser sign-in; direct subscription Agent endpoint, no Cursor app or CLI dependency |\n| `/connect` → Cursor API | `openai` | Optional sidecar; see [Cursor integration](#cursor-integration-tool-execution) |\n\nClaude Sub uses the login of the official Claude CLI. If you are already signed in with a subscription, `/connect` uses that login; otherwise it starts the CLI\'s own sign-in. An installed `claude` command is preferred; without one, Solomon uses the CLI bundled with the Agent SDK. Chats need Node.js 22.18 or newer. The CLI keeps and refreshes its own credentials. See [LLM layer](../architecture/llm-layer.md#claude-sub-and-the-anthropic-sdk).\n\nProvider block fields: `base_url`, `api_key`, optional `api_protocol` (`openai` | `anthropic`). Anthropic official base: `https://api.anthropic.com` (normalized on save).\n\nFor ChatGPT Sub, Solomon automatically reads the stable `latest` version of\n`@openai/codex` from the npm registry and uses it in its Codex requests. This does\nnot require npm or install any package. The version is cached for six hours in\n`codex-client-version.json` under `SOLOMON_HOME` (normally `~/.solomon`). Refreshing\nmodels in Settings also refreshes this version. If the registry is unavailable\nor takes longer than three seconds, Solomon keeps the cached version, or uses\nits built-in fallback if no version has been saved yet.\n\nModel visibility switches in Settings save in the background to\n`gui.models.hidden_models` in `config.toml`, using the migration described above.\nRefreshing the catalog, selecting a model, or refreshing authentication cannot\noverwrite them. The switches remain usable while saving; a failed save is shown as an error.\n\n### REPL slash commands and config fields\n\nMany slash commands write back to `config.toml` on save:\n\n| Slash command | Config field | Notes |\n|---------------|--------------|-------|\n| `/name` | `user_name` | `/name clear` removes |\n| `/language` | `response_language` | `/language clear` resets to the system language; custom rules and instruction files may stay in another language — see [Project instructions](project-instructions.md) |\n| `/reasoning` | `reasoning_effort` | Main chat default |\n| `/reasoning subagent [level\\|reset]` | `subagent_reasoning_effort` | Show or save the subagent default, or reset it to the built-in default (`none`); a per-run `reasoningEffort` takes precedence |\n| `/thinking` | `show_thinking` | Streamed reasoning preview |\n| `/stats` | `show_usage_stats` | Token line after assistant turns |\n| `/max_response` | `max_response_tokens` | Assistant output cap |\n| `/timeout` | `subagent_timeout_minutes` | Range 1–180 |\n| `/log` | `log_level` | `error`, `warning`, `info`, `debug`, `result` |\n| `/threshold` | `compaction_threshold_tokens` | Auto `/summarize` when prompt tokens reach the limit, or 85% of it on a new message |\n| `/legacytools` | `[tools].legacy`, `[tools].legacy_force` | Global, not per session |\n| `/cursortools` | Deprecated Cursor native tools flag — always off; `/cursortools off` confirms (Cursor API configured) |\n| `/fast` | `fast_mode` | Only when the active provider supports fast mode |\n| `/autoupdate` | `autoupdate` | Download newer releases in the background |\n| `/autoupgrade` | `autoupgrade` | Install downloaded releases without asking |\n| `/nightly` | `update_channel` | Follow nightly or stable releases |\n| `/autoupdate helper` | `helper_update` | Install new `solomonh` revisions automatically (`automatic`) or on request (`manual`) |\n\nCommands such as `/configbackup`, `/update`, `/upgrade`, and `/version` do not add new config keys; `/onboard` overwrites wizard-managed provider fields.\n\n### `[api_resilience]` (optional)\n\nOverrides defaults from [`EffectiveAPIResilience`](../../internal/config/api_resilience.go). Omitted keys keep built-in defaults.\n\n| Key | Default | Role |\n|-----|---------|------|\n| `max_retries` | `6` | Maximum attempts per request (clamped to 10). When omitted, failures that take long (timeouts, silence, empty answers) and local servers that do not answer stop after 3 |\n| `base_delay_ms` | `1000` | Initial backoff before retry |\n| `max_delay_ms` | `30000` | Cap on wait between retries |\n| `jitter` | `true` | Randomize delay up to half the computed wait |\n| `connect_timeout_sec` | `30` | TCP connect and response-header timeout (cap `300`) |\n| `read_timeout_sec` | `0` (off) | Whole-request timeout for non-stream calls only (cap `3600`) |\n| `circuit_open_sec` | `60` | After exhausting retries, block the host for this duration (cap `600`) |\n| `stream_idle_timeout_sec` | `300` | Longest silence allowed while an answer is arriving (cap `3600`, negative = off). When omitted, it is 30 minutes for models on this computer or the local network |\n| `offline_wait_sec` | `300` | How long a turn waits for the internet to return before failing (cap `3600`, negative = off) |\n\nExample:\n\n```toml\n[api_resilience]\nmax_retries = 6\nbase_delay_ms = 1000\ncircuit_open_sec = 60\n```\n\n## Logs\n\nDirectory: `~/.solomon/logs`. Seven-day retention; file-only logging by default ([`cmd/solomon/main.go`](../../cmd/solomon/main.go)).\n\n## Web search (`webSearch`)\n\nThe **`webSearch`** tool uses **`web_search_engine`** from `config.toml`. If empty or omitted, **`duckduckgo`** remains the compatibility default during the migration. Set it to **`internal`** to use the Exa/Parallel router with the native CloakBrowser fallback; `fetchWeb` uses the corresponding MCP fetch adapters and native fallback. Per-call **`engine`** and **`extras`** override merged config ([`MergeWebSearchExtras`](../../internal/agent/tools/web_search.go)).\n\nObscura is an optional backend. Solomon installers and upgrades never download\nit. If you install the `obscura` executable on Solomon\'s `PATH`, Solomon starts\nit on demand with an authenticated loopback CDP endpoint. It prefers Obscura\nfor browser tools and the native web fallback, including chats that enforce\nthe web policy. Those chats start the executable inside the browser network\nnamespace. A separate `SOLOMON_OBSCURA_CDP_URL` is ignored there, because that\nserver is outside the namespace. If Obscura is absent, fails to initialize,\nor cannot intercept requests under the Web policy, Solomon uses CloakBrowser.\nExisting pages stay on the backend that created them.\n\nTo use a separately managed Obscura instance, set\n`SOLOMON_OBSCURA_CDP_URL=ws://127.0.0.1:9222/devtools/browser` in the Solomon\nprocess environment. If the server uses `OBSCURA_CDP_TOKEN`, provide the same\nvariable to Solomon. This endpoint takes precedence over the executable on\n`PATH`. The bridge uses the existing `playwright-core` installation. The virtual\nWebAuthn tool returns a planned status\non Obscura until an official release supports virtual authenticators. The heap snapshot tools return a planned status\non Obscura until an official release can export V8 heap snapshots. Obscura performance tools collect per-tab measurements on demand\nand report navigation, network events, User Timing and `EventLoopDelay`.\nEvent loop samples measure timer drift in the main document after any requested\nreload. Scheduling and work in other tabs can affect the samples. Native trace insights\n(`LongTasks`, `LayoutWork`, `ScriptWork`) and `ignoreCache` are unavailable. With Obscura, `get_css_styles` returns\ncomputed and inline styles, plus candidate rules from accessible stylesheets.\nThe result reports limitations and prompts the agent to investigate thoroughly\nwhen the task depends on which rule won the cascade. On Obscura v0.2.7, drag\nuses mouse movements and supports page handlers for those events. JavaScript\n`alert`, `confirm` and `prompt` are not surfaced as dialogs, so the dialog tool\nreports planned support when no native dialog is pending. Alert messages\nappear in `list_console_messages` while the page script continues immediately.\n\nFor `upload_file` on a separately managed instance, use a dedicated Obscura\nserver bound to loopback with\n`OBSCURA_CDP_TOKEN` and `--allow-file-access`. Obscura uses that flag for both\nCDP file uploads and `file://` navigation. Solomon validates upload paths\nagainst the workspace as usual and opens an upload CDP session only when the\ntool is called.\n\n| `web_search_engine` | Required `config.toml` | Notes |\n|--------------------|-------------------------|--------|\n| **`duckduckgo`** (default) | None | HTML results; no API key. |\n| **`internal`** | Internal Exa/Parallel MCP entries; official CloakBrowser installed by the standard installer | Alternates Exa and Parallel, retries the other backend on failure, and uses native CloakBrowser as the final fallback. Parallel search uses an atomic objective plus unquoted keyword queries of 3-6 words, and `site:` only with a bare domain. Parallel fetch is for a known URL, with an objective of at most 200 characters. No provider key is embedded in Solomon. |\n| **`searxng`** | **`web_search_base_url`** | Your SearxNG instance only; no public pool. Per-call **`extras.baseURL`** overrides. |\n| **`googlepse`** | **`web_search_api_key`** + **`web_search_cx`** | [Programmable Search Engine](https://developers.google.com/custom-search/v1/overview). **`maxResults`** capped at **10**. |\n| **`brave`** | **`web_search_api_key`** | Brave subscription token. Optional **`extras.apiKey`** per call. |\n| **`bing`** | **`web_search_api_key`** | Bing Web Search. Optional **`extras.endpoint`** on the tool call only (default in [`bing.go`](../../internal/search/bing.go)); no TOML mapping for endpoint. |\n\nExample snippets:\n\n```toml\nweb_search_engine = "duckduckgo"\n\nweb_search_engine = "internal"\n\nweb_search_engine = "searxng"\nweb_search_base_url = "https://search.example.net"\n\nweb_search_engine = "googlepse"\nweb_search_api_key = "YOUR_API_KEY"\nweb_search_cx = "YOUR_SEARCH_ENGINE_ID"\n\nweb_search_engine = "brave"\nweb_search_api_key = "YOUR_BRAVE_SUBSCRIPTION_TOKEN"\n\nweb_search_engine = "bing"\nweb_search_api_key = "YOUR_SUBSCRIPTION_KEY"\n```\n\n## Deep research\n\nThe `deepResearch` tool starts a background project-scoped investigation. The\njob combines iterative searches, URL extraction, LLM synthesis, and a final\nHTML report. `researchStatus` reads progress by job id. In the REPL, the same\njobs are managed with `/research`; see [Usage — `/research`](usage-and-commands.md#research).\n\n| Key | Default | Role |\n|-----|---------|------|\n| `research_max_rounds` | `8` | Maximum search/synthesis rounds |\n| `research_max_urls_per_round` | `3` | Maximum new URLs read per round; the first discovery round reads twice as many |\n| `research_max_content_chars` | `15000` | Maximum extracted Markdown sent to the LLM per URL |\n| `research_timeout_seconds` | `0` | Overall research time budget in seconds; `0` uses `subagent_timeout_minutes × 60` (normally `1200`). Settings range `0`–`10800` |\n| `subagent_timeout_minutes` | `20` | Research time budget fallback, in minutes |\n\nExample:\n\n```toml\nweb_search_engine = "internal"\nresearch_max_rounds = 8\nresearch_max_urls_per_round = 3\nresearch_max_content_chars = 15000\n```\n\nResearch requires a persisted project session and cannot be started from\n`solomon temp exec` or `/temp`. The internal web backend is configured through\nthe host-managed Exa/Parallel entries in `mcp.json`; no API key is placed in a\nSolomon build. The standard installer also provisions the native CloakBrowser\nfallback. Architecture and persistence details: [Deep research](../architecture/research.md).\n\n## Web fetch (`fetchWeb`)\n\nThe optional `[web_fetch]` table controls the legacy HTTP fetcher. When\n`web_search_engine = "internal"`, Exa/Parallel MCP fetch adapters and the\nnative CloakBrowser fallback are selected instead, while these settings still\ndescribe the HTTP compatibility path.\n\n| Key | Default | Role |\n|-----|---------|------|\n| `user_agent` | HTTP client default | Request `User-Agent` header |\n| `accept_language` | `en-US,en;q=0.9` | Request `Accept-Language` header |\n| `blocked_domains` | `[]` | Lowercase domains that are refused before the request |\n| `max_redirects` | `10` (cap `30`) | Maximum redirects followed by the legacy fetcher |\n\nExample:\n\n```toml\n[web_fetch]\nuser_agent = "Solomon/2026"\naccept_language = "en-US,en;q=0.9"\nblocked_domains = ["example.invalid"]\nmax_redirects = 10\n```\n\n## MCP configuration file\n\nPath: `~/.solomon/mcp.json`, or the file in `SOLOMON_MCP_CONFIG`. If missing, Solomon starts without MCP servers.\n\nWith the secrets vault, credentials written in `env`, `headers` or `oauth.clientSecret` move to the vault and are replaced by a reference such as `${vault:mcp.github.GITHUB_TOKEN}`, resolved automatically. To change one, write the new value over the reference. Removing the entry or the server also deletes its secret from the vault; use `"disabled": true` to keep it. Renaming the server or variable renames the reference. A secret is only sent to the server it was entered for: after changing a server\'s `url`, or a provider\'s `base_url` in `config.toml`, enter the secret again. Do not synchronize `config.toml` or `mcp.json` between computers: the secrets stay in the vault of one of them. Move them with `solomon vault export` and `import`. The file in `SOLOMON_MCP_CONFIG` is handled the same way, with separate keys.\n\nIn **agent** mode, connected MCP tools are deferred through `orchestrate`. Use `searchTools` to discover their descriptions and arguments, then call them as `sdk.mcp.<tool>(intent, args)`. The arguments are a Go struct checked at compile time when the schema of the tool allows it, otherwise a `map[string]any`; MCP resources and prompts remain host-managed through the MCP manager.\n\nFull schema, JSON example, and runtime behavior: [MCP integration](../architecture/mcp-integration.md).\n\n## See also\n\n- [Usage and commands](usage-and-commands.md)\n- [Data layout](data-layout.md)\n- [Startup and CLI](../architecture/startup-and-cli.md) — first-run wizard\n\n### Settings tool\n\nThe native `settings` tool is available in agent and chat modes. Ask Solomon to\nread settings or change a supported preference without editing `config.toml`.\n`action: "read"` returns persisted values and an explicit catalog of supported\nkeys, types, ranges and enum values. A null value means the default is in use.\n\nTo change one setting, use `action: "update"`, `key`, `value`, and `expected`\n(the value returned by the last read), together with the required `intent`.\nThe tool rejects unknown arguments, unsupported keys, incorrect types, invalid\nranges and stale expected values before writing. It reloads under the config\nlock and saves atomically, preserving unrelated settings. Successful updates\nrecord the setting name, before/after values and tool correlation in the\napplication log; the normal tool log also records calls and failures.\n\nSupported preferences include response language, user name, reasoning effort,\nfast mode, thinking/usage display, anonymization, automatic updates, subagent\ntimeout, response/compaction token limits and research limits. Providers,\ncredentials and advanced configuration are deliberately excluded.\n\nServer startup settings (`server_port`, `server.dev_mode`, `server.dev_directory`)\nare also supported, but require a daemon restart; the result reports `restart_required`.\nGUI chat preferences persist immediately. Other successful changes automatically reload the supported preferences in the active\nsession, including the compaction threshold and the Cursor backend configuration.\nThe next model request uses the new values; requests and background jobs already\nin progress retain their previous configuration. These live preferences need no restart.\nProvider, model and service configuration remain unchanged by this reload.\nIf live reload fails after persistence, the tool explicitly reports\n`persisted: true`, `applied: false` and an error instead of claiming success.\nThe tool validates changes but cannot guarantee that a model chooses the right\npreference; it should be used only for changes requested by the user.\n'})))()}var s;function c(){return(c=e((()=>{s=`# Data layout

Solomon stores user data outside the repository under \`~/.solomon\`. Set \`SOLOMON_HOME\` to use another data root. Project-scoped data is keyed by the canonical working directory and grouped under a stable project id ([\`project.Resolve\`](../../internal/project/project.go)).

\`\`\`mermaid
flowchart LR
  home["~/.solomon/<br/><small>Solomon user data root</small>"]

  dataDB["data.db<br/><small>projects, chats, subagents,<br/>research records, ACP sessions,<br/>global instruction backup</small>"]
  memoryDB["memory.db<br/><small>memories from earlier chats,<br/>reading progress, search vectors</small>"]
  logDB["logs.db<br/><small>application and process logs</small>"]
  config["config.toml<br/><small>providers, model, user name,<br/>reasoning, language, logging,<br/>token caps, compaction,<br/>[tools] legacy XML</small>"]
  mcpConfig["mcp.json<br/><small>optional MCP servers</small>"]
  cloakDir["cloakbrowser/<br/><small>official npm wrapper + browser cache</small>"]
  speechDir["speech/<br/><small>downloaded speech model</small>"]
  embeddingDir["embedding/<br/><small>downloaded model for the memory<br/>search by meaning</small>"]
  vmsDir["vms/<br/><small>QEMU virtual machines and their disks</small>"]
  webUsage["websearch-usage.json<br/><small>monthly Exa/Parallel balance</small>"]
  projectMap["projectsId.json<br/><small>legacy project-map import</small>"]
  logs["logs/<br/><small>support files and legacy logs</small>"]
  exported["exported/<br/><small>/export markdown by date</small>"]
  exportFile["YYYY-MM-DD/*.md"]
  globalSkillsDir["skills/<br/><small>global skill files</small>"]
  globalAgents["AGENTS.md<br/><small>global agent instructions</small>"]
  globalRules["rules/<br/><small>rule_NN.txt custom rules</small>"]
  promptTemplates["prompts/templates/<br/><small>*.tmpl system prompts</small>"]
  subagents["subagents/<br/><small>legacy transcripts + active registry</small>"]
  scheduledSubagent["<subchat-id>.json (legacy)"]
  activeSubagents["activeSubagents.json"]
  skillsRegistry["skills.json<br/><small>global + per-project registry</small>"]

  projects["projects/<br/><small>per-project partitions</small>"]
  projectNode["&lt;project-id&gt;/"]
  chats["chats/<br/><small>media and legacy session JSON</small>"]
  chatFile["*.json (legacy)"]
  research["research/<br/><small>deep research HTML reports</small>"]
  researchJob["&lt;slug&gt;.json (legacy)"]
  researchReport["&lt;slug&gt;.html"]
  subchats["subchats/"]
  subchatFile["*.json (legacy)"]
  plans["plans/<br/><small>plan markdown</small>"]
  planFile["*.md"]
  temp["temp/<br/><small>tool output spill</small>"]
  projectSkills["skills/"]
  projectRules["rules/<br/><small>project rule_NN.txt</small>"]

  repoAgents["&lt;workspace&gt;/AGENTS.md<br/><small>repo instructions (optional)</small>"]
  repoSubAgents["&lt;workspace&gt;/.../AGENTS.md<br/><small>subdir instructions (on activation)</small>"]

  workspaceRoot["&lt;workspace&gt;/.solomon/"]
  workspaceSkills["skills/"]
  localMirror["skills.json"]
  localFiles["..."]

  home --> dataDB
  home --> memoryDB
  home --> logDB
  home --> config
  home --> mcpConfig
  home --> cloakDir
  home --> speechDir
  home --> embeddingDir
  home --> vmsDir
  home --> webUsage
  home --> projectMap
  home --> logs
  home --> exported
  exported --> exportFile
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
  class home,logs,exported,cloakDir,speechDir,embeddingDir,vmsDir,globalSkillsDir,globalRules,promptTemplates,subagents,projects,projectNode,chats,research,subchats,plans,temp,projectSkills,projectRules,workspaceRoot,workspaceSkills folder
  class dataDB,memoryDB,logDB,config,mcpConfig,webUsage,projectMap,skillsRegistry,chatFile,researchJob,researchReport,subchatFile,scheduledSubagent,activeSubagents,planFile,exportFile,localMirror,localFiles,globalAgents,repoAgents,repoSubAgents file
\`\`\`

## Session files

Chat sessions are stored in \`~/.solomon/data.db\`, keyed by project and chat id. Records hold session id, title, timestamps, messages, tool calls, checkpoint fields, token usage, image references, and \`activated_instruction_dirs\` (subdirectory instruction paths active for that chat). Old \`projects/<project-id>/chats/*.json\` files are imported when read; new saves go to the database. Legacy tool settings are **not** stored per session — they live in global \`config.toml\` under \`[tools]\`. Old session JSON may still contain a deprecated \`legacy_tools\` field; it is ignored on load. See [Sessions and storage](../architecture/sessions-and-storage.md).

## Deep research files

Deep research records live in \`data.db\`, keyed by project id and slug. They contain status, phase, checkpoints, findings, URL-attempt metadata, provider statistics, and (when available) the HTML path. Completed jobs write \`projects/<project-id>/research/<slug>.html\`. Old \`<slug>.json\` records are imported when read. The terminal and GUI use the same store; there is no separate GUI copy. See [Deep research](../architecture/research.md).

The internal Exa/Parallel router stores its cross-process monthly scheduler
state in \`~/.solomon/websearch-usage.json\` with mode \`0600\`; a sibling lock
file coordinates concurrent Solomon processes. Counts reset automatically at
the next UTC month.

## Local server runtime

The detached local server writes lifecycle state to \`~/.solomon/run/server/state.json\` and its stdout/stderr log to \`~/.solomon/logs/server/server.log\`. The state file contains process metadata (including the dev-mode Vite process-group leader PID) and the server URLs advertised for loopback, local-network and Tailscale interfaces; it contains no configuration or user content and is removed after a graceful \`solomon server stop\`. See [Local server](../architecture/server.md).

## Subagent files

Widgets created by the agent live under \`projects/<project-id>/chats/<chat-id>/widgets/\`: \`widgets.json\` holds their metadata and \`files/\` holds copies of their media named by SHA-256. They are moved when a new chat gets its final id and deleted with the chat. See [Widgets](../architecture/sessions-and-storage.md#widgets).

Images and videos the agent generates, and images it crops, live in \`projects/<project-id>/chats/<chat-id>/media/\` and follow the chat in the same way, so ask the agent to export the ones you want to keep as files. By default they go to the project folder; other places need Files access \`user\` (home directory) or \`system\` (anywhere). See [Chat media](../architecture/sessions-and-storage.md#chat-media).

Project and scheduled subagent transcripts live in \`data.db\`. They contain nested messages and lifecycle metadata such as title, parent linkage, status, selected role, and reasoning effort. Old \`projects/<project-id>/chats/subchats/<subchat-id>.json\` and \`~/.solomon/subagents/<subchat-id>.json\` files remain migration inputs. \`~/.solomon/subagents/activeSubagents.json\` is a small active-run registry used for background cancellation and startup reconciliation; it does not contain the transcript. See [Subagent persistence and lifecycle](../architecture/sessions-and-storage.md#subagent-persistence-and-lifecycle).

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

When a tool result exceeds \`[tool_output]\` limits (defaults in config), Solomon writes the full payload under \`projects/<project-id>/temp/\` and returns a \`---TRUNCATED---\` block with \`full output at <path>\` in the tool result. Files in \`temp/\` survive restarts, belong to the chat that produced them, and are deleted only with that chat. The originals of [compressed results](../features.md#tool-output-compression) are kept here too; JSON is indented so it can be read by line range. See [Agent turn pipeline](../architecture/agent-turn-pipeline.md#tool-output-limits).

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
`})))()}var l;function u(){return(u=e((()=>{l=`# Visual media artifacts in terminal output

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

The interactive terminal interface recognizes the following. \`solomon exec\` prints
only text and tool calls, without previews.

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

## Widgets

When an assistant reply contains a widget block (a fenced block with language
\`widget\` and a widget ID, created by \`createWidget\` or by a visual tool such as \`createChart\`), the terminal
replaces the block, as soon as it closes during streaming, with the widget
header (title, item count, creation date) and a strip of square thumbnails that
fits the terminal width. When there are more items than slots, the last slot
shows \`+N\`. Replays from \`/resume\`, checkpoints and \`/regenerate\` render widgets
the same way. A widget whose stored files changed, or an unknown ID, prints a
warning line instead.

HTML widgets (charts, forms, mockups, calculators, step-by-step explanations,
before-and-after comparisons and other small interactive pages) run inside the reply in the
web GUI and desktop app, with a button to expand them. Choosing something in one
can fill the message box, which you review and send. A page marked **Live data**
reads only the addresses it declares, and the web permissions of the chat apply:
an approval request shows why the page needs each one. The terminal prints the
path of the page to open in a browser.

Video widgets play inside the reply in the web GUI and desktop app. The terminal
prints the path of each video to open in a player.

\`/widget <id> [n]\` opens a fullscreen carousel of an image gallery, starting at item \`n\` (default
1): \`←\`/\`→\` (or \`h\`/\`l\`) browse, \`q\`, \`Esc\` or \`Enter\` close and restore the
screen. Without a terminal, or with previews off, the block stays plain text.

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
rendered. Images beyond the limits of a tool result are not saved.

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

The daemon starts the terminal interface, so set these variables in the daemon's
environment. It always sets \`TERM=xterm-256color\` and
\`COLORTERM=truecolor\`.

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

Inputs are limited to 32 MiB and 32 MiPixels (33,554,432). Automatic path-based artifact capture
is bounded to eight previews and a combined 32 MiB of snapshot bytes per collection.
Native MCP image blocks use the same limits per tool result; explicit vision reads
retain their existing attachment behavior.
\`readFile\` retains its existing 5 MiB input limit. Output is bounded to 240 columns
and 160 rows; automatic previews fit the terminal up to 120 columns and 40 rows.
Preview failures leave the original path available and do not fail the turn.
`})))()}var d;function f(){return(f=e((()=>{d=`# Installation and PATH

How to install Solomon and ensure \`solomon\` is on your shell \`PATH\`.

## Requirements

- [Go](https://go.dev/) **1.27.3+** ([\`go.mod\`](../../go.mod))
- Node.js **22+** and npm for the native CloakBrowser fallback (the standard installer ensures them)
- Network access for \`go install\` or the install script
- Desktop runtime: WebView2 on Windows; GTK3 and WebKit2GTK 4.1 on Linux.
  macOS uses the system WebKit runtime. The Linux installers automatically install
  missing desktop libraries and Bubblewrap on Ubuntu/Debian (including Mint and Pop!_OS),
  Fedora, Arch/Manjaro, openSUSE and Alpine, provided the enabled repositories offer
  WebKitGTK 4.1. Source builds also install the development packages. Installing
  system packages may require \`sudo\` or \`doas\` authorization. Manual \`go install\` does
  not install desktop libraries.

The standard installer also installs the official CloakBrowser npm wrapper and
its public browser build under \`~/.solomon/cloakbrowser\` (roughly a few hundred
megabytes), adds the no-key Exa and Parallel internal entries to
\`~/.solomon/mcp.json\`, and defaults \`web_search_engine\` to \`internal\`. It also
persists the stable server port in \`config.toml\`, taking
\`SOLOMON_SERVER_PORT\` (or, on macOS and Linux, a \`.env\` value in the current
directory) when provided, then the port already configured, then \`64000\`. No API key is
required. A manual \`go install\` only installs
Solomon; run the following separately if you want the \`internal\` web backend:

\`\`\`bash
mkdir -p "$HOME/.solomon/cloakbrowser"
cd "$HOME/.solomon/cloakbrowser"
npm install --ignore-scripts --no-audit --no-fund cloakbrowser@0.6.5 playwright-core
CLOAKBROWSER_CACHE_DIR="$PWD/cache" npx --no-install cloakbrowser install
\`\`\`

On Alpine and other musl systems install \`bash\` and \`curl\` first
(\`apk add bash curl\`), and use the installer as root or with \`sudo\` or \`doas\`
configured for your user. The installer adds the desktop libraries with \`apk\`,
the release has a desktop app built for musl, and the CloakBrowser wrapper
drives the Chromium of the system, because the CloakBrowser build needs glibc.

## Install script (recommended)

Installs Go **1.27.3+** and Node.js **22+** if needed, ensures \`make\` is available, configures your shell \`PATH\`, installs Solomon, and provisions the official CloakBrowser fallback.

On macOS, missing Node.js/npm and \`make\` are installed through Homebrew. On Apple Silicon, the installer starts by detecting Homebrew, or runs its official installer if missing, even when the other dependencies are already available. On Intel Macs it does this only when Node.js/npm or \`make\` is missing. Homebrew may require administrator credentials and Xcode Command Line Tools; if its setup fails, resolve the reported error and rerun the Solomon installer. The installed Node runtime is added to the current and future shell PATH without forcing links or using MacPorts.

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

In a terminal, installers show a checklist with the duration of each step and a
progress bar for the Go and Solomon downloads. When a step fails, the last lines
of its output appear below it; on Linux and macOS the complete output stays in
the log file named there. Without a terminal or with \`CI\` set, installers print
each stage and all output instead.

On failure, installers report the
stage, operation, command/location, original error or exit code, and suggested
next checks. The original errors of external tools stay visible: for example,
a download timeout, an HTTP error, a checksum mismatch and a permission error
are reported separately. Include the failed step and its output when reporting an
installation problem.

Reload the terminal, then run \`solomon version\`.

All installation methods produce the same CLI and native desktop application.
The first normal CLI launch (including \`solomon init\` or \`solomon desktop\`, but
not \`solomon version\`) downloads the desktop asset for the CLI's release and CPU,
checks its checksum, and registers it with the OS. Standard installers perform
this step automatically through \`solomon init\`; \`go install\` users need only
run Solomon normally. No separate GUI installation command is required.

The standard installers finish by trying to install the signed \`solomonh\` helper
for Agent Permissions, which requires administrator authorization. If this step
fails, Solomon stays installed and Agent Permissions are unchanged.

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
then verifies the replacement and reopens native clients. On Windows, if the
development server uses this checkout and its npm dependencies are not ready, it
stops the server first. The handoff waits up to 30 minutes for running chats to finish;
\`make hot-install NOW=1\` skips the wait. It preserves the prior
server mode and port on all platforms, or uses development mode for a first
installation. Failed deployment restores the previous installation. To run only that
dependency check, use \`make gui-deps\`.

Use \`solomon upgrade\` to update an active release installation. Standalone release
installers require Solomon to be closed; they do not replace files underneath
active clients. Downloads require a matching release checksum.

Updates from the app, \`solomon upgrade\`, \`/upgrade\`, and automatic updates use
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

**bash** — add to \`~/.bashrc\` (\`~/.bash_profile\` on macOS):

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
[Environment]::SetEnvironmentVariable("Path", [Environment]::GetEnvironmentVariable("Path", "User") + ";$(go env GOPATH)\\bin", "User")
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
`})))()}var p;function m(){return(m=e((()=>{p=`# Interfaccia e terminale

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
| Aggiornare l'helper \`solomonh\` | GUI | Condivisa | Pulsante di download con scudo nel footer del pannello delle chat; \`/upgrade\`, \`/autoupdate helper\` |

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

Quando una chat non aperta attende un'approvazione, la sua voce nella sidebar mostra un contorno giallo pulsante finché la richiesta non viene risolta o la chat non viene aperta. Se il progetto è chiuso, il contorno compare sulla sua cartella. Il timeout dei tool resta in pausa durante l'attesa dell'approvazione.

La sidebar elenca sotto ogni progetto tutte le chat attive. **Complete** sposta una chat nella sezione **Completed**, unica per tutti i progetti e sempre in fondo; il pulsante di riapertura la riporta nel suo progetto, così come un nuovo messaggio. Una chat senza attività da 7 giorni si completa da sola: il limite si cambia in **Settings → Chat → Complete inactive chats** (\`complete_chats_after_days\`, \`0\` disattiva l'automatismo). Le chat fissate non vengono mai completate e una chat al lavoro resta attiva finché non termina. A sinistra di **Complete** compaiono le icone dei provider dei subagent attivi: fino a quattro sovrapposte, oltre una sola con il totale. Per tornare alla sidebar classica, con le ultime cinque chat di ogni progetto e **Show more**, disattiva **Settings → Chat → Inbox side panel** (\`sidebar_version = "v1"\`): le chat completate ricompaiono nel loro progetto e tornano in **Completed** quando la riattivi.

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

Il terminale resta la superficie completa per configurazione, automazione e diagnostica. La REPL interattiva (\`solomon\`, oppure \`solomon tui\`) è un client del PTY supervisionato dal daemon; \`solomon exec\` esegue un singolo prompt nel daemon, che avvia se è spento, ed è adatto alle pipeline. In particolare il terminale consente di:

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

I file oltre 16 MiB compaiono nel riepilogo come binari, senza conteggio delle
righe. Le cartelle fuori da Git con più di 10.000 elementi o 256 MiB di file
da confrontare vengono escluse, per non rallentare i comandi.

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
`})))()}var h;function g(){return(g=e((()=>{h="# Phone and remote access\n\nHow to use the Solomon GUI from a phone or another device, keep it reachable only by trusted clients, and diagnose blank screens or unexpected reloads.\n\n## Use HTTPS\n\nBrowsers enable some APIs only in a secure context: HTTPS, or `localhost`. Over plain `http://<host>:64000` the GUI still works, but features such as the asynchronous clipboard are unavailable, and installed home-screen apps behave less predictably. Prefer one of these:\n\n- **Reverse proxy with your own domain** (Traefik, Caddy, nginx) that is reachable only through your VPN. See the checklist below.\n- **Tailscale Serve**: `tailscale serve --bg --https=<port> http://127.0.0.1:<server_port>`. The certificate comes from Tailscale and the URL is `https://<machine>.<tailnet>.ts.net:<port>`. Port 443 may already be used by Funnel; any other port works for tailnet-only access. Enable HTTPS in the tailnet's DNS settings first.\n\nEach Tailscale profile on a machine keeps its own Serve configuration and advertised routes. When you switch the machine to another tailnet, repeat the setup once on that profile.\n\n## Reverse proxy checklist\n\n1. **Forward everything** to `http://<host-ip>:<server_port>`: keep the original `Host` header and WebSocket upgrades (events, terminal and Vite hot reload use them).\n2. **Authorize the proxy in Solomon.** Except for loopback connections, the daemon accepts a connection only when it arrives on an enabled interface from an allowed IPv4 device. Allow the proxy's address with `solomon access <interface> <proxy-ip> on`. A proxy running in Docker should connect to a host address on an enabled interface, for example a VPN interface. Docker bridges are hidden from the interface list. Give the proxy container a fixed IP so the permission stays valid. Then allow the proxy's own domain with `solomon access host <domain> on`: the daemon rejects host names it does not know. Tailscale names (`*.ts.net`) need no permission.\n3. **Restrict who reaches the proxy.** Solomon has no login: anyone who reaches the proxy reaches the GUI, the API and the terminals. Bind the proxy to VPN addresses only, or put forward authentication (for example Authelia or an OIDC provider) in front of it.\n4. **Development mode only: allow the hostname in Vite.** Vite rejects unknown `Host` headers. The daemon automatically passes the machine hostname and its active MagicDNS name to Vite (`SOLOMON_VITE_ALLOWED_HOSTS`). Add any other name, such as a reverse-proxy domain, to `gui/allowed-hosts.local`: one hostname per line, `#` starts a comment. Git ignores this file, so machine-specific names stay out of the repository. Vite reads it at startup: save `gui/vite.config.ts` or restart the daemon after editing it.\n5. **Reaching a proxy on a non-Tailscale address from a tailnet.** Advertise a route to that address from the host (`tailscale set --advertise-routes=<ip>/32`), approve it in the tailnet's admin console, and publish a DNS record that resolves the name to that address.\n\nKeep the proxy healthy: if its container loses its network, certificate renewal stops silently. A periodic check that recreates the container and warns you is enough.\n\n## Install on the phone\n\nOpen the HTTPS URL and use **Add to Home Screen**. A different URL is a different app: settings stored by the browser, such as panel widths and drafts, are not moved over.\n\n## Blank screen\n\nIf a rendering error stops the interface, Solomon shows **Solomon stopped responding** with **Try again** and **Reload Solomon** instead of an empty page. If the page stays empty before the interface ever appears, a startup check reloads once after ten seconds and then shows **Reload Solomon**. Errors are recorded in the daemon log as `GUI error observed` with the error class and source file, never the message text.\n\n## Unexpected reloads\n\nEvery page load is recorded in the daemon log as `GUI page load`. Search for it in `solomon server logs`. The fields are:\n\n| Field | Meaning |\n|-------|---------|\n| `navigation` | `navigate` for a fresh open, `reload` for a reload; also `back_forward`, `prerender` or `unknown` |\n| `reason` | Which component reloaded the page; empty when nothing inside Solomon did |\n| `hidden_ms` | Time since the page was last hidden, `-1` if it was visible |\n| `new_session` | `true` when the browser started a new session, for example after the system closed the app |\n| `standalone` | `true` when running as an installed home-screen app |\n| `client` | `iphone`, `ipad`, `android` or `desktop` |\n\n| `reason` | Cause | Expected? |\n|----------|-------|-----------|\n| `daemon-restart` | The daemon was rebuilt or its frontend changed | Yes, once after each rebuild |\n| `vite-reconnect` | Vite restarted while the page was visible | Yes, development mode only |\n| `vite-update` | A source change could not be hot-applied | Yes, development mode only |\n| `startup-retry` | The interface did not render within ten seconds | Investigate network or startup errors |\n| `error-boundary` | You pressed **Reload Solomon** after an error | Investigate the preceding `GUI error observed` |\n| empty, with `new_session: true` and a large `hidden_ms` | The operating system discarded the page in the background, common on iOS under memory pressure | Reduce memory: normal mode uses much less than development mode |\n\nLeaving the app closes Vite's hot-reload connection in development mode. Solomon keeps the loaded page instead of reloading it; hot reload resumes after the next reload.\n\n## See also\n\n- [Troubleshooting](troubleshooting.md)\n- [Local server](../architecture/server.md)\n- [Diagnostic logging](../development/logging.md)\n"})))()}var _;function v(){return(v=e((()=>{_=`# Programming Languages

Open Settings → Programming Languages, below Access. Solomon records
languages when source files are opened or code is displayed. Restored editor tabs
also contribute their languages. The history is shared by browser and desktop
clients using the same Solomon host and is stored in \`config.toml\` under
\`[programming_languages]\`. The page also lists languages whose known servers are
installed, even if you never used them. It does not scan the computer or reconstruct files that
were closed before this feature existed.

The editor status bar shows only the language name, without icons, immediately after
UTF-8. Click it to choose Automatic (only when a server is installed), any detected
installed server, or Internal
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
disabled per language. Internal highlighting remains enabled in every mode.

The editor also navigates and renames through the daemon:

| Action | Keys |
|--------|------|
| Go to definition | \`F12\`, \`Ctrl\`+click (\`Cmd\`+click on macOS) |
| List references | \`Shift+F12\` |
| Rename symbol | \`F2\` |

\`Alt\`+click adds a cursor. References and multiple definitions are listed in a panel
under the editor; select a line to open it, or press \`Esc\` to close the panel.

To rename, press \`F2\`, type the new name and press \`Enter\` to preview every
occurrence. Press \`Enter\` again to apply. The editor saves open files first and
reloads the changed ones. If the occurrences changed after the preview, the new list
is shown and nothing is applied. A rename cannot be undone with \`Ctrl+Z\`; rename
back, or use Git.

Without a usable language server the same keys use a text search, marked **Text
search**. It finds names, not symbols, so a rename is only previewed. Definitions
outside the project, such as a standard library, are named but not opened.

The agent uses the same servers, commands and settings for definitions, references,
call hierarchies, symbols, diagnostics, renames, formatting and code actions, even
when no editor is open. The daemon shares a server between them when project,
command, settings and permissions are the same. Internal
fallback also turns the server off for the agent. The completion, hover and
diagnostics switches apply only to the editor. Starting a server
follows the chat's Usage level, and its network access follows the Web level.
See [Language server](../architecture/native-tools.md#language-server).

Without a usable server the agent still gets approximate definitions, references,
symbols, documentation, signatures, callers and implementations from a text search.
Coverage depends on the language: for example, implementations are not available in Go.
A rename is then only a preview: the agent checks and edits each occurrence. For
diagnostics and formatting it is told which installed command to run, such as
\`go vet\` or \`gofmt\`; the command follows the chat's Usage level like any other.
See [Text fallback](../architecture/native-tools.md#text-fallback).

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
`})))()}var y;function b(){return(b=e((()=>{y="# Project instructions and custom rules\n\nSolomon loads agent instruction files and custom rules into the **system prompt** on every assistant turn. This matches the cross-tool `AGENTS.md` convention used by Codex, Cursor, and others.\n\n## Rules vs instruction files — what goes where\n\nSolomon treats these as two different layers. Use the right one so the model gets **architecture** in markdown files and **habits** in numbered rules.\n\n| Layer | Purpose | Examples |\n|-------|---------|----------|\n| **Custom rules** (`/add rule`, `/add projectrule`) | Small preferences, tone, and corrections — minor things that are nice when followed consistently | Writing style; comment style; “don’t use emoji in commit messages”; “prefer `errors.Is` over string comparison”; “answer in Italian unless asked otherwise” |\n| **Instruction files** (`AGENTS.md` and fallbacks) | Big, architectural context that shapes *how the software is built* | Tech stack and versions; programming philosophy; module boundaries; patterns to follow or avoid; links or references to other projects/repos as design references; deployment or testing strategy at project level |\n\n**Custom rules** are one-liners (or very short notes) for polish and recurring annoyances. They should not replace a proper `AGENTS.md` when you need to explain stack choices, architecture, or project-specific conventions that affect structure and design.\n\n**Instruction files** are markdown documents you edit in the repo or under `~/.solomon/`. They carry the “why” and “what” of the codebase — the kind of context that would belong in a technical onboarding doc, not in a quick reminder.\n\nBoth are injected into the system prompt, in separate sections: **Custom rules** first, then **Global instructions**, then **Repository instructions**.\n\n## Instruction files\n\n### Priority per directory\n\nIn each directory Solomon looks for, in order:\n\n1. `AGENTS.md`\n2. `CLAUDE.md` (only if `AGENTS.md` is missing)\n3. `GEMINI.md` (only if both above are missing)\n\nUse these files for **project-level and architectural** context: languages and frameworks, how layers fit together, conventions that affect design, pointers to other codebases or docs as reference, testing/build/deploy expectations, and similar “shape of the software” material.\n\n### What is loaded when\n\n| Source | Path | When |\n|--------|------|------|\n| Global | `~/.solomon/AGENTS.md` | Always (every chat) |\n| Repository root | `<project>/AGENTS.md` (or fallback) | Always |\n| Subdirectories | `<project>/<subdir>/AGENTS.md` | Only after you **work in that subtree** during the session |\n\nSubdirectory files are **not** scanned upfront. They enter the prompt when a tool touches a path under that folder:\n\n- File tools such as `readFile`, `editFile`, `stat`, `createDir` and `copyFile`, matching files from text searches, and language-server requests activate instructions from their resolved paths. Solomon walks up to the repo root and activates any `AGENTS.md` (or fallback) found on the way. Use `deleteFile` to remove a file.\n- `shell` — path-like tokens in the command (for example `./src/lib/...`) trigger the same activation.\n\nOnce activated for a chat session, a subdirectory stays in the prompt for later turns (stored in the session).\n\nInstruction files can include text files with `@path`, resolved relative to the instruction file. Includes can nest up to four levels; cycles, binary files and Git-ignored paths are skipped. A directory include adds its path, not its contents.\n\n### Truncation\n\nInstruction files have no default size cap. Their full contents enter the system prompt, so keep them focused to avoid using unnecessary context.\n\n### Subagents\n\nNested agents inherit the same custom rules and instruction files as the parent session. If a subagent uses a custom system prompt file (`sysPromptPath`), Solomon **appends** that file after the inherited instruction block — it does not replace it.\n\nWhen `[tools].legacy` is enabled and the custom file is not the full build template, Solomon also appends the legacy tool-invocation syntax to that nested system prompt. With `[tools].legacy_force`, it also appends the build-mode tool dump (API tool schemas are not sent in force mode).\n\n## Custom rules\n\nShort rules (single phrases or sentences) for **minor but recurring preferences**. They live outside markdown instruction files and are managed with slash commands.\n\nGood fits for rules:\n\n- Comment and prose style (e.g. “comments in English”, “keep docstrings one line when obvious”)\n- Small behavioral nudges (e.g. “don’t refactor unrelated code”, “ask before adding dependencies”)\n- Personal or team habits that are not architectural (e.g. naming taste, formatting quirks Solomon should respect)\n\nAvoid putting in rules what belongs in `AGENTS.md`: stack choices, folder layout philosophy, integration with external systems, or references to whole projects as architectural templates — use instruction files for that.\n\n| Scope | Storage | Command |\n|-------|---------|---------|\n| Global | `~/.solomon/rules/rule_NN.txt` | `/add rule <phrase>` |\n| Project | `~/.solomon/projects/<project-id>/rules/rule_NN.txt` | `/add projectrule <phrase>` |\n\n- `/rules` — list global and project rules with numbers and previews.\n- `/remove rule <N>` — delete a global rule and **renumber** remaining files (`3` and `03` both work).\n- `/remove projectrule <N>` — same for project scope.\n\nDeactivated rules use `rule_NN.disabled.txt` and remain listed by `/rules`. They are omitted from the prompt until reactivated. Removing a rule renumbers the remaining files and preserves their active or inactive state.\n\nGlobal and project rules appear together in one **Custom rules** section in the system prompt (global first, then project).\n\nCustom rules and instruction files may be written in any language. `/language` sets the assistant reply language (`response_language`); the model follows rule and instruction intent regardless, but natural-language assistant output stays in the configured language.\n\nPut **architecture and stack** in `AGENTS.md` (or repo/subdir instruction files); use rules only for the small stuff you want the assistant to remember every turn.\n\n## Slash commands\n\n| Command | Role |\n|---------|------|\n| `/add rule <phrase>` | Append a global custom rule (`~/.solomon/rules/rule_NN.txt`) |\n| `/add projectrule <phrase>` | Append a project-scoped custom rule |\n| `/activate rule <N>` / `/deactivate rule <N>` | Enable or temporarily disable a global rule |\n| `/activate projectrule <N>` / `/deactivate projectrule <N>` | Enable or temporarily disable a project rule |\n| `/activate skill <name>` / `/deactivate skill <name>` | Enable or temporarily disable an installed skill; add `--scope global|project|local` if its name is ambiguous |\n| `/remove rule <N>` | Permanently remove global rule `N` and renumber the rest (`3` and `03` both work) |\n| `/remove projectrule <N>` | Permanently remove project rule `N` |\n| `/remove skill <name>` | Permanently remove an installed skill |\n| `/rules` | List global and project rules with previews |\n| `/instructions` | Print global `~/.solomon/AGENTS.md` (path, size, body) |\n\nRepository and subdirectory `AGENTS.md` files are edited and read on disk; only the global file is shown by `/instructions`.\n\n## Limits and current behaviour\n\n**What activates subdirectory instructions**\n\n- File reads and edits, file operations, text-search matches, PDF/media reads and language-server requests on a path under a subtree\n- `shell` when the command contains path-like tokens (for example `./packages/foo/...`)\n\nMentioning a path in a user message **without** a tool touching that path does **not** activate subdirectory instructions.\n\n**Visibility**\n\nActivation is silent: there is no REPL message when a subdirectory `AGENTS.md` enters the prompt. To see which subtrees are active in the current chat, open the session JSON (`activated_instruction_dirs`) or infer from recent tool paths.\n\n**Size limits**\n\n- Instruction **files** have no default size cap.\n- Custom **rules** have no separate per-rule cap; keep them short. There is no global budget across all rules — avoid dozens of long rules.\n\n**Reload**\n\nRepository instruction files are re-read when their modification time changes (no `/reload` command). Global instructions and custom rules are read each turn. Edit `AGENTS.md` on disk and the next assistant turn picks up changes.\n\n**Not loaded**\n\n- `.cursor/rules` and other IDE-specific rule formats\n- Subdirectory `AGENTS.md` files until a tool activates that subtree in the session\n\n## Environment override\n\nFor tests or alternate layouts, set `SOLOMON_HOME` to replace `~/.solomon` as the Solomon data directory (same effect as the default home path for global agents and rules).\n\n## See also\n\n- [usage-and-commands.md](usage-and-commands.md) — full slash command list\n- [data-layout.md](data-layout.md) — on-disk layout under `~/.solomon`\n"})))()}var x;function S(){return(S=e((()=>{x="# Terminal setup (fonts and colors)\n\nSolomon is a terminal application: it writes text and ANSI styling to stdout. Your **terminal emulator** chooses the font, size, and ligatures — Solomon cannot change those from code or from `config.toml`.\n\n## Font (required)\n\nUse a **monospace** font in your terminal settings. Proportional fonts break alignment of the welcome banner, tool output, and REPL prompt.\n\n**Turn off ligatures** in the terminal font settings (or pick a “Mono” variant without ligatures). Ligatures merge character sequences (e.g. `=>`, `!=`) into single glyphs and can make copied text and layout misleading in a CLI.\n\n### Suggested fonts by platform\n\n| Platform | Examples |\n| -------- | -------- |\n| Windows | Cascadia Mono, Consolas, JetBrains Mono |\n| macOS | SF Mono, JetBrains Mono, Menlo |\n| Linux | JetBrains Mono, Fira Code Mono, DejaVu Sans Mono, Ubuntu Mono |\n\nSolomon does not verify or enforce a font name at runtime.\n\n## Emoji and symbols\n\nAssistant and tool output may include emoji or Unicode symbols. Solomon does not adjust grapheme width or alignment for them. Minor visual misalignment is expected and does not affect chat content or persistence.\n\n## Custom welcome logo\n\nCreate `~/.solomon/banner/ascii/logo.txt` to replace the crown in the terminal welcome banner,\nwithout source code or recompilation. If `SOLOMON_HOME` is set, put the file in\nthe same `banner/ascii/` subdirectory of that root instead. Solomon creates\nthe `banner/ascii/` and `banner/colors/` directories when loading the welcome\nlogo. The file is read whenever a welcome banner is printed.\nRemoving it restores the embedded crown. The application icon is unchanged.\n\nUse UTF-8 text with LF or CRLF line endings. ASCII, Braille, and other printable\nUnicode characters are supported. Limits are **160 terminal cells per row**,\n**64 rows**, and **64 KiB**. Empty drawings, invalid UTF-8, tabs, ANSI escapes,\nand other terminal control characters are rejected; Solomon uses its default\ncrown if the file is missing, unreadable, or invalid.\n\nFor example:\n\n```text\n /\\\n/__\\\nSOLOMON\n```\n\nThe logo is monochrome by default. For colors, add `~/.solomon/banner/colors/colors.txt` with\nthe same number of rows and one whitespace-separated six-digit RGB hex value\nper Unicode code point, including spaces (no `#` prefix). A combining-character\nor emoji sequence uses the color of its first code point. For a row `ABC`, use\n`FF0000 00FF00 0000FF`. The color file is limited to 256 KiB. A present but\ninvalid or unreadable color file restores the default crown and its colors;\ndelete the color file to use a monochrome custom drawing. Custom colors receive\nthe same saturation and contrast adjustment as the crown and respect the\nterminal's color settings.\n\nThe banner follows the drawing's width and height. On narrow terminals it clips\nthe logo to its column and abbreviates the information text, keeping the frame\nwithin the available width. It does not scale the drawing or redraw an already\nprinted banner when the terminal window is resized.\n\n## Image previews\n\nLocal visual media output uses fractional blocks with RGB or 256-color ANSI. See [Image previews](image-previews.md) for the standalone\n`solomon image` command and conversation settings.\n\n## Colors\n\nStyling is handled by [`internal/termcolor`](../../internal/termcolor/) on top of [lipgloss](https://github.com/charmbracelet/lipgloss) and [termenv](https://github.com/muesli/termenv). The palette is fixed for **dark** backgrounds; there is no light-theme mode.\n\n### When output is plain (no ANSI colors)\n\nColors are disabled when any of the following applies:\n\n| Condition | Effect |\n| --------- | ------ |\n| stdout is **not** a TTY (pipe, redirect, capture) | Plain text only |\n| `NO_COLOR` is set to a non-empty value | Plain |\n| `CLICOLOR=0` | Plain |\n| `solomon exec --no-color …` | Plain |\n\nSolomon does not read `FORCE_COLOR`: it cannot enable colors on redirected stdout.\n\nInteractive REPL on a real terminal uses colors when none of the disable rules above apply.\n\n### Machine-readable runs\n\nWith `solomon exec --json` or `--jsonl`, stdout is JSON. Use a pipe or `--no-color` if you need to guarantee no escape sequences on stdout. Diagnostics go to stderr.\n\n### Logo and REPL input\n\nThe Braille welcome logo uses the same color policy as the rest of the UI (colors are converted to the 256-color palette). In the interactive REPL, Solomon owns the multiline editor and redraws the prompt block directly with ANSI cursor movement.\n\n## Multiline input (interactive REPL)\n\nThe REPL prompt uses a Solomon-owned raw-mode editor instead of delegating the main input buffer to `readline`. This allows editing a message as a real multiline buffer.\n\n| Key / action | Behavior |\n| ------------ | -------- |\n| **Enter** | Submit the current message. |\n| **Alt+Enter / Ctrl+Enter / Shift+Enter** | Insert a newline when the terminal sends a distinguishable modified-Enter sequence. Some terminals send the same bytes as Enter, so this is terminal-dependent. |\n| **Arrow Up / Arrow Down** | Move between lines inside the current message. On the first line, Up loads previous history; on the last line, Down advances history. |\n| **Arrow Left / Arrow Right** | Move horizontally; image tags are treated as a single logical unit. At the end of the message, Right accepts the inline suggestion. |\n| **Backspace / Delete** | Edit the current buffer; Backspace at the start of a line joins it with the previous line. |\n| **Paste text** | Bracketed paste inserts multiline text into the current message without submitting it. |\n| **Paste image** | **Ctrl+V** when the clipboard holds an image (raw-mode editor; Windows banner also hints this). Inserts an `[img-N]` tag. |\n| **Paste copied files** | **Ctrl+V** after copying files in the file manager attaches them: images and videos as `[img-N]`, other files as `[file-N: name]`. |\n| **Drop images or videos** | Dragging image or video files onto the terminal attaches them as `[img-N]` when the terminal pastes their paths. Paths of other files stay as text. |\n| **@ file/folder** | Type `@` plus a name fragment to open a path picker under the prompt; Tab, Enter, or arrow keys select a match. Inserts the shortest unique `@path` tag (plain text, no SHA). Arrow Left/Right and Backspace/Delete treat each tag as one unit. On send, file or folder content is expanded for the model (visible transcript keeps the short tags). |\n\n## Tab completion (interactive REPL)\n\nWhile the REPL prompt is active, Solomon runs its own line editor in **raw mode**. The **Tab** key is handled inside Solomon (not by bash, zsh, or PowerShell tab completion on the host shell). This applies in Terminal.app, Ghostty, GNOME Terminal, Konsole, Windows Terminal, and other VT-style emulators.\n\n| Key / action | Behavior |\n| ------------ | -------- |\n| **Tab** | Complete `/` slash names and skill tokens; slash arguments (e.g. `/reasoning`, `/log`, `/add`, `/remove`, `/resume`, `/goto`); **`@` workspace paths** (files and directories under the project root, shortest unique tag on full select); on shell lines (`!…` or shell-first): **PATH binaries** on command tokens (including after `\\|`, `\\|\\|`, `&&`, `;`), **`go` subcommands** (from `go help`) as the second token after `go`, and **workspace paths** (relative under the project, `~/…` home, or other absolute paths; quoted paths, `\\ ` escapes, `\\` or `/` separators) on file-like tokens. |\n| **Tab** again | Cycle through the candidates when more than one match remains. |\n| **Ctrl+C** | End the interactive session, even while completing. |\n\nSet `SOLOMON_NO_COMPLETE=1` to disable REPL tab completion.\n\nOn **Windows**, prefer **Windows Terminal** (`WT_SESSION`) for reliable input; legacy `conhost` may still work but Quick Edit and mouse selection can interfere with the line editor.\n\n### Manual QA checklist (after changes to completion)\n\n1. `/mo` + Tab → completes toward `/models`.\n2. Repeated Tab on a partial `/` command cycles through the candidates.\n3. `/reasoning l` + Tab → completes toward `low`. `/reasoning su` completes to `subagent`; `/reasoning subagent re` completes to `reset`.\n4. `!go tes` + Tab → completes toward `test`.\n5. `!g` + Tab → offers PATH matches (e.g. `go`, `git` when on PATH).\n6. Buffer containing `[img-1]` + Tab does not corrupt the tag display.\n7. Smoke-test on at least: macOS Terminal or Ghostty, one Linux terminal, Windows Terminal.\n\n## See also\n\n- [Usage and commands](usage-and-commands.md) — `--no-color` and exec flags\n- [Supporting packages](../architecture/supporting-packages.md) — `termcolor` implementation\n- [Runtime and REPL](../architecture/runtime-and-repl.md)\n"})))()}var C;function w(){return(w=e((()=>{C="# Troubleshooting\n\nStart with the smallest failing operation. Do not delete your Solomon home or session files as a first recovery step. Paths below use the default `~/.solomon`; when `SOLOMON_HOME` is set, inspect that directory instead.\n\n## Collect diagnostics\n\n```bash\nsolomon version --binary\nsolomon server status\nsolomon server logs\n```\n\n`version --binary` identifies the installed CLI independently of daemon health. `solomon version` reports the running daemon version. Record both when investigating an update mismatch. Include your OS, CPU architecture, terminal, installation method, exact command and a minimal reproduction.\n\nGeneral logs are in the database `~/.solomon/logs.db`. The daemon also writes `logs/server/server.log`; updates write `logs/update/update.log`. For a running incident, `solomon server logs interactive` follows the daemon log until interrupted. The `/log` command changes the log level of the current terminal session immediately and does not save it. Set `log_level` in `config.toml` to choose the level at terminal startup.\n\nBefore sharing logs, redact API keys, OAuth access/refresh tokens, Authorization headers, MCP credentials, signed URLs, private paths and conversation content. Do not attach `config.toml`, `mcp.json`, `data.db`, `logs.db`, session JSON or your complete Solomon home without reviewing and sanitizing them.\n\n## Solomon is slow or uses too much memory\n\nRun `solomon debug profile` while the problem is happening. It saves a CPU and a heap profile that you can attach to an issue. For stuck operations add `--goroutine`. See [Profiling](../development/profiling.md).\n\n## Command not found\n\nReopen the terminal after installation. Check `go env GOBIN` and `go env GOPATH`: Go installs into GOBIN when set, otherwise into the first GOPATH entry's `bin` directory. On Unix use `command -v solomon`; on PowerShell use `Get-Command solomon -All` to detect an older copy earlier on PATH. Follow [Installation and PATH](installation.md#binary-location) rather than reinstalling repeatedly.\n\n## Daemon does not start or the port is occupied\n\nRead `solomon server logs` and `solomon server status` first. The default port is `64000`; `server_port` in the configuration and `SOLOMON_SERVER_PORT` can change it. An explicit environment value takes precedence and is persisted. If the port is occupied, the daemon uses the next free one and records the change in its log. Identify the process using that port with your OS networking tools before stopping anything. Never kill an unrelated process merely to free the default port.\n\nAfter a crash, run `solomon server start`: it replaces stale runtime state and stops the Vite process recorded by the previous daemon. `solomon server stop` stops only a daemon that responds. Do not manually remove `run/server/state.json` while those processes may still be running. Stopping or restarting the daemon interrupts active chats and terminal processes.\n\nFor a deliberate port change, stop Solomon, set `SOLOMON_SERVER_PORT` in the shell that starts it, then start the server again. Use the URLs printed by `solomon server status`, not a remembered address. The server has no authentication layer and listens on network interfaces: restrict access with your firewall and trusted-network policy. See [Local server](../architecture/server.md).\n\n## GUI is blank, stale or disconnected\n\nConfirm the daemon is healthy and open its reported loopback URL in a browser. Browser and desktop use the same daemon; a desktop window closing does not stop it. Compare the daemon version with `solomon version --binary` before diagnosing frontend caching.\n\nFor source builds, run `make gui-build` before rebuilding the CLI; plain `go build` uses the last staged frontend. Development mode needs a GUI directory containing `package.json` and `src/`, plus working Node/npm dependencies. Use `solomon server start dev /absolute/path/to/Solomon/gui`; if the server is already running, this switches the frontend without a restart. See [Building and releases](../development/building-and-releases.md).\n\n## Phone app is blank or reloads often\n\nUse HTTPS and follow [Phone and remote access](phone-and-remote-access.md). The daemon log records each page load as `GUI page load` with the component that caused it, and each interface crash as `GUI error observed`. A reverse proxy answering 403 means the proxy's address is not allowed with `solomon access`. A Vite page answering 403 in development mode means the hostname is missing from `gui/allowed-hosts.local`.\n\n## Commits show an unexpected author\n\nSandboxed commands receive the host's configured `user.name` and `user.email`, and every agent command runs with `user.useConfigOnly=true`. Git therefore refuses to commit without a configured identity instead of using the operating-system account name. Set the identity with `git config --global user.name` and `user.email`, or per repository with `--local`. To protect commits made by other tools on the same machine, also run `git config --global user.useConfigOnly true`.\n\n## Provider authentication or model errors\n\nUse `/models` to inspect the selected provider/model and `/connect` to run the appropriate provider setup. Distinguish an invalid credential (401/403), an unavailable model, rate limiting (429), and network/TLS failures. Check the provider URL and account permissions; an OpenAI-compatible endpoint is not interchangeable with an Anthropic Messages endpoint. Subscription providers require their own login flow rather than an arbitrary API key.\n\nIf login expired, repeat the provider's setup/login flow. Do not paste tokens into an issue or disable TLS verification. For local providers, confirm the service is running and the configured model exists. See [Configuration](configuration.md).\n\n## The provider cannot be found or reached\n\nFor errors such as `no such host` or `connection refused`, Solomon checks the connection, clears the DNS cache and tries again. If the DNS server of the computer does not answer, Solomon asks Cloudflare or Google for the address of well-known providers and uses it for ten minutes. If the problem remains and the internet works, the GUI shows **Something went wrong** with the cause it found: **Send report** sends anonymized logs, **Cancel** closes the message. In a terminal the cause is in the `hint` line, and `solomon support` sends the report. A report that cannot be sent is saved and sent later without another action.\n\nSolomon does not bypass a DNS filter, a VPN, an antivirus or a hosts file entry that blocks one provider: allow the provider there.\n\n## MCP server or tools are missing\n\nUse `/mcp` to list the configured servers; it does not check their connections. `/integrations` shows only the health of the Cursor API sidecar. Review the relevant entry in `~/.solomon/mcp.json`, transport, executable path, environment and credentials. A command available in an interactive shell may be unavailable to a detached daemon with a different PATH; prefer an explicit executable path when needed.\n\nCheck the server log for connection errors and review tool allow/deny rules before assuming discovery failed. After changing startup environment or MCP configuration, restart Solomon when no work is running. See [MCP integration](../architecture/mcp-integration.md).\n\n## Installation or upgrade failed\n\nRead the original error and `~/.solomon/logs/update/update.log` when an upgrade coordinator ran. Downloads require matching release checksums: do not bypass verification to force an installation. Check network/proxy access, disk space and permissions on the installation directory.\n\nStandalone release installers require Solomon to be closed. Use `solomon upgrade` for an active release installation; source users should use the coordinated `make hot-install` flow. Preparation failures should be resolved before retrying rather than replacing binaries manually.\n\n## Platform-specific checks\n\n- **Windows:** run the documented installer from PowerShell with a process-scoped execution-policy bypass; do not weaken machine-wide policy. Verify WebView2 for desktop use. Prefer Windows Terminal for reliable input; see [Terminal setup](terminal-setup.md).\n- **Linux:** desktop runtime needs GTK3/WebKitGTK 4.1; native source builds also need development headers and pkg-config. The CLI alone does not need those desktop build headers.\n- **macOS:** Homebrew setup may require Xcode Command Line Tools and administrator approval. For REPL image paste use `Ctrl+V`; `Cmd+V` is handled by the terminal and is not a universal image-paste shortcut.\n\n## See also\n\n- [Installation and PATH](installation.md)\n- [Configuration](configuration.md)\n- [Data layout](data-layout.md)\n- [Contributing](../development/contributing.md)\n"})))()}var T;function E(){return(E=e((()=>{T='# Usage and commands\n\n## Quickstart\n\n```bash\ncd /path/to/your/project\nsolomon .\n```\n\nOn first run, Solomon starts an **interactive setup** (provider URL, API key, model). Reconfigure later with `/onboard`; backup config with `/configbackup`.\n\nAt the `You:` prompt:\n\n```\n/agent          # agent mode (orchestrate, searchTools, subagent)\n/chat           # chat mode (web, docs)\n/help           # full slash command list\n```\n\nOne-shot without the REPL:\n\n```bash\nsolomon exec "summarize the README"\nsolomon exec --jsonl "run go test ./..."   # CI / automation\n```\n\nConfigure a provider with `/connect`: OpenAI-compatible or Anthropic-compatible APIs, ChatGPT Sub, Claude Sub, Cursor API, or Cursor Sub. API endpoints can use HTTP or HTTPS, including local IP:port addresses.\n\nInstall first: [Installation and PATH](installation.md). Provider and engine knobs: [Configuration](configuration.md).\n\nIn the web and desktop GUI, type `/` at the start of a message for command and installed-skill suggestions, or `@` for files in the selected project. Use the arrow keys to select, Tab or Enter to complete, and Escape to close the menu. Send the completed command to run it through the same dispatcher as the TUI; command output appears in the chat. `/agent` and `/chat` use the composer\'s mode control. Commands that manage the terminal session or require terminal setup, such as `/terminal`, `/resume`, and `/onboard`, remain available in the TUI.\n\nA message sent in the GUI while the model works waits above the composer. Its arrow sends it as soon as the current tool call ends, without waiting for the model to finish; its `×` removes it.\n\n## Features\n\n- Interactive readline REPL plus one-shot runs: [`exec`](../../cmd/solomon/main.go), [`temp exec`](../../cmd/solomon/main.go)\n- Configuration and state under `~/.solomon`: [`config.toml`](../../internal/paths/paths.go), `mcp.json`, `projects/`, `exported/`, `logs/`, `skills.json`, project-scoped dirs\n- First-run or incomplete LLM setup via [`RunInitialSetup`](../../internal/providersetup/onboard.go); re-run with `/onboard` ([`RunOnboardWizard`](../../internal/config/onboard.go))\n- **Working directory ↔ project**: stable id from cwd; chats and skills partitioned per tree ([`project.Resolve`](../../internal/project/project.go))\n- **Skills**: `solomon add` / `solomon remove`; `/skills`, `/add`, dynamic skill slashes, and forced `/skill:<name> [request]` in-session (authoritative list: `/help`)\n- **Project instructions**: `AGENTS.md` (and fallbacks) plus numbered custom rules injected into the system prompt — see [Project instructions](project-instructions.md)\n- **MCP clients**: optional `mcp.json`; discovered tools exposed to the model as remote tools\n- **Deferred tools**: `readFile`, `editFile`, `find`, `shell`, `fetchWeb`, `webSearch` via orchestrate; plan tools when planning is active — see [Native tools](../architecture/native-tools.md)\n- **Local server**: detached service for the web GUI, chats, terminals and local APIs, reachable on local and Tailscale interfaces — see [Local server](../architecture/server.md)\n\n## CLI usage modes\n\n| Mode | Command |\n| ---- | ------- |\n| Interactive REPL (home directory by default) | `solomon` |\n| Interactive REPL in an explicit directory | `solomon [directory]`, `solomon tui [directory]`, or `solomon attach [directory]` |\n| One shot (persisted chat) | `solomon exec <prompt>` |\n| Ephemeral session (one shot) | `solomon temp exec <prompt>` |\n| CI / automation (JSONL stream) | `solomon exec --jsonl … <prompt>` |\n| CI / automation (JSON report) | `solomon exec --json … <prompt>` |\n| Ephemeral session (REPL) | `/temp` on an empty chat (in memory only; not written to disk) |\n| Skill install | `solomon add https://skills.sh/...` or `solomon add npx --yes skills add ...` |\n| Skill remove | `solomon remove skill <name>` |\n| Local server | `solomon server start\\|status\\|stop\\|restart\\|logs`; `run` stays in the foreground |\n| Live GUI customization | `solomon server customize [gui-directory]` (no daemon restart) |\n| Source rebuild | `solomon server rebuild [directory] [--now] [--follow]`; `status`, `logs [interactive]`, `history [count]` |\n| Desktop app | `solomon desktop`; `solomon desktop install [release-tag]` reinstalls it |\n| ACP over stdio | `solomon acp`; see [ACP](acp.md) |\n| Help | `solomon help`, `solomon -h`, `solomon --help` |\n| Version and updates | `solomon version` (daemon version); `solomon version --binary` (local binary); `solomon upgrade`; `solomon nightly [on\\|off]` |\n| Default configuration and templates | `solomon init`; `solomon templates install` |\n| Restore global instructions | `solomon instructions restore-global` |\n| Network interfaces and devices | `solomon interface [<n> <on\\|off>]`; `solomon access [<interface> <ipv4> <on\\|off>]`; `solomon access host [<name> <on\\|off>]` |\n| Terminal image preview | `solomon image [options] <file>`; see [Image previews](image-previews.md) |\n| Diagnostic report | `solomon support [--note <text>] [--print]` (`--print` does not send) |\n| Legacy storage verification | `solomon storage verify-legacy-projects\\|verify-legacy-chats` |\n| Permission helper setup | `solomon install-permission-helper`; `--local-test` is for development |\n| Secrets vault | `solomon vault status\\|lock\\|unlock\\|delete\\|password\\|export\\|import`; see [Vault](../architecture/vault.md#management) |\n| Memories | `solomon memory [command]`; `solomon memory help` lists the commands. Changes need an interactive terminal |\n| Obsidian | `solomon memory obsidian export /absolute/new-folder` writes Markdown by wing and room across projects. Use a fresh folder each time. Edit the body above the links, keeping the marker and ID. `solomon memory obsidian import /absolute/new-folder` applies edits, not deletions or link changes. |\n| Import | `solomon memory import claude-code` or `codex` previews local Markdown. For `chatgpt` or `claude`, use `solomon memory import prompt` and paste the reply in Memory → Import memories. In the CLI, pass the quoted reply after the app name. Repeat with `--confirm TOKEN` immediately after the app name to save for all projects. Review the preview for private data. Rules still need approval. |\n| Profile the daemon | `solomon debug profile`; see [Profiling](../development/profiling.md) |\n\n`solomonh version` prints the helper version and revision. Global permission changes use `solomonh permission <files|web|usage|backend> <level> [default|maximum]` from an administrator terminal; prefer `/agent-permissions` for guided changes. `solomonh services restart` restarts its services. Helper service entry points are managed by Solomon, not normal chat commands.\n\nCLI entry points: [`cmd/solomon/main.go`](../../cmd/solomon/main.go); helper dispatch: [`cmd/solomonh/main.go`](../../cmd/solomonh/main.go).\n\n## Local server\n\nThe server is a background process for the web GUI and its\nproject, chat, customization, model and terminal APIs. It is bound to the user,\nnot the current project directory. `server_port` in `~/.solomon/config.toml`\nkeeps a stable port; `SOLOMON_SERVER_PORT` overrides it and is persisted back to\nthe config. `solomon server start` and `solomon server run` load a `.env` from\nthe current directory (or the development GUI\'s parents), while explicit\nenvironment variables keep precedence. If neither is configured, Solomon uses\nport `64000`; it never selects a free server port. By default it listens on all IPv4\ninterfaces; `SOLOMON_SERVER_HOST` can restrict the listening IPv4 address. `solomon server start` and `solomon server status` show the loopback\nURL and the available local-network and Tailscale URLs. In `dev` mode,\n`solomon server status` also prints the GUI source directory used for Vite/HMR.\n\n```bash\nsolomon server start\nsolomon server status\nsolomon server stop\n```\n\n### Phone and tablet access\n\nRun `solomon server status` on the computer hosting Solomon. On a phone on the\nsame network, open one of the reported **local** URLs in the browser. With\nTailscale connected on both devices, open the reported **tailscale** URL.\nThe browser uses the same projects, chats, streaming runs and terminal sessions\nas the desktop app.\n\nThe touch layout supports portrait and landscape, drawer navigation, photo\nattachments, and a Save button in the editor. The composer keeps its draft when\nthe virtual keyboard reduces the available space. Folder browsing and terminal\ncommands operate on the computer hosting Solomon. To publish frontend changes\nfrom a source checkout, run `make hot-install`. This closes and reopens the native\nSolomon clients and restarts the server in its previous mode, preserving saved\nchats and settings. A running development server\nloads source changes through Vite.\n\nFor GUI development, configure the dev switch and GUI source directory in\nSettings → Advanced, or pass the GUI project directory explicitly. Saved server\nmode changes take effect live without interrupting chats or terminals. `solomon server start normal`\nswitches a running frontend back to the bundled GUI and saves that preference. The server\nlaunches Vite as its child and proxies it at its advertised local URL, so browser\nand Wails desktop development use the same frontend and daemon API.\n\nThe repository Make targets verify the GUI\'s locked npm dependencies before using\nthem and run `npm ci` when `gui/node_modules` is missing or incomplete. You can\nrun that check by itself with `make gui-deps`; `make hot-install` includes it\nbefore starting or restarting the server.\n\n```bash\nsolomon server start dev /absolute/or/relative/path/to/gui\nsolomon server logs interactive\n```\n\nTo develop the Wails desktop client against that server, run this from the repository root instead of invoking `wails dev` directly:\n\n```bash\nmake desktop-dev\n```\n\nThe launcher reads the current server state and passes its advertised local URL to Wails, so it does not assume a fixed port.\n\nUse an existing GUI directory containing `package.json` and `src/`, or an empty folder that Solomon initializes with bundled sources. GUI customization requires Node.js and npm. `solomon server restart` and release updates retain the current mode and development directory. In dev mode, an update installs the new backend while continuing to serve the local GUI through a restarted Vite process. Logs live at `~/.solomon/logs/server/server.log`; runtime state is `~/.solomon/run/server/state.json`. `stop` first verifies a live local daemon, requests shutdown, and waits for it to finish. It does not kill a process based only on stale state. Full behavior: [Local server architecture](../architecture/server.md).\n\nSkill installation commands are intentionally restricted: Solomon accepts only install commands that resolve to the `skills` package and its `add` subcommand (`npx ... skills add ...` or `npm exec ... skills add ...`). Shell chaining, redirects, unrelated packages, and unsupported flags are rejected.\n\n`exec` and `temp exec` run in the daemon, in the current directory, and start it if it is off; commands see the environment of the daemon. They use **shell tokenization**: quotes group words for the shell; they are not smart quotes passed into Solomon.\n\n### Machine-readable output (`--json`, `--jsonl`)\n\nFor pipelines and CI, pass **`--jsonl`** (one JSON object per line, streamed as the run progresses) or **`--json`** (a single JSON report on stdout when the run finishes). The two flags are mutually exclusive. An `assistant_retry` event means that the answer of that `turn` starts again: discard the `assistant_delta` text received for it. An `assistant_queued` event means that the request waits because the CPU or memory is at 80% or more; position 0 means that it was admitted.\n\nOther flags (any order **before** the prompt; the prompt must be the trailing positional text):\n\n| Flag | Effect |\n| ---- | ------ |\n| `--no-color` | Plain human output (no ANSI styling on stdout) |\n| `--fail-on-tool-error` | Exit code `5` if any tool result JSON contains an `"error"` field |\n| `--model <provider/model>` | Model for this run only |\n| `--env-file <path>` | Dotenv file with `OPENAI_BASE_URL`, `OPENAI_API_KEY`, `MODEL_ID` |\n\n**Colors without the flag:** Solomon also disables colors when stdout is piped or redirected, when `NO_COLOR` is set, or when `CLICOLOR=0`. See [Terminal setup](terminal-setup.md).\n\n**Model:** `exec` and `temp exec` use the model in `~/.solomon/surfaces/exec.toml`, created from the global selection on first use. Later model changes in the GUI, the terminal, or ACP do not affect it; edit `provider` and `model` there to change it. If its provider is removed, `exec` fails unless `--model` or an environment provider is given.\n\n**Configuration precedence** (only with `--json` or `--jsonl`): valid `~/.solomon/config.toml` (provider + model + API key) → environment variables → `--env-file`. No interactive wizard in this mode.\n\n**Exit codes** (exec / temp exec): `0` ok, `1` generic failure, `2` usage, `3` config, `4` LLM/API, `5` tool policy (`--fail-on-tool-error`), `6` run timeout/cancel. A client interruption can return `130`. Human-output exec requires terminal stdin; use `--json` or `--jsonl` in noninteractive pipelines.\n\nStdout is JSON-only in machine mode; diagnostics go to stderr. Example workflow: [`docs/development/ci-github-actions.example.yml`](../development/ci-github-actions.example.yml).\n\n## Slash commands\n\nIn the REPL, type `/help` for the authoritative sorted catalogue ([`commands.Registry`](../../internal/agent/commands/help.go)).\n\n**Tab completion:** press Tab after `/` to complete command names (built-ins and installed skills) and many first arguments (e.g. `/log`, `/reasoning`, `/add`, `/remove`, `/resume`, `/goto`). On shell input (`!command` or plain lines when shell-first is on), Tab completes PATH command names (including after `|`, `||`, `&&`, `;`), `go` subcommands after `go`, and file paths under the project workspace. There is no completion for `!/…` (treated as shell text, not slash). Details: [Terminal setup — Tab completion](terminal-setup.md). Disable with `SOLOMON_NO_COMPLETE=1`.\n\nHighlights:\n\n| Command | Role |\n| ------- | ---- |\n| `/agent`, `/chat` | Switch session mode |\n| `/resume`, `/new`, `/temp` | Session switching (`/temp` = ephemeral, empty chat only) |\n| `/export` | Export a chat transcript to markdown under `~/.solomon/exported/` (or `[export].path`) — see below |\n| `/summarize`, `/compact` | Long-context hygiene |\n| `/memory` | Browse, search, edit, approve and delete memories; follow, pause or change the pace of the automatic reading; turn the search by meaning on or off (`/memory help`) |\n| `/connect`, `/disconnect` | Add a provider and models; remove a provider after confirmation |\n| `/legacytools`, `/legacy` | Legacy XML tool calling — see below |\n| `/btw <question>` | Temporary side question while the assistant is already streaming; not saved to the transcript |\n| `/password` | Enter a password that a script or subagent in the background asks for (🔒 notice). During a turn press `/` and Enter. The input is hidden and the model never sees it |\n| `/add` | Install skills (skills.sh, npx, or local `.md`); `/add rule`, `/add projectrule` for custom rules |\n| `/skill:<name> [request]` | Force one installed skill into the next LLM turn while keeping `/skill:...` visible in the chat transcript |\n| `/activate`, `/deactivate` | Enable or temporarily disable a global rule, project rule, or installed skill |\n| `/remove rule`, `/remove projectrule`, `/remove skill` | Permanently remove the selected rule or skill |\n| `/rules` | List custom rules (global + project), marking inactive rules |\n| `/instructions` | Show global `~/.solomon/AGENTS.md` loaded into the system prompt |\n| `/goto`, `/checkpoint` | Jump to a checkpoint while keeping alternate branches; print current checkpoint tag |\n| `/rewind <checkpoint-id>` | Destructively drop later messages and alternate branches after confirmation |\n| `/changes` | Toggle the saved file-change summary preference |\n| `/threshold [n]` | Show or set the automatic compaction threshold (minimum 32768 tokens) |\n| `/anonymizeprompt [on\\|off]` | Toggle a neutral system prompt without product identity (saved) |\n| `/interface [<n> <on\\|off>]`, `/access [<interface> <ipv4> <on\\|off>]` | Network interfaces and device access |\n| `/agent-permissions` | Show or change Files, Web and Usage defaults, maximums, approved links and isolation backend |\n| `/worktrees`, `/worktrees "<directory>"`, `/worktrees project "<directory>"` | Show the global worktree directory, or set a global or project directory |\n| `/widget <id> [n]` | Browse a widget fullscreen in the terminal; `n` starts at a one-based item number |\n| `/regenerate` | Replace the last assistant response without undoing file edits |\n| `/exec` | Send one user message and run a turn (`/exec "prompt with spaces"`) |\n| `/research` | Start or manage asynchronous deep research jobs and their HTML reports |\n| `/models`, `/onboard` | Switch model; rerun setup wizard |\n| `/docs` | Search embedded Solomon docs (`/docs <query>`); keeps `/docs …` visible in chat |\n| `/mcp`, `/integrations` | List MCP servers; Cursor sidecar health and URL |\n| `/cursortools` | Confirm deprecated Cursor native tools stay off — only after `/connect` → Cursor API |\n| `/reasoning`, `/thinking` | Main-chat reasoning effort (`none`, `low`, `medium`, `high`, `xhigh`/Extra high, `max`); streamed reasoning preview |\n| `/reasoning subagent [level\\|reset]` | Show the subagent default, save a level (e.g. `high`), or restore the built-in default (`none`). `sub` is an alias. |\n| `/agents` | Show the global active-agent tree and control project subagents |\n| `/log`, `/stats`, `/max_response`, `/timeout` | Log verbosity; token footer; output cap; subagent minutes |\n| `/name`, `/language` | User name and reply language in system prompt (saved) |\n| `/fast` | Cursor fast mode when supported by the active provider (saved) |\n| `/testweb` | Test web search config (OK / NOT OK + DuckDuckGo fallback) |\n| `/cleansessioncache` | Drop broken pasted PNG paths; strip orphaned `[img-*]` from transcript |\n| `/terminal` | Shell-first input: plain lines = shell; `!…` = AI message |\n| `/rebuild [directory] [--now]`, `/rebuild status`, `/rebuild history` | Development builds: compile and install Solomon from a source checkout, then restart it once running chats finish ([details](../development/building-and-releases.md#rebuild-from-inside-solomon)) |\n| `/version`, `/update`, `/upgrade`, `/autoupdate`, `/autoupgrade`, `/nightly` | Version; check releases and refresh banner; install update together with an outdated `solomonh` helper, or only the newest helper revision when Solomon is current; toggle automatic downloads and installs (with both on, the daemon waits until chats, agents and terminal commands are idle before installing; `/autoupdate helper on|off` sets `helper_update`); switch the nightly channel |\n| `/license list`, `/license <name>` (alias `/licenses`) | List the projects Solomon uses directly, or print the license of one project. The name can be partial (`/license headroom`, `/license openai-go`). In the GUI the command opens Settings → Licenses |\n| `/configbackup` | Copy `config.toml` to `~/.solomon/backup/config.toml.<isodate>.bak` |\n| `/clear`, `/exit`, `/quit` | Clear terminal; exit REPL with resume hint |\n\nFull behaviour (rules vs `AGENTS.md`, subdirectory activation, truncation): [Project instructions](project-instructions.md).\n\nAutomatic updates are off by default. `/autoupdate on` enables background downloads; installation is also enabled unless `/autoupgrade off` is saved. Use `/nightly on` to select the nightly channel and install a newer nightly when available. `/nightly off` returns to stable without downgrading the installed build. The same controls are in **Settings → General**.\n\n### Startup connectivity notice\n\nAfter the welcome banner, Solomon runs a short HTTP(S) reachability check in the background (skipped when onboarding is required). If the network looks offline, a single system notice lists affected remote features (web search, remote MCP servers, remote providers) instead of separate catalog errors. The notice appears when the prompt is ready; typing can interrupt the wait. After an offline startup, the first `/models` refetches provider catalogs once connectivity returns.\n\nSlash commands persist many settings to `config.toml` (for example `/name` → `user_name`, `/language` → `response_language`, `/stats` → `show_usage_stats`, `/fast` → `fast_mode`, `/cursortools` → forces `cursor_internal_tools = false`, `/autoupdate` → `autoupdate`, `/autoupdate helper` → `helper_update`). Field mapping: [Configuration](configuration.md#repl-slash-commands-and-config-fields). `/export` reads `[export].path` but does not write config.\n\n### `/agents` — global active-agent tree\n\n`/agents` shows the global Active Agents tree from the daemon, across all projects. Each line contains `<id> <model> (<reasoning> <fast>) in <folder> <intent>`, with nested subagents indented below their parent. Fast mode uses a yellow lightning symbol in UTF-8 terminals, with `fast=on` as the ASCII fallback; disabled and unknown states use `fast=off` and `fast=?`. Color-disable settings remain respected. Unknown execution metadata is shown explicitly. Control actions still target persisted subagent sessions in the current project.\n\n| Invocation | Behavior |\n|------------|----------|\n| `/agents` | Show the global active-agent tree |\n| `/agents resume <id\\|title>` | Resume a non-running session in the background; the stored transcript is continued |\n| `/agents stop <id\\|title>` | Stop the live run, persist it as `paused`, and keep it resumable |\n| `/agents cancel <id\\|title>` | Stop the live run and persist it as `cancelled`; the transcript remains on disk |\n\n`stop` and `cancel` interrupt the active context and wait for it to finish before writing the final status. A control command may take up to ten seconds while a provider request is being cancelled. `resume` starts asynchronously and prints the new background run information.\n\nThe `/agents` command controls sessions created by the native `subagent` tool. It does not expose a separate foreground viewer: to continue a session with a new task, use the native tool with `resume: "<subchatId>"` and `task`, optionally adding `interrupt: true` when the resumed session is still active.\n\nSubagent status values are `running`, `queued`, `paused`, `done`, and `cancelled`. A timed-out or failed run is saved as `paused` so it can be resumed. Subagents cannot be persisted from an ephemeral parent session (`solomon temp exec` or `/temp`).\n\n### `/research`\n\nDeep research runs in the background for the current persisted project. It\nperforms iterative web search and page extraction, then writes an HTML report.\nThe initial command returns a job id; progress is printed asynchronously and\ncan be inspected at any time. The command accepts a job id, slug, or\ncase-insensitive title.\n\n| Invocation | Behavior |\n|------------|----------|\n| `/research` or `/research list` | List project jobs, status, progress, statistics, and report paths |\n| `/research <query>` | Start a new research job |\n| `/research status <id\\|title>` | Show phase, rounds, source statistics, URL issues, and report path |\n| `/research stop <id\\|title>` | Request cancellation of a running job (`cancel` is an alias) |\n| `/research delete <id\\|title>` | Delete the stored job record and its HTML report (`remove` / `rm` are aliases) |\n| `/research resume <id\\|title>` | Continue a paused job (`continue` is an alias) |\n\nResearch is unavailable for ephemeral `/temp` sessions. A paused job keeps its\nplan, findings, queries, fetched URLs, and URL-attempt metadata so it can be\nresumed. The GUI exposes the same project jobs in its Deep research panel and\nopens completed reports. Configuration: [Deep research](configuration.md#deep-research).\n\n### `/export` chat transcript\n\nExport a readable markdown copy of a chat session. The command **requires** a target; omitting arguments returns a usage error. Quote a title containing spaces: `/export "My chat title"`.\n\n| Invocation | Source session |\n|------------|----------------|\n| `/export current` | Active REPL session (including ephemeral `/temp` chats in memory) |\n| `/export last` | Latest saved chat with a user message (same resolution as `/resume last`) |\n| `/export <id\\|title>` | Load by chat id or title from disk (does not switch the REPL session) |\n\n**Output path:** `{export_root}/{YYYY-MM-DD}/{basename}.md`\n\n| Setting | Export root |\n|---------|-------------|\n| Default | `~/.solomon/exported/` |\n| `[export].path` in `config.toml` | Absolute directory; same `{date}/{basename}.md` layout underneath |\n\nSolomon always prints the **absolute path** of the written file. When the default root is used, the file metadata header marks the export root with `(default)`. Dates use UTC.\n\n**Basename rules:**\n\n- Slug of the chat title (lowercase, `-` separators, non-alphanumeric stripped, max 80 characters)\n- Empty title → chat id (or placeholder id for unsaved chats)\n- Re-export the same chat on the same day → suffix `-1`, `-2`, … (counter starts at `1`)\n- `/export last` fails with an explicit error if any `{basename}*.md` already exists for that chat **today** (including suffixed names)\n\n**Markdown contents:**\n\n- Header with available metadata (title, export time, chat id, project, provider, model, mode, timestamps, message count, ephemeral flag, export root)\n- Full readable transcript: user and assistant text, reasoning (blockquote), tool call/result lines, checkpoint tags — no ANSI colors\n- Image placeholders (`[img-N]`) preserved in the body; a trailing `## Images` section maps each placeholder to `data:image/…;base64,…`\n\nImplementation: [`export.go`](../../internal/agent/commands/export.go), [`export_transcript.go`](../../internal/agent/commands/export_transcript.go). Config: [Configuration — `[export]`](configuration.md#export-chat-markdown-exports).\n\n### `/btw` side questions\n\nWhile the assistant is streaming in the interactive REPL, press `/` to open a temporary `/btw ` prompt. Solomon pauses visible main-stream output, prints a side-question separator, lets you edit the `/btw` line with the normal multiline editor, then streams a one-shot answer. The main assistant turn keeps running in the background; after the `/btw` answer finishes, Solomon waits briefly before dumping the buffered main output and resuming normal streaming.\n\n`/btw` uses the conversation context up to the latest complete turn and a dedicated no-tools system prompt. The side question and answer are not persisted, do not appear in saved transcripts, and are not restored when the chat is reloaded. If `/btw` was opened accidentally, delete the line and submit/cancel to resume the main stream.\n\n### Installing skills\n\nSolomon copies installed skills into one of three **scopes** (optional last argument; default **`global`**):\n\n| Scope | Storage | Visible when |\n| ----- | ------- | ------------ |\n| `global` | `~/.solomon/skills/` | Any project (default) |\n| `project` | `~/.solomon/projects/<project-id>/skills/` | Registered cwd tree for that project id |\n| `local` | `<workspace>/.solomon/skills/` | This workspace only |\n\n**skills.sh** — paste the catalog URL directly (no `skill` prefix before the URL):\n\n```text\n/add https://skills.sh/anthropics/skills/prd\n/add https://skills.sh/anthropics/skills/prd project\n```\n\n`https://www.skills.sh/...` is accepted. Solomon runs `npx --yes skills add -g <repo> --skill <pkg> -y -a cursor`, stages under `~/.agents/skills/`, then copies into the chosen scope. The npm CLI may also create `.agents/` and `skills-lock.json` in the project cwd; Solomon removes newly created artifacts after a successful install, preserving an existing lock file and unrelated entries in an existing `.agents/` (local skills live under `.solomon/skills/`, which is left intact).\n\n**npx** — explicit install command (same validation as CLI `solomon add`):\n\n```text\n/add npx --yes skills add anthropics/skills --skill prd\n/add npx --yes skills add anthropics/skills --skill prd local\n```\n\n**Local or remote SKILL.md**:\n\n```text\n/add skill ./path/to/SKILL.md\n/add skill https://example.com/SKILL.md "My Skill" project\n```\n\nList installed skills with `/skills` (sections Local → Project → Global); inactive skills remain listed but are excluded from discovery. Use `/deactivate skill <name>` and `/activate skill <name>` to toggle them; specify `--scope global|project|local` if the name is ambiguous. Permanently remove a skill with `/remove skill <name>`. Paths and registry: [Data layout — Skills](data-layout.md#skills).\n\n### Skill install safety checks\n\nFor `/add npx ...` (and the equivalent `npm exec ...`) Solomon validates the resulting install command before execution.\n\nAllowed shape:\n\n- `npx ... skills add <owner/repo|https://github.com/...> [--skill <pkg>] [--yes|-y]`\n- `npm exec ... skills add <owner/repo|https://github.com/...> [--skill <pkg>] [--yes|-y]`\n\nSolomon adds missing `-g`, `-y`, and `-a cursor` flags for staging under `~/.agents/skills/`. An explicit `-a` / `--agent` value is preserved. These skills CLI flags do not select Solomon\'s storage scope; use the final `global|project|local` argument for that.\n\nRejected examples include:\n\n- other packages instead of `skills`\n- subcommands other than `add`\n- extra unsupported flags\n- shell metacharacters such as `&&`, `;`, pipes, redirects, backticks, or `$()`\n\nIf validation fails, `/add` returns the original error plus a hint telling you to use only `npx ... skills add ...` or `npm exec ... skills add ...`.\n\n### Forced skill syntax: `/skill:<name> [request]`\n\nUse `/skill:<name>` to force one installed skill into the next model turn without relying on the model to call `loadSkill` itself.\n\n| Example | Effect |\n| ------- | ------ |\n| `/skill:PRD Review` | Sends a structured prompt that embeds the resolved `PRD Review` skill body and asks the model to apply it now |\n| `/skill:PRD Review analyze this diff` | Embeds the resolved skill body and appends `analyze this diff` as the user request for the same turn |\n\nNotes:\n\n- Skill names may contain spaces and do **not** require quotes.\n- If multiple installed skills share a prefix, Solomon picks the longest matching name.\n- The chat transcript keeps the visible user message as `/skill:<name> ...`, while the API request uses the expanded skill body internally.\n- If no installed skill matches, Solomon returns `skill not found: "..." (try /skills)`.\n\n### `/legacytools`\n\nPersists to `[tools]` in `config.toml` (global, not per session).\n\n| Invocation | Result |\n|------------|--------|\n| `/legacytools on` | `legacy tools: ON, force: OFF` — model may use `<tool_calls>` XML; native API tools stay available |\n| `/legacytools off` | Both legacy and force off |\n| `/legacytools force on` | `legacy tools: ON, force: ON` — native API tools disabled; model must use XML |\n| `/legacytools force off` | Force off; legacy setting unchanged |\n\nUseful for text-only or unreliable native function-calling backends. Details: [Configuration — `[tools]`](configuration.md#tools-legacy-xml-tool-calling), [Agent turn pipeline](../architecture/agent-turn-pipeline.md#legacy-xml-tool-calling).\n\n### `/cursortools`\n\n**Deprecated.** Cursor built-in tools (Read, Shell, Edit, …) no longer run on your project. Solomon registers native tools (`orchestrate`, `searchTools`, `searchSkill`, `loadSkill`, …) with the Cursor SDK and executes them in Go.\n\nThe command appears in `/help`, tab completion, and dispatch **only after** Cursor API is configured.\n\n| Invocation | Result |\n|------------|--------|\n| `/cursortools on` | Error — deprecated; use `orchestrate`, `searchTools`, `searchSkill`, `loadSkill` |\n| `/cursortools off` or `/cursortools` | `cursor native tools: deprecated and disabled` — persists `cursor_internal_tools = false`, restarts sidecar |\n\nDetails: [Configuration — Cursor integration](configuration.md#cursor-integration-tool-execution), [Cursor integration (architecture)](../architecture/cursor-integration.md).\n\nImplementation: [Skills and slash](../architecture/skills-and-slash.md).\n\n## See also\n\n- [Installation and PATH](installation.md)\n- [Configuration](configuration.md)\n- [Project instructions](project-instructions.md)\n- [Terminal setup](terminal-setup.md)\n- [Data layout](data-layout.md)\n- [Runtime and REPL](../architecture/runtime-and-repl.md)\n- [Plan vs build](../architecture/plan-vs-build.md)\n\n`/regenerate` rigenera la risposta all’ultimo messaggio utente mantenendo gli allegati e il contesto precedente. Nel terminale pulisce lo schermo e ristampa la conversazione. Nella GUI è disponibile anche dal tasto Resend tra elimina e copia dell’ultimo messaggio utente. La risposta precedente viene sostituita; eventuali modifiche ai file già effettuate non vengono annullate.\n'})))()}export{r as C,n as E,o as S,t as T,l as _,S as a,c as b,y as c,g as d,h as f,d as g,f as h,C as i,v as l,p as m,T as n,x as o,m as p,w as r,b as s,E as t,_ as u,u as v,i as w,a as x,s as y};