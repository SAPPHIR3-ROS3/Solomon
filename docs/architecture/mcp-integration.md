# MCP integration

## Purpose

Load optional MCP servers from JSON, connect via stdio, legacy SSE, or streamable HTTP, and act as a complete MCP host/client for the core protocol surface. MCP tools are catalogued as deferred tools and invoked through Code Mode's `orchestrate` path; they are not projected into the model's native tool list. Resources, resource templates, prompts, completions, subscriptions, roots, multi-round-trip input requests, callbacks, and OAuth remain available through the manager API.

The official Go SDK is pinned at `v1.9.1`, which supports MCP `2026-07-28` through the stateless `server/discover` flow and falls back to the legacy `2025-11-25` initialization flow for older servers.

## Packages and files

| File | Role |
|------|------|
| `internal/mcp/config.go` | Load `mcp.json`, env expansion |
| `internal/mcp/secrets.go`, `secrets_sync.go`, `secrets_scan.go`, `config_file.go` | Resolve `${vault:...}` references; keep the vault in step with `mcp.json`; locked rewrite of `mcp.json` |
| `internal/mcp/manager.go` | Connect servers, registry, tool calls, lifecycle |
| `internal/mcp/session.go` | Ephemeral session replacement, recovery state and subscription bookkeeping |
| `internal/mcp/listen.go` | Follow the `subscriptions/listen` stream that the SDK opens in the background: acknowledgment, rejection and end |
| `internal/mcp/transport.go` | stdio, legacy SSE, and streamable-http |
| `internal/mcp/adapter.go` | MCP tool → OpenAI function schema |
| `internal/mcp/features.go` | Resources, prompts, completions, subscriptions, roots and negotiated server state |
| `internal/mcp/options.go` | Host callbacks, roots and injectable OAuth handlers |
| `internal/agent/runtime/mcp.go` | `InitMCP`, project-root roots, expose the catalog to `searchTools` and `orchestrate` |

## Configuration file

Default path: `~/.solomon/mcp.json` (`SOLOMON_HOME` overrides the home). Override: `SOLOMON_MCP_CONFIG`. Solomon tries to make the default file private when loaded; non-default paths keep their permissions.

Example:

```json
{
  "mcpServers": {
    "filesystem": {
      "type": "stdio",
      "command": "npx",
      "args": ["-y", "@modelcontextprotocol/server-filesystem", "$WORKSPACE"],
      "cwd": "$WORKSPACE",
      "env": { "TOKEN": "$MCP_TOKEN" },
      "allow": ["read_file"],
      "deny": ["write_file"],
      "timeout": 120000
    },
    "remote": {
      "type": "streamable-http",
      "url": "https://example.com/mcp",
      "headers": { "Authorization": "Bearer $MCP_TOKEN" },
      "oauth": {
        "clientId": "$MCP_CLIENT_ID",
        "redirectUrl": "http://127.0.0.1:8787/oauth/callback",
        "requestRefreshToken": true
      }
    },
    "exa-web": {
      "type": "streamable-http",
      "url": "https://mcp.exa.ai/mcp",
      "internal": true,
      "adapter": "exa",
      "allow": ["web_search_exa", "web_fetch_exa"]
    },
    "parallel-web": {
      "type": "streamable-http",
      "url": "https://search.parallel.ai/mcp",
      "internal": true,
      "adapter": "parallel",
      "allow": ["web_search", "web_fetch"]
    }
  }
}
```

Rules:

- Server names sorted and stable before connect. Entries with `disabled: true` are skipped before environment expansion and transport validation.
- `type` defaults to `stdio`; if `url` is set, default is `streamable-http`.
- Supported HTTP types are `streamable-http` for the current transport and `sse` for legacy 2024-11-05 servers.
- `$ENV_NAME` expanded in command, args, cwd, env, URL, headers and OAuth fields; missing vars disable MCP with a warning.
- With the [vault](vault.md), literal values in `env`, `headers` and `oauth.clientSecret` move to it and the file keeps a reference: `"TOKEN": "${vault:mcp.filesystem.TOKEN}"`. References are resolved when the server connects and also work inside `command`, `args`, `cwd`, `url` and `oauth.clientId`. To change a secret, write the new value over the reference; to delete it, remove the reference or the server (a disabled server keeps its secrets). Renaming a server or variable renames its key and reference. A secret stays bound to the scheme, host and port of the server it was written for: after a `url` change, or a switch between HTTP and stdio, the server does not connect until the value is written again. A file set with `SOLOMON_MCP_CONFIG` works the same way, with keys of its own (`mcp-<file>-<id>.…`): avoid committing its references, they are valid only on your machine. A server whose reference has no value does not connect; the others do.
- `timeout` is in milliseconds. Non-positive values use defaults: 10 seconds for connection and catalog requests, 120 seconds for tool and other feature calls. With a web policy, connection setup also defaults to 120 seconds. Approval waits do not consume these timeouts. Tool calls use a FIFO lock per server.
- Catalogued for Code Mode as `MCP.<server>.<tool>` (sanitized and made unique when necessary); the model invokes the entry through `sdk.mcp.<tool>(intent, args)`.
- `args` is typed when the input schema of the tool can be expressed in Go. [`internal/mcp/argtypes/`](../../internal/mcp/argtypes/) turns the schema into a struct named `sdk.mcp.<tool>_args`, shown as `args_type` in place of the JSON schema, and the compiler rejects unknown fields and wrong types before the script runs. Descriptions, enums, defaults and other constraints become comments. Optional scalars and structs are pointers, so an explicit `false`, `0` or `""` is still sent. A struct literal that omits a required field is a compile error; a field left unset in a variable is not detected.
- A tool stays on `map[string]any`, shown with `parameters`, when its schema has no declared properties, accepts additional properties, combines alternative property sets or has names that Go cannot encode. A single property that cannot be typed becomes `any`, with its schema in the comment.
- `allow` / `deny` filter tools by their original MCP name; deny takes precedence. Resources and prompts are catalogued independently.
- Managed HTTP requests and redirects follow the web policy. URLs in non-internal tool arguments are checked before dispatch. Stdio children use Solomon's process isolation. Configured headers stay on the original origin, and cross-origin requests strip authorization, cookies and the MCP session ID.
- `internal: true` marks a server as host-managed. Its tools are hidden from the model-facing catalog and can only be invoked by a native adapter through the MCP manager. `adapter` selects Solomon's host adapter; the configured MCP adapters are `exa` and `parallel`.
- Agent runtimes connect Exa/Parallel only when a web search or page fetch actually uses them. Their fixed tool names are called directly, respecting `allow` / `deny`, without catalog discovery or catalog subscriptions. Normal GUI messages therefore do not contact these providers.
- Search skips a backend after a non-rate-limit failure for the rest of the runtime and continues with the available alternatives. Cancellation and deadline errors do not suspend a backend. A search with zero results leaves the backend eligible for other queries. A failed page fetch leaves the URL eligible for later attempts.
- A provider rate limit suspends search and fetch through that MCP backend until the reported reset or `Retry-After` time. When the provider supplies no reset, the suspension applies for the rest of the current chat and the backend can be tried again in a new chat. CloakBrowser applies HTTP 429 suspensions per site. Suspensions are shared across runtimes through `~/.solomon/web-adapter-cooldowns.json`. Changing an MCP endpoint or its authentication starts a separate suspension history.
- The `exa` and `parallel` entries above use public no-key MCP endpoints. CloakBrowser is not an MCP server: the standard installer places the official `cloakbrowser` npm package and `playwright-core` under `~/.solomon/cloakbrowser`, downloads the public browser with `npx --no-install cloakbrowser install` except on musl Linux, where it uses system Chromium. Solomon controls local Node/Playwright modules through its Go adapter. No provider key is embedded or persisted by Solomon.
- A legacy `internal` server with `adapter: "cloak"` is ignored, so an old community bridge cannot be started accidentally after upgrading. The native Cloak fallback creates and closes an isolated browser tab per request.
- OAuth client registration is configured in `mcp.json`, while interactive authorization and token persistence are supplied by `ManagerOptions` or a custom `OAuthHandler`. No credential is embedded in Solomon's build.
- With an HTTP server that supports MCP `2026-07-28`, the SDK uses `server/discover` and `subscriptions/listen`; older servers fall back to legacy initialization and resource subscription calls.
- `Manager.Subscribe` returns after the server acknowledges the resource, and reports a rejection as an error. When the stream ends, the manager opens it again, waiting from 1 to 30 seconds between attempts if it keeps ending early. Connecting waits up to two seconds for the catalog listener to be acknowledged, so that a change made while the catalog is read is not missed.
- A connected session is treated as ephemeral. Its server configuration, roots, catalog policy and desired subscriptions are retained by Solomon, so a lost session can be negotiated again without changing the deferred tool names exposed to Code Mode.
- Catalog and request/response feature operations retry once after a detected session failure. Tool calls are conservative: a call rejected because the session is missing may be replayed, while a lost response is reported as an unknown outcome unless `ManagerOptions.RetryToolCall` explicitly authorizes replay.

User-oriented summary: [Configuration](../user-guide/configuration.md).

## Key functions

| Function | Behavior |
|----------|----------|
| `mcp.StartLazyWithOptions` / `NewManagerWithOptions` | Load config without connecting / eagerly connect an already parsed config |
| `Manager.connectServer` | Negotiate MCP version and register every advertised core catalog |
| `Manager.Tools` / `Catalog` | Expose complete descriptors and searchable deferred-tool projections |
| `Manager.OpenAITools` | Compatibility projection for callers that still need an OpenAI schema; not exposed by the agent runtime |
| `Manager.CallTool` | Invoke a connected tool from the deferred `orchestrate` dispatcher; SDK automatically fulfills July multi-round-trip requests when host handlers are configured |
| `Manager.CallInternalTool` | Invoke an internal adapter tool by server/tool name while retaining the manager's session recovery, retry policy and logging; never exposes the call to the model catalog |
| `Manager.ListResources` / `ListResourceTemplates` / `ReadResource` | Enumerate resources and URI templates; read a resource |
| `Manager.ListPrompts` / `GetPrompt` / `Complete` | Enumerate, render and complete prompt arguments |
| `Manager.Subscribe` / `Unsubscribe` | Use July `subscriptions/listen` or legacy resource subscriptions |
| `Manager.Ping` / `SetLoggingLevel` | Use legacy compatibility RPCs; July removes both in favor of the modern session model |
| `Manager.AddRoots` / `RemoveRoots` | Update the roots available to connected servers |
| `Manager.Close` | Shutdown sessions on REPL exit |

## Native CloakBrowser fallback

CloakBrowser is a special local backend, not a generic MCP server. Go owns the
adapter, tab lifecycle, DOM parsing, link normalization, result shaping and
Markdown conversion. Node modules provide Playwright automation and diagnostics
behind a private JSON-lines process boundary. They connect to Obscura when available and fall
back to the official `cloakbrowser` package.

The public install path requires Node.js 22+, `cloakbrowser`, and
`playwright-core`; the installer downloads the official browser into the
Solomon-managed cache, or uses system Chromium on musl Linux. Runtime auto-update
is disabled. The adapter can also connect to an Obscura CDP endpoint or start an `obscura` executable from PATH; see the browser page
for managed-policy restrictions and backend-specific diagnostics.

The native browser also provides deferred automation and diagnostics: see [CloakBrowser automation](cloak.md).

## Startup flow

```mermaid
sequenceDiagram
  participant Main
  participant RT as Runtime
  participant MCP as mcp.Manager

  Main->>RT: InitMCP
  RT->>MCP: StartLazyWithOptions stderr + project root
  MCP->>MCP: LoadConfig (no connections yet)
  MCP-->>RT: Manager on Runtime.MCP
  RT->>RT: Configure web adapters
  RT->>MCP: Connect in background
  MCP->>MCP: Connect ordinary servers; defer Exa/Parallel
  Note over RT: connect status logged at INFO/WARNING, not printed in REPL
```

## Host callbacks and lifecycle

`ManagerOptions.ClientOptions` is passed to each SDK client. It supports elicitation, sampling, progress, logging, list-change notifications, resource updates, explicit capabilities, and multi-round-trip configuration. The manager wraps list-change handlers: it forwards the notification to the host, then refreshes its catalogs asynchronously.

When a session disappears, the manager reconnects under the same server binding, rehydrates the catalog and restores desired subscriptions. OAuth handlers are cached per configured server for the manager lifetime, allowing their token source and refresh state to survive session replacement; cross-process token persistence remains the host's responsibility. `DisableCatalogSubscriptions` can be used by request/response adapters that do not need the modern catalog notification stream. `Close` cancels recovery and subscription goroutines and is idempotent.

Roots are configured per manager and Solomon's runtime supplies the current project root. Sampling, roots, and logging are deprecated by the July protocol but remain wired for compatibility; new integrations should prefer tool parameters, resource URIs, or direct provider calls where applicable.

## Extension points

- New transport: extend `transport.go`.
- Tool naming: adapter package.
- Interactive auth/token persistence: `ManagerOptions.OAuthHandler` or `AuthorizationCodeFetcher`.
- Host UI/LLM integration: `ManagerOptions.ClientOptions` handlers.

## Related code

- [`internal/mcp/manager.go`](../../internal/mcp/manager.go)
- [`internal/agent/runtime/mcp.go`](../../internal/agent/runtime/mcp.go)

## See also

- [Native tools](native-tools.md)
- [Agent turn pipeline](agent-turn-pipeline.md)
- [Configuration](../user-guide/configuration.md)
