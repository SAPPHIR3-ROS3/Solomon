<a id="claude-sidecar-blocked-capability-investigation"></a>

# Claude sidecar

## Status

Solomon starts this directory as a local OpenAI-compatible sidecar for the Claude Sub provider. Chat completion uses the official Agent SDK and the installed Claude CLI login. Each chat and subagent has its own Claude process; a request without `solomon_session`, such as a title, uses one that ends with its answer.

## Processes and saved sessions

- **Life:** the process of a chat stays open for 60 seconds after the last activity ([`chats.ts`](src/chats.ts)). Generating an answer and running a tool are activity, however long they take. The time starts when an answer is complete, or when Solomon announces that the turn ended while tool calls were open. A cancelled request, a failed one, or a change of model, effort, instructions or tools kills the process at once, and its transcript is removed only after it exited.
- **Tools:** the MCP handlers wait for the results that Solomon sends in the next request and match them by tool-use ID. All the calls of one Claude message are returned together, when the message is complete. Notices such as `[run-completed]` and user messages enter the input stream before the results; images read by tools join the last result. A result can have up to 500,000 characters; above that, Claude Code saves it to a file that Claude cannot read here.
- **Saved session:** the last chunk of a complete answer carries a new `solomon_session`, an opaque compressed value with the transcript of the Claude CLI and a digest of the history that it answers ([`snapshot.ts`](src/snapshot.ts)). Solomon keeps it in its database. When the process is gone, the sidecar puts the transcript back where the CLI looks for it, resumes the session by ID, and deletes the file when the process ends. A sidecar that is killed cannot delete its files; the next one removes them after a day, recognizing its own session IDs. The transcript is never edited, so the prompt cache and the reasoning survive.
- **Interrupted turns:** the messages that the saved session does not contain, for example tool calls that were stopped, are added to the next prompt as text.
- **Replay:** a history that does not match the digest (an edited or branched chat), a missing session, or one that the CLI cannot resume starts a new session, with the whole chat as text in the first prompt.

The prompt cache lasts one hour while the subscription is within its limits, and five minutes on usage credits ([Claude Code documentation](https://code.claude.com/docs/en/prompt-caching)). It does not depend on the process.

## Communication with Solomon

- **Sidecar to Solomon:** after the ready line, every line on stdout is a JSON message with `level`, `event` and fields. Solomon writes it to its own log as `Claude sidecar: <event>`: processes opened (and from what) and closed (with the reason, and the error if any), tool waits, queue waits, turn ends and failures. `chat` is the first 12 characters of the chat ID, as in the rest of the log. Unexpected output on stderr is stored with source `claude-sidecar`.
- **Solomon to sidecar:** `POST /v1/conversations/end` with `conversation` and `reason` (`finished`, `stopped` or `failed`) at the end of every turn. Disconnecting cancels a request. Closing stdin or sending SIGTERM stops the sidecar, which ends its processes and removes their transcripts.
- **Suggestions:** a request with `solomon_suggestions` opens the process with the SDK option `promptSuggestions`. `GET /v1/conversations/suggestion?conversation=<chat>` waits for the `prompt_suggestion` message that follows an answer, and returns an empty text if the chat is not idle, if its process closes or if a new request starts.
- **Failures:** each request goes to the sidecar that is running; if it stopped, Solomon logs its exit, starts another one, and the chats continue from their saved sessions.

## Limit and queue

There is no fixed number of processes. Every two seconds the sidecar measures the CPU and memory of the computer ([`resources.ts`](src/resources.ts)), and it reserves one core and 256 MiB for each process that is still starting. While either is at 80% or more, every request waits in arrival order, without a time limit; tool results wait too, and Claude only sees a slow tool. Idle processes close immediately, while those that wait for tools stay open. If no request is running, the first one is admitted anyway, so other programs cannot block the queue. On macOS, memory comes from `kern.memorystatus_level`, because the free memory that Node reports there excludes reclaimable memory.

Streaming requests receive `solomon_queue` with the position and the busy resources; position 0 means admitted.

## Verified dependency

The only direct dependency is `@anthropic-ai/claude-agent-sdk` at exactly `0.3.358`, with a local package-lock. Its declared peer and optional packages are included in the lockfile. The package reports Claude Code `2.1.358`. Node.js 22.18 or newer is required by this sidecar. Capability tests check the installed version and public entrypoints without authenticated inference.

## Public-interface evidence

See `node_modules/@anthropic-ai/claude-agent-sdk/sdk.d.ts`:

- `query`: accepts `string | AsyncIterable<SDKUserMessage>`, not an arbitrary assistant/user conversation.
- `SDKUserMessage`: a user envelope; its documentation specifies an Anthropic user message. `message` uses the broader Messages API `MessageParam` type, but that alone does not document assistant-history injection into a user envelope. `shouldQuery: false` accumulates user input and merges it into the next querying user message; it is not an assistant-history import API.
- `Options.resume`: loads an existing Claude session. It does not import arbitrary OpenAI history, edits, truncations, or branches.
- `SessionStore.load`: requires entries deep-equal to previously appended records.
- `SessionStoreEntry`: explicitly describes the concrete transcript union as CLI-internal, not part of the SDK API; adapters must treat records as pass-through blobs. The sidecar does not use `sessionStore`: it resumes in a temporary configuration directory with a copy of the login that has no refresh token, so it would stop working when the access token expires.
- `Options.tools: []`: disables built-in tools. `PreToolUse` exposes tool name, input and tool-use ID and supports permission denial. `createSdkMcpServer` supports SDK-hosted custom tools. These capabilities can intercept new calls, but do not resolve arbitrary history restoration.
- `Query.close()` terminates the CLI and cleans up pending requests and MCP transports.

Built-in CLI tools, skills, settings sources and claude.ai connectors are disabled. Base64 PNG, JPEG, GIF and WebP images are preserved.

## CLI and cleanup

The Go parent prefers an existing `claude` executable on PATH or in common user installation directories. Otherwise it uses the SDK's official platform CLI under `node_modules`, including the musl package on musl Linux. It passes the selected path through `pathToClaudeCodeExecutable`. It does not install a global CLI or remove existing CLI installations or authentication directories.

Sources come from `SOLOMON_CLAUDE_SIDECAR_DIR`, a nearby repository checkout, or the embedded copy extracted to `~/.solomon/integrations/claude` (`SOLOMON_HOME` overrides the home). The parent runs locked `npm ci --no-audit --no-fund` when the package hash changes or the SDK is missing. This runtime cache persists across exits. The parent closes the stdin pipe to stop the sidecar, and kills it only if it does not exit within five seconds.

## Protocol and launch environment

The Go parent launches `node --experimental-strip-types src/index.ts`. It sets `SOLOMON_CLAUDE_TOKEN`, `SOLOMON_CLAUDE_PORT=0`, `SOLOMON_CLAUDE_CWD` and `SOLOMON_CLAUDE_EXECUTABLE`. The server binds to `127.0.0.1`, chooses a free port and prints a JSON ready line containing `port` and `baseURL`. All routes require the separate localhost bearer token. The parent removes Anthropic API credentials and `CLAUDE_CODE_OAUTH_TOKEN` from the child environment so the CLI uses its own subscription login.

Routes are `GET /health`, `GET /v1/models` (also `/models`), `GET /v1/usage`, `GET /v1/conversations/suggestion`, `POST /v1/chat/completions` (also `/chat/completions`) and `POST /v1/conversations/end`. `prompt_cache_key` names the conversation. Completions support JSON and SSE, tool calls, usage, `reasoning_effort` and `max_completion_tokens`. Request bodies are limited to 64,000,000 bytes. Disconnecting an unfinished response cancels its request. SSE sends empty keepalive chunks every 10 seconds while waiting for SDK output; text arrives in whole assistant-message blocks, not token deltas.

Rate limits return HTTP 429 and a sidecar that is shutting down returns HTTP 503 before headers are sent; after streaming starts, errors are sent in the SSE body. Model discovery reports SDK model IDs and reasoning levels. Plan usage comes from the SDK's experimental usage API, not an inference request.

## Verification

Run `npm ci` followed by `npm test` in this directory using Node 22.18 or newer with TypeScript stripping. Tests cover dependency capabilities, history and image conversion, process life, saved sessions, admission and cancellation, HTTP authentication, JSON and SSE responses, limits, reasoning and usage. HTTP tests use fake runners; they are not authenticated inference or end-to-end Solomon-loop tests. `npm ci` installs the same approved dependency graph and may download the official platform CLI.
