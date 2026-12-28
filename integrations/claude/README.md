<a id="claude-sidecar-blocked-capability-investigation"></a>

# Claude sidecar

## Status

Solomon starts this directory as a local OpenAI-compatible sidecar for the Claude Sub provider. Chat completion uses the official Agent SDK and the installed Claude CLI login. Like the Cursor sidecar, requests run concurrently and share no state: each conversation gets its own live SDK session (at most 8; idle sessions become eligible for removal after 30 minutes when another request arrives; a request that finds every session running or waiting on tool results waits up to two minutes for a slot, then reports a capacity error, and such sessions are never evicted to make room), and every request continues the session whose exact history it extends, so background title or subagent requests never disturb a chat waiting on tool results. History that no live session holds (a restarted sidecar, an edited or branched chat, a model switch) starts a new session with the transcript replayed as text in the first prompt, never through undocumented transcript records.

## Verified dependency

The only direct dependency is `@anthropic-ai/claude-agent-sdk` at exactly `0.3.357`, with a local package-lock. Its declared peer and optional packages are included in the lockfile. The package reports Claude Code `2.1.357`. Node.js 22.18 or newer is required by this sidecar. Capability tests check the installed version and public entrypoints without authenticated inference.

## Public-interface evidence

See `node_modules/@anthropic-ai/claude-agent-sdk/sdk.d.ts`:

- `query`: accepts `string | AsyncIterable<SDKUserMessage>`, not an arbitrary assistant/user conversation.
- `SDKUserMessage`: a user envelope; its documentation specifies an Anthropic user message. `message` uses the broader Messages API `MessageParam` type, but that alone does not document assistant-history injection into a user envelope. `shouldQuery: false` accumulates user input and merges it into the next querying user message; it is not an assistant-history import API.
- `Options.resume`: loads an existing Claude session. It does not import arbitrary OpenAI history, edits, truncations, or branches.
- `SessionStore.load`: requires entries deep-equal to previously appended records.
- `SessionStoreEntry`: explicitly describes the concrete transcript union as CLI-internal, not part of the SDK API; adapters must treat records as pass-through blobs. Synthesizing these records would rely on unsupported internal structures.
- `Options.tools: []`: disables built-in tools. `PreToolUse` exposes tool name, input and tool-use ID and supports permission denial. `createSdkMcpServer` supports SDK-hosted custom tools. These capabilities can intercept new calls, but do not resolve arbitrary history restoration.
- `Query.close()` terminates the CLI and cleans up pending requests and MCP transports.

SDK-hosted MCP handlers remain pending while Solomon approves and executes its tools. The runner returns their calls as OpenAI tool calls, then resolves the handlers with the next request's tool results. Built-in CLI tools, skills and settings sources are disabled. History that cannot continue a live session is replayed as a prompt, not imported as SDK transcript records. Base64 PNG, JPEG, GIF and WebP images are preserved; images sent after tool results are folded into the last result.

## CLI and cleanup

The Go parent prefers an existing `claude` executable on PATH or in common user installation directories. Otherwise it uses the SDK's official platform CLI under `node_modules`, including the musl package on musl Linux. It passes the selected path through `pathToClaudeCodeExecutable`. It does not install a global CLI or remove existing CLI installations or authentication directories.

Sources come from `SOLOMON_CLAUDE_SIDECAR_DIR`, a nearby repository checkout, or the embedded copy extracted to `~/.solomon/integrations/claude` (`SOLOMON_HOME` overrides the home). The parent runs locked `npm ci --no-audit --no-fund` when the package hash changes or the SDK is missing. This runtime cache persists across exits. Closing the parent's stdin pipe makes the sidecar close its SDK sessions and exit.

## Protocol and launch environment

The Go parent launches `node --experimental-strip-types src/index.ts`. It sets `SOLOMON_CLAUDE_TOKEN`, `SOLOMON_CLAUDE_PORT=0`, `SOLOMON_CLAUDE_CWD` and `SOLOMON_CLAUDE_EXECUTABLE`. The server binds to `127.0.0.1`, chooses a free port and prints a JSON ready line containing `port` and `baseURL`. All routes require the separate localhost bearer token. The parent removes Anthropic API credentials and `CLAUDE_CODE_OAUTH_TOKEN` from the child environment so the CLI uses its own subscription login.

Routes are `GET /health`, `GET /v1/models` (also `/models`), `GET /v1/usage`, and `POST /v1/chat/completions` (also `/chat/completions`). Completions support JSON and SSE, tool calls, usage, `reasoning_effort` and `max_completion_tokens`. Request bodies are limited to 64,000,000 bytes. Disconnecting an unfinished response cancels its request. SSE sends empty keepalive chunks every 10 seconds while waiting for SDK output; text arrives in whole assistant-message blocks, not token deltas.

Rate limits return HTTP 429 and capacity errors return HTTP 503 before headers are sent; after streaming starts, errors are sent in the SSE body. Model discovery reports SDK model IDs and reasoning levels. Plan usage comes from the SDK's experimental usage API, not an inference request.

## Verification

Run `npm ci` followed by `npm test` in this directory using Node 22.18 or newer with TypeScript stripping. Tests cover dependency capabilities, history and image conversion, session admission and cancellation, HTTP authentication, JSON and SSE responses, limits, reasoning and usage. HTTP tests use fake runners; they are not authenticated inference or end-to-end Solomon-loop tests. `npm ci` installs the same approved dependency graph and may download the official platform CLI.
