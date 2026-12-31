# LLM layer

## Purpose

Translate `chatstore` messages into provider API requests, stream assistant output to the terminal, collect usage, handle reasoning streams, and enforce stream integrity where applicable.

## Provider backends

| Protocol | Implementation | API surface |
|----------|----------------|-------------|
| `openai` (default) | `OpenAIBackend` | OpenAI Chat Completions (`openai-go`) |
| `anthropic` | `AnthropicBackend` | Anthropic Messages API (`anthropic-sdk-go`) |

Runtime holds `CompletionBackend` (`NewCompletionBackend` in [`internal/llm/factory.go`](../../internal/llm/factory.go)). OpenAI-compatible and ChatGPT Sub providers use `openai`; Anthropic Compatible API providers use `anthropic`. Claude Sub uses the OpenAI adapter to talk to its local sidecar.

## Model discovery

Model selection uses live provider catalogs. OpenAI-compatible providers use the standard models endpoint; Anthropic providers use the Anthropic models endpoint; ChatGPT Sub uses the Codex subscription models endpoint; Claude Sub asks the official Agent SDK through its sidecar; Cursor Sub queries the Cursor subscription catalog; and Cursor API uses the sidecar catalog. The daemon discovers and caches the catalogs ([`internal/catalog/`](../../internal/catalog/)) for the GUI, `/models`, ACP and role validation. `/models` loads them during startup, refreshes a provider when it is selected, and keeps successful provider results available when another provider cannot be reached.

Provider-specific filtering and ordering are applied before the ids reach the picker. Role validation uses the same provider listing path, so configured `[[roles.subagent]]` models must still be present in the provider’s current catalog.

## ChatGPT Sub (Codex OAuth)

Subscription providers use the OpenAI backend with Codex-oriented middleware instead of a static API key.

| Area | Path | Role |
|------|------|------|
| OAuth / PKCE | `internal/auth/openai/codex/oauth.go`, `pkce.go` | Browser login, token exchange, refresh |
| JWT / account | `internal/auth/openai/codex/jwt.go` | Parse account id from id_token |
| HTTP middleware | `internal/auth/openai/codex/chatgpt_middleware.go` | Attach bearer token, Codex headers |
| SSE transform | `internal/auth/openai/codex/chat/sse_*.go` | Stream shaping for subscription endpoint |
| Setup UX | `internal/providersetup/`, `commands/connect/` | `/connect` wizard and provider blocks in TOML |

Tokens are stored in the encrypted [vault](vault.md), or in `config.toml` where its service is not installed. Tests: [`test/provider_auth_test.go`](../../test/provider_auth_test.go), [`test/codex_upstream_error_test.go`](../../test/codex_upstream_error_test.go).

## Claude Sub and the Anthropic SDK

Claude Sub runs through the official Claude Agent SDK. [`internal/integrations/claude/`](../../internal/integrations/claude/) starts a local Node.js sidecar ([`integrations/claude/`](../../integrations/claude/)) that exposes an OpenAI-compatible endpoint with a random token, and Solomon executes the tools. An installed `claude` CLI is preferred to the one bundled with the SDK.

Each chat and subagent has its own Claude process, which closes after 60 seconds without activity; a running tool counts as activity. [`conversation.go`](../../internal/llm/conversation.go) sends the saved Claude session of the chat in `solomon_session` and stores the one that comes back in the `claude_session` table, or in memory for temporary chats. A closed process resumes from it.

Solomon and the sidecar tell each other what happens. The sidecar sends its events and errors on stdout, and [`channel.go`](../../internal/integrations/claude/channel.go) writes them to the daemon's log. At the end of every turn, also of subagents, `llm.EndTurn` tells the sidecar whether it finished, stopped or failed. Each request goes to the running sidecar, and starts another one if it exited.

Anthropic API keys use the official Go SDK (`github.com/anthropics/anthropic-sdk-go`, pinned in `go.mod`) for messages, SSE decoding and model discovery. [`internal/auth/anthropic/claude/client.go`](../../internal/auth/anthropic/claude/client.go) configures explicit credentials, API bases and HTTP error conversion. SDK environment credential defaults and SDK retries are disabled; Solomon supplies the credentials, sent as `x-api-key`, and owns retries.

The official CLI owns the Claude Sub login. `/connect` reuses an existing subscription login (`claude auth status`) or starts `claude auth login --claudeai`. Solomon removes Anthropic API credentials from the environment of the CLI and the sidecar, so they always use the subscription. Solomon never refreshes the CLI's tokens; it only reads the current one for the usage bars. The older browser login in `internal/auth/anthropic/claude/login.go` is called only by tests.

ChatGPT Sub uses its own OpenAI endpoints, client ID, scopes and fixed callback on port 1455. Its browser success page also waits for token exchange, validates state before errors, and closes the listener when the attempt ends. Both subscription setup flows save the provider before model discovery; catalog failures report that the connection was saved. Browser and TUI connections merge the provider into the latest config so settings changed during login survive.

ChatGPT Sub tokens are resolved before each inference/catalog request, including in a long-lived backend, by the shared subscription refresh coordinator. Refresh holds the shared config lock across rereading, rotating and saving the token, adopting credentials another process already renewed. Writes preserve the latest config rather than an old runtime snapshot. A rotation whose config write fails is retained in process memory for a persistence retry; restarting after such a failure may require `/connect` again.

With an API key, thinking and redacted-thinking blocks are stored as opaque provider JSON in `Message.AnthropicThinking`, separately from display text. Signatures and original thinking text survive persistence and are replayed before tool calls. Stream errors, malformed events and missing `message_stop` abort the turn; legacy XML early-stop remains intentional. Cache usage from `message_start` is retained when later deltas omit those fields.

Tests: [`test/claude_sidecar_test.go`](../../test/claude_sidecar_test.go), [`test/claude_session_test.go`](../../test/claude_session_test.go), [`test/claude_channel_test.go`](../../test/claude_channel_test.go). The sidecar's behavior and limits are described in [Claude sidecar](../../integrations/claude/README.md).

## Cursor Sub direct Agent connection

Cursor Sub uses a dedicated backend and talks to the subscription Agent service directly. It does not start or inspect Cursor CLI, Cursor desktop, or the Cursor API sidecar. Browser sign-in and token refresh live under `internal/auth/cursor/`; model listing and the streaming Agent transport use the same account session.

The backend maps Solomon turns, model parameters, images, tool schemas, prior assistant tool calls, and tool results into Cursor Agent requests. Agent events are mapped back to streamed content and reasoning, native tool calls, and usage. Solomon's regular turn loop executes each returned tool and submits its result in the next request. Requests containing tools are not automatically replayed after transport failure, avoiding duplicate side effects.

The transport resolves the Agent service URL through Cursor's server configuration endpoint and uses Connect over HTTP/2. The subscription API key is exchanged for a short-lived session token; refreshed credentials are persisted by the provider auth layer. A missing/expired login can be repaired with `/connect` → Cursor Sub.

| Area | Implementation |
|------|----------------|
| Browser login, refresh, model catalog, API key exchange | [`internal/auth/cursor/`](../../internal/auth/cursor/) |
| Agent Connect transport and compact wire decoder | [`agent.go`](../../internal/auth/cursor/agent.go), [`agent_wire.go`](../../internal/auth/cursor/agent_wire.go) |
| Native image tool | [`agent_image.go`](../../internal/auth/cursor/agent_image.go), [`cursor_image.go`](../../internal/llm/cursor_image.go) |
| Solomon completion adapter | [`cursor_sub.go`](../../internal/llm/cursor_sub.go), [`factory.go`](../../internal/llm/factory.go) |
| Provider setup and token persistence | [`run.go`](../../internal/providersetup/run.go), [`provider_auth.go`](../../internal/config/provider_auth.go) |

The Agent endpoint uses Protocol Buffers, but Solomon handles only the request and event fields its integration needs. A previous generated Go binding contained Cursor's much broader service schema and expanded into roughly 62,000 lines in one file. The current decoder reads the needed wire fields directly, skips unknown fields, and retains only the upstream license and notice; this keeps the endpoint integration small while allowing unrelated protocol additions to pass through.

Some Cursor models persist their final assistant message as a KV blob without sending text deltas. When a turn ends without streamed content, Solomon extracts text parts from the latest persisted assistant message and excludes reasoning parts.

Deterministic request, stream, tool, image, and auth tests run with `go test ./...`. Optional account-backed tests are gated by `SOLOMON_CURSOR_DIRECT_LIVE=1`; they require a configured Cursor Sub account. Grok text, tool continuation, image input, and Composer tool continuation have live coverage in [`test/cursor_agent_direct_live_test.go`](../../test/cursor_agent_direct_live_test.go), [`test/cursor_agent_tool_live_test.go`](../../test/cursor_agent_tool_live_test.go), and [`test/cursor_agent_image_live_test.go`](../../test/cursor_agent_image_live_test.go).

## Packages and files

| Package / file | Responsibility |
|----------------|----------------|
| `internal/llm/types_alias.go` | Re-exports `CompletionBackend`, `TurnRequest`, `ToolDef` from `apitype` |
| `internal/llm/apitype/backend.go` | Shared LLM protocol types and `CompletionBackend` interface |
| `internal/llm/openai_backend.go` | OpenAI adapter |
| `internal/llm/anthropic/` | Anthropic SDK adapter, mapper, stream and usage |
| `internal/auth/anthropic/claude/client.go` | Shared Anthropic SDK credentials, URL and error configuration |
| `internal/llm/stream/completion.go` | OpenAI completion streaming (`StreamText`, `StreamAssistantTurn`) |
| `internal/llm/stream/helpers.go` | Stream I/O helpers and chunk JSON parsers |
| `internal/llm/stream_api.go` | `llm` package facade over `stream` |
| `internal/llm/params.go` | `MessageParams`, images `[img-N]`, token display |
| `internal/llm/reasoning.go` | `MessagesForAPI` (reasoning only on last assistant) |
| `internal/llm/classify.go` | Error classification: retryable, permanent, HTTP status |
| `internal/llm/httpresilience.go` | Backoff, circuit breaker, HTTP client |
| `internal/llm/stream/integrity.go` | Detects answers that are cut, malformed or not a stream |
| `internal/llm/resilient_backend.go` | `ResilientBackend` decorator (retry full turn) |
| `internal/modelsapi/` | Provider model-list HTTP helpers and Anthropic model ordering |

Runtime wraps every `CompletionBackend` from `NewCompletionBackend` in `ResilientBackend`. OpenAI and Anthropic SDK retries are disabled (`WithMaxRetries(0)`); Solomon handles retries at turn level.

## API resilience

- **Retry:** Configurable attempts (default 6) for HTTP 408, 409, 425, 429 and 5xx (except 501 and 505) and for transient network errors. The full stream turn is retried. Without a configured `max_retries`, timeouts, silent streams, empty answers and local servers that refuse the connection stop after 3 attempts.
- **Partial answers:** Each retry calls `StreamOpts.OnRetry`: the REPL prints a line, machine mode emits `assistant_retry`, and the GUI discards the partial text and shows "reconnecting 2/6" with the reason. Writers with a `RestartStream` method forget the interrupted attempt. Cursor Sub runs can have side effects, so they are retried only if nothing was delivered yet (`KeepOutput`).
- **Queue:** When the CPU or memory is at 80% or more, the Claude sidecar queues every request, tool results included ([Claude sidecar](../../integrations/claude/README.md#limit-and-queue)). `StreamOpts.OnQueue` reports the position: the REPL prints it, machine mode emits `assistant_queued`, and the GUI shows "in queue 2".
- **Logs:** Retry and failure entries carry `chat`, the first 12 characters of the chat ID; chat run entries and the messages of the Claude sidecar use the same value.
- **Broken answers:** With the OpenAI protocol, an answer is complete only with a finish reason, usage or `[DONE]`. A connection closed earlier, a malformed chunk, an HTML page or an empty body with status 200, an error event and an empty completion are retried; error events that name a permanent cause are not.
- **Silence:** `stream_idle_timeout_sec` ends a response that sends no data (`networkhttp.IdleTransport`). The default is 5 minutes, or 30 for local hosts, which can read a long prompt in silence. Cursor Sub applies the same limit to its events and checks silent HTTP/2 connections with pings.
- **Slow first byte:** After a response-header timeout the next attempt gets twice the time, up to two minutes.
- **Offline:** If the attempts end and the computer has no internet, the turn waits up to `offline_wait_sec` for it to return, then gets a new set of attempts.
- **Backoff:** Exponential delay from `base_delay_ms` to `max_delay_ms`, optional jitter, honors `Retry-After` when present.
- **Circuit breaker:** After all retries fail for a request, the provider host (`base_url` host) is opened for `circuit_open_sec` (default 60s). The next turn still probes the API (half-open); a successful turn clears the open state immediately. Failed probes while open keep the circuit tripped until expiry or success.
- **Network diagnosis:** When the last attempt fails to find or reach a remote provider, [`internal/networkhealth/`](../../internal/networkhealth/) checks the internet connection with a TLS handshake to public DNS addresses, clears the DNS cache of the system, or queries its DNS servers without the cache where clearing needs administrator rights, and looks for the cause: hosts file, blocked name, DNS server down, proxy or refused connection. If the provider can be reached again, the turn gets one more attempt. If the DNS server does not answer at all, the addresses of well-known providers come from Cloudflare or Google over HTTPS and are used for ten minutes, only by Solomon. A name that is blocked while others resolve is never bypassed. Local hosts are not diagnosed. The Claude CLI resolves names by itself, so for Claude Sub the replacement addresses are not used, and its sidecar ends a request at the third connection retry of the CLI instead of waiting for all ten. Without a repair, an online computer records a notification with the `report` action, which the GUI shows as "Something went wrong" with **Send report** and **Cancel**. The cause and the checks are logged, so the report contains them. A result is reused for 30 seconds.
- **Timeouts:** `connect_timeout_sec` on dial and response headers; `read_timeout_sec` optional for non-stream calls (`CompleteText`, `ListModels`). Streams have no total limit.
- **Not retried:** `ErrStreamAccumulatorRejected`, 401/403/404/422, exhausted credit (`insufficient_quota`), and other permanent errors. A usage limit whose reset falls beyond the whole retry window (`max_retries` × `max_delay_ms`) also fails at once and leaves the circuit closed.

Tests: [`test/provider_faults_test.go`](../../test/provider_faults_test.go), [`test/api_resilience_test.go`](../../test/api_resilience_test.go), [`test/resilient_backend_test.go`](../../test/resilient_backend_test.go), [`test/api_resilience_anthropic_test.go`](../../test/api_resilience_anthropic_test.go), [`test/api_resilience_openai_test.go`](../../test/api_resilience_openai_test.go), [`test/networkhealth_test.go`](../../test/networkhealth_test.go).

## Key functions

| Function | Behavior |
|----------|----------|
| `CompletionBackend.StreamTurn` | Stream assistant turn (content, tools, usage) |
| `MessageParams` | Map session messages to OpenAI chat params |
| `buildMessages` (`internal/llm/anthropic/map.go`) | Map session messages to Anthropic message blocks |
| `MessagesForAPI` | Strip `ReasoningText` from all but the last assistant message |
| `AggregateConsecutiveTurnUsage` | Footer stats across tool sub-turns |
| `ErrStreamAccumulatorRejected` | OpenAI stream chunk rejected — turn aborted |

## Reasoning and thinking

- **Display:** `ReasoningText` in session; `show_thinking` / `reasoning_effort` (OpenAI path).
- **API history:** only the **last** assistant message retains display `ReasoningText` (`MessagesForAPI`). Anthropic signed provider blocks are stored separately and replayed unchanged across tool continuations.
- **Anthropic extended thinking:** with an API key, a chosen reasoning level is sent as `output_config.effort` together with adaptive thinking on models that support them (`internal/llm/anthropic/reasoning.go`). `none` disables thinking where the model allows it and otherwise uses the `low` effort. With no level chosen, the model default applies; Haiku 4.5 and older models without effort support receive neither field. Claude Sub leaves this to the official SDK. Signed thinking and redacted blocks are persisted separately from display text. When no response limit is set, streamed requests with thinking allow up to 64,000 output tokens, because thinking counts toward that limit.
- **Compaction:** `/summarize` transcript and retained tail omit reasoning text.

## Usage stats

`UsageStats` is provider-agnostic. Anthropic maps `input_tokens`, `output_tokens`, `cache_read_input_tokens`, and `cache_creation_input_tokens` (read and creation included in usage displays).

## Images

User messages may contain `[img-N]` placeholders. OpenAI uses `image_url` data URIs; Anthropic uses `image` blocks with base64 `source` (PNG/JPEG/GIF).

## Videos

Videos attached to a chat use the same `[img-N]` placeholders and `ImageFiles` entries. [`internal/video/`](../../internal/video/) reads MP4, MOV, WebM and MKV with pure Go decoders.

- **Native input:** [`video_input.go`](../../internal/llm/video_input.go) sends the original file as a `video_url` data URI when models.dev lists video input for the model and the provider is OpenRouter, Kimi, Xiaomi MiMo or Alibaba Cloud. The limit is 20 MiB per request, 7 MiB for Alibaba Cloud. If the provider refuses the request, the turn is repeated with contact sheets and the model is not tried again until Solomon restarts.
- **Contact sheets:** every other model, including OpenAI and Anthropic ones, receives JPEG sheets of 9 frames (8 for portrait videos): one sheet up to 10 seconds, two up to a minute, four up to ten minutes, six beyond that. Half of the frames are regular; the others prefer sudden rises in loudness and scene changes between keyframes. Sheets are built on the first request and cached next to the video in `<video>.frames/`.
- **Speech:** the message includes the path of the video and a transcript of AAC or Opus audio, made on this computer. [`internal/whisper/`](../../internal/whisper/) runs OpenAI Whisper in Go, following whisper.cpp, on the kernels of [`internal/neural/`](../../internal/neural/), with AVX2 or NEON assembly where the processor has it, and [`internal/speech/`](../../internal/speech/) downloads the multilingual `base` model (60 MB, checked by SHA-256) on first use. Transcription runs in a separate `speech-worker` process, so a crash cannot stop Solomon; after a crash it is tried once more without vector instructions. It works on half of the processor threads, one video at a time, and skips silence. The first request that carries the video waits for the text; stopping the turn ends the wait but not the transcription. The result is cached in `<video>.speech.json`. If it fails, or the video has no audio, the message says so. Models that receive the original file get the path and the transcript too.

## Image generation

Images are produced by tools, not by switching the chat model. The agent calls the deferred `generateImage` tool through `orchestrate`; each call generates one image with the default image model (`image_model` in config, chosen in the model picker's Image tab or in Settings → Models; when unset, the first available image model, preferring the chat model's provider) unless the call passes another `provider`/`model`, which `listImageModels` enumerates. Optional arguments are local `references` for editing, `aspectRatio` and `quality`. `aspectRatio` accepts only `1:1`, `16:9`, `4:3`, `3:2`, `21:9`, `2:1`, `5:4` and their inverses; per-provider adapters in [`aspect.go`](../../internal/imagegen/aspect.go) send it as a pixel `size` to OpenAI image models (custom sizes in multiples of 16 for `gpt-image-2` and later, otherwise the nearest preset), as `image_config.aspect_ratio` to OpenRouter, as top-level `aspect_ratio` to other compatible servers, and append it to the prompt for ChatGPT Sub. Unsupported ratios map to the nearest supported one by log ratio (ties go to the squarest option for ratios under 1.5:1 and to the most elongated one otherwise), and the result reports the real width and height. ChatGPT Sub chooses the image model itself, so its catalog id stays `auto`; [`names.go`](../../internal/imagegen/names.go) stores the model reported with the latest image in `~/.solomon/image-auto-model` and the GUI shows it as a name such as `GPT Image 2` (`GPT Image` before the first one).

The deferred `cropImage` tool reframes an existing image to any `W:H` ratio without calling a model: optional `center` (fractions of the source, default the source center; the window is shifted to stay inside the image) and `width` in pixels (default the largest that fits). It never changes the source: the new PNG or JPEG is kept in the conversation and shown like a generated image.

[`llm.NewImageGenerator`](../../internal/llm/factory.go) builds the provider client with a long request timeout and hands it to [`internal/imagegen/`](../../internal/imagegen/). OpenAI-compatible providers use the Images API (multipart edits), ChatGPT Sub uses the Codex `images/generations` and `images/edits` routes under `…/backend-api/codex/` (the chat base without `/v1`) with JSON edits; the server picks the model and size itself (only the prompt steers the aspect ratio), so its catalog exposes a single `auto` entry and the tool reports the model named in the response, and OpenRouter uses its image route (`/images`), except its `openrouter/…` routers, which only answer through chat completions with image output. Claude Sub and Anthropic providers are not supported.

Cursor Sub has no image route open to subscriptions, so [`cursor_image.go`](../../internal/llm/cursor_image.go) opens a one-off Agent session that calls Cursor's native image tool with the prompt verbatim (prompts under six words get a short introduction, since Cursor rejects them). [`agent_image.go`](../../internal/auth/cursor/agent_image.go) names a virtual `/workspace`, serves only the reference images from it, rejects every other native tool, and takes the image from the tool's write request without touching the disk. Cursor picks the image model and names it only in the C2PA provenance of the image, read by [`provenance.go`](../../internal/imagegen/provenance.go). The catalog adds a single `cursor-image` entry, shown as `Grok Imagine` until an image names another model (kept in `~/.solomon/image-cursor-model`). The tool accepts `1:1`, `4:3`, `3:4`, `16:9` and `9:16`, so other ratios map to the nearest one, and it has no quality setting.

Generated and cropped images are kept in the conversation, never in the project (see [Chat media](sessions-and-storage.md#chat-media)); `exportMedia` saves copies elsewhere. The tool result carries a presentation-only attachment flagged `generated`, which the GUI shows in its own section under the tool call result, served from `/chats/{chat}/media/{toolMessage}/{index}`. To show images inside a reply, the agent passes their paths to `createWidget` (see [Sessions and storage](sessions-and-storage.md#widgets)).

## Video generation

`generateVideo` works like `generateImage` with asynchronous APIs: [`internal/videogen/`](../../internal/videogen/) submits a job, checks it every 10 seconds for up to 30 minutes and downloads the result. Two APIs are supported, both under the provider's base URL:

- **OpenAI-compatible** servers: multipart `POST /videos` (`prompt`, `model`, `seconds`, `size`, one `input_reference` image), `GET /videos/{id}` and `GET /videos/{id}/content`. OpenAI closed its own video API on 24 September 2026, so this serves the compatible servers that keep the format, such as LiteLLM or vLLM-Omni. The aspect ratio and resolution become a pixel `size`.
- **OpenRouter**: JSON `POST /videos` with `duration`, `aspect_ratio`, `resolution`, `generate_audio`, first and last frame and references. The API key follows the URLs the API returns only on OpenRouter hosts.

Subscriptions (ChatGPT, Claude, Cursor) and Anthropic providers are not supported. Videos cost far more than images, so no model is picked automatically: the default is `video_model` in config, chosen in the model picker's Video tab or in Settings → Models, otherwise the agent must name a provider and model from `listVideoModels`, which adds the limits and prices OpenRouter publishes at `/videos/models` and hides models that need video or audio input. A submission is never retried. When waiting stops early the error names the job, and calling again with `job` collects it without a new submission.

The video is written to the [chat media](sessions-and-storage.md#chat-media) folder. Its attachment carries the `chat://` path instead of the bytes, and the server streams the file with range requests.

## Which models make images or videos

[`videogen.OutputModalities`](../../internal/videogen/models.go) decides, in this order: the output modalities the provider declares in its own model list (`architecture.output_modalities`, as OpenRouter does, recorded by [`modelsapi`](../../internal/modelsapi/outputs.go)), the [models.dev](https://models.dev) catalog, and finally known model names. OpenRouter is asked for text, image and video models; models it serves only through its batches API are left out.

## Stream integrity (OpenAI)

`ChatCompletionAccumulator.AddChunk` must accept every chunk in a single completion stream. On rejection, Solomon aborts the turn without persisting partial results.

Tests: [`test/stream_integrity_test.go`](../../test/stream_integrity_test.go).

## Legacy XML streaming

When `[tools].legacy` is enabled, runtime wraps the terminal `contentOut` writer with [`LegacyStreamWriter`](../../internal/tooling/legacy_stream.go). The writer passes through normal prose, buffers `<tool_calls>…</tool_calls>`, renders tool lines like native calls, and returns `ErrLegacyToolBlockComplete` at the closing tag so the stream loop stops before trailing text. OpenAI and Anthropic backends treat that error as a successful early stop; Anthropic ignores native `tool_use` blocks that arrive after a legacy stop.

Malformed blocks and unknown tool names surface as stream errors with model retry (see [Agent turn pipeline — Legacy XML](agent-turn-pipeline.md#legacy-xml-tool-calling)).

## Flow

```mermaid
sequenceDiagram
  participant RT as Runtime
  participant RB as ResilientBackend
  participant BE as OpenAI_or_Anthropic
  participant API as Provider_API

  RT->>RB: StreamTurn TurnRequest
  RB->>BE: StreamTurn
  BE->>API: stream request
  loop chunks
    API-->>BE: delta
    BE-->>RT: print reasoning/content
  end
  BE-->>RB: AssistantTurnResult
  RB-->>RT: AssistantTurnResult
```

## See also

- [Agent turn pipeline](agent-turn-pipeline.md)
- [Sessions and storage](sessions-and-storage.md)
- [Configuration](../user-guide/configuration.md)
- [Supporting packages — ChatGPT Sub auth](supporting-packages.md#chatgpt-sub-auth)

Cache usage counters distinguish an explicit provider zero from missing usage:
`CachedPromptTokens` and `CacheCreationPromptTokens` use `-1` for unavailable
values. OpenAI streaming reads the original usage event, because the SDK
accumulator does not preserve its raw JSON. Anthropic and Cursor retain field
presence as well. Unknown counters propagate through turn sums; a partial sum
is not displayed as a complete total. Messages persist `cache_usage_tracked`
so explicit zero survives JSON `omitempty`; legacy zero without this marker
is unknown. The chat API uses the same `-1` sentinel, shown as `—` in the GUI
and `n/a` in terminal and transcript output. Anthropic prompt totals include
ordinary input, cache reads, and cache creation tokens.
