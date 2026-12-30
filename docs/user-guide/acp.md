# Agent Client Protocol

Run `solomon acp` to serve stable ACP v1 over stdio. Messages use newline-delimited JSON-RPC 2.0; stdout is reserved for the protocol and diagnostics go to stderr. The command relays messages to the ACP server in the Solomon daemon, which it starts when needed. After a daemon restart, sessions resume with the next message. Tools see the environment of the daemon, not of the editor. Configure T3 Code with executable `solomon` and arguments `["acp"]`.

## Supported agent methods

| Method | Behavior |
| --- | --- |
| `initialize` | Negotiate v1 and advertise implemented capabilities |
| `session/new` | Initialize a provider and an independent conversation at the requested absolute working directory |
| `session/prompt` | Process text, images, resource links, and embedded resources; stream messages, thoughts, tool calls and results |
| `session/cancel` | Cancel processing |
| `$/cancel_request` | Cancel an in-flight request by its request ID |
| `session/load` | Restore saved context and replay user messages and agent updates before responding |
| `session/resume` | Restore saved context without replaying updates |
| `session/list` | List saved sessions, optionally filtered by working directory, with pagination |
| `session/close` | Cancel active work and release runtime resources while preserving saved history |
| `session/delete` | Remove a saved conversation from the session history |
| `session/set_mode` | Select Code or Chat mode |
| `session/set_model` | Select a provider/model without changing global configuration |
| `session/set_config_option` | Select a mode, model, reasoning effort, fast mode, or permission level for this conversation |

The initial session response includes modes and configuration selectors. The adapter discovers the catalogues of configured providers during session setup, with a five-second discovery budget. The active model and configured recent models remain available if a provider cannot be queried. Models are exposed through both `configOptions` and the legacy `models` session field; explicit model selection accepts `provider/model`. Reasoning values are `none`, `minimal`, `low`, `medium`, `high`, `xhigh`, and `max`; individual providers may impose narrower limits. Model finish reasons are mapped to ACP completion, token-limit, and refusal stop reasons.

## Tools and MCP

Code mode uses Solomon's agent tool set. Command execution is available through `sdk.Shell` inside `orchestrate`, with results in the orchestration result. When Web or Usage requires a decision, ACP sends `session/request_permission` to the client. A declined or unanswered request does not authorize the action. Chat mode selects Solomon's chat tool set. The client changes the mode with `session/set_mode` or the `mode` option; `/agent` and `/chat` also change it.

Client-supplied MCP servers support stdio, streamable HTTP, and SSE. Their environment variables and headers are forwarded. Client definitions replace local definitions with the same name. Invalid definitions or client servers that fail to connect fail session creation instead of being silently ignored.

Filesystem access and command execution use Solomon's native tools. ACP's `fs/*` and `terminal/*` methods belong to the client API and are not agent methods that Solomon must expose. The adapter does not require these optional client capabilities.

## Persistence and boundaries

Conversations, provider/model selection, reasoning settings, mode, and replay history are stored in the database `$SOLOMON_HOME/data.db` (normally `~/.solomon/data.db`), written atomically and created with owner-only permissions. `acp/sessions` holds the session locks and any older JSON sessions, which remain readable. Images and binary attachments are stored under `acp/attachments`; the copies used for replay are under `media/chat-snapshots`. Authentication uses existing Solomon provider credentials; missing configuration returns ACP's authentication-required error. No separate ACP login/logout method is advertised.

Each conversation has its own context and working directory, and different sessions can run prompts at the same time. Transport errors are reported and disconnecting cancels active work.

Audio prompts are not advertised because Solomon's completion backend has no audio input path. Additional workspace roots and elicitation are likewise not advertised. Unknown methods return method-not-found; malformed requests, unsupported content, and invalid configuration values return protocol errors. ACP v2 is a draft and is not negotiated.

Specification: https://agentclientprotocol.com/protocol/v1/overview

## Branding

The classic Solomon crown is supplied without a background in `initialize.result.agentInfo._meta["solomon/branding"].icons`. The icon descriptor includes a self-contained PNG data URI, MIME type, and size; it needs no server or local path on the client. This is an implementation extension through ACP v1's `_meta` mechanism, not a standard icon field. Clients must explicitly support this extension to display it.

`solomon acp --icon` exports the transparent SVG to stdout. The same vector asset is available at `site/assets/mark.svg`. The existing application icons retain their backgrounds. T3 Code currently ignores branding supplied by local ACP agents, so these Solomon-side changes alone do not replace its generic ACP icon.

ACP keeps its default model and the reasoning and fast-mode preference of each model in `$SOLOMON_HOME/surfaces/acp.toml`, separate from the GUI, the terminal, and `exec`. The file is created from the global selection the first time ACP is used; after that, changes on either side do not affect the other. Edit `provider` and `model` there to change the model of new sessions. If its provider is removed, the file is created again from the global selection. Reasoning changes update the ACP preference of the selected provider/model. Switching models restores that model's ACP preference and updates the client selector. Environment-only providers retain preferences in the ACP session snapshot. ACP exposes per-model reasoning levels when known, otherwise the classic fallback; an unset effort resolves to an allowed level.

Reasoning capabilities are discovered automatically from model catalogue responses without a per-provider opt-in. The shared decoder accepts Codex supported_reasoning_levels, Anthropic capabilities.effort, OpenRouter reasoning.supported_efforts, and Cursor parameter definitions. Claude subscription discovery preserves the official SDK supportedEffortLevels; Cursor subscription discovery also reads declared level variants. Missing or unusable metadata remains unknown rather than implying support for every effort.

ACP and the GUI expose only declared levels for known models, including minimal where supported. Models explicitly lacking configurable effort have no reasoning slider or ACP effort option. Unknown models retain none, low, medium, high, xhigh, and max; their label includes (reasoning levels unknown), highlighted in red in Solomon's GUI. ACP clients control their own label styling. Switching models resolves an incompatible saved selection to an allowed provider default, medium when allowed, or the first available level. Provider default remains absent from the selector.

## Fast mode

The `fast` option uses ACP's `speed` category and appears only when the active provider and model support fast mode: ChatGPT, Claude, and Cursor subscriptions, plus Cursor API. Clients that advertise `session.configOptions.boolean` receive a boolean option; other clients receive a select with `off` and `on`. Fast mode defaults to on, as in the other Solomon interfaces.

Changes apply to the conversation and update the ACP preference for the selected provider/model without changing its reasoning effort. Switching models restores that model's preference and updates the option list. Environment-only providers keep the preference in the session snapshot.

## Permissions

The `files`, `web`, and `usage` options set the access levels of the conversation. They use the custom `_permissions` category and list only levels up to the maximum authorized by the installed policy; higher levels are rejected. Choosing the policy default makes the conversation follow that default. The choice is saved with the session. If the client supplied no MCP servers, changing a level restarts the locally configured ones.

## Usage and cost

After each model response, Solomon sends `usage_update` with the tokens in context and the context window of the model. If the window is unknown, the compaction threshold is used. The cumulative session cost in USD, including subagents and summaries, is present only when the provider reports it.

## Plans

Changes to the active plan are sent after tool calls and slash commands. Clients that advertise the `plan` capability receive `plan_update` and `plan_removed`; other clients receive the standard `plan` update, with an empty list when the plan is removed.

## Slash commands

Solomon advertises its slash commands and installed skills through `available_commands_update`; `/help` lists them. Send a command as the prompt text. Command output arrives as agent messages without entering the model context, while a skill starts a normal agent turn; confirmations use `session/request_permission`. `/models <provider/model>` switches only the current conversation. Commands that change saved settings update the global configuration without changing the globally selected model.

`/btw` runs as a normal prompt, so it is available only when the session is idle. These commands are not available through ACP:

- `/clear`, `/new`, `/temp`, `/resume`, `/exit`, and `/quit`: the client manages conversations.
- `/password`: it needs the hidden input of the terminal.
- `/connect`, `/disconnect`, `/onboard`, `/upgrade`, and `/nightly`: run them in the Solomon terminal.
