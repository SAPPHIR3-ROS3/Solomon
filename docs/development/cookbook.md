# Cookbook

Step-by-step recipes for common changes. Each lists files, order, tests, and docs. Testing detail: [Testing](testing.md). Package context: [architecture portal](../architecture/README.md).

## Add a slash command

1. Implement handler in [`internal/agent/commands/`](../../internal/agent/commands/) (new file or existing).
2. Register in [`builtin_slash.go`](../../internal/agent/commands/builtin_slash.go) (`slashBuiltin` entry with keys, help text and dispatch).
3. [`help.go`](../../internal/agent/commands/help.go) derives `Registry` and the sorted `/help` catalogue from that entry; no second registration is needed.
4. Wire callbacks on [`commands.Deps`](../../internal/agent/commands/deps.go) if the command needs runtime state — set in [`slash_deps.go`](../../internal/agent/runtime/slash_deps.go).
5. Optional: first-arg completion in [`replcomplete/slash_args.go`](../../internal/agent/runtime/replcomplete/slash_args.go).
6. Test: [`test/slash_dispatch_test.go`](../../test/slash_dispatch_test.go) using [`testDeps`](../../test/helpers_test.go).
7. Docs: [Usage and commands](../user-guide/usage-and-commands.md) if user-facing.

**Do not** parse slash lines outside [`slash/dispatch.go`](../../internal/agent/slash/dispatch.go).

## Add a native tool (plan or build)

1. Implement tool in [`internal/agent/tools/`](../../internal/agent/tools/) (handler func).
2. For a directly exposed tool, register its OpenAI schema in [`params.go`](../../internal/agent/tools/params.go) for agent or chat mode. For a deferred tool, add its catalog entry and SDK signature in [`search_tools.go`](../../internal/agent/tools/search_tools.go), plus its helper in [`internal/sandbox/sdk/`](../../internal/sandbox/sdk/).
3. Route execution in [`exec.go`](../../internal/agent/tools/exec.go), including internal-name recognition, mode guards and dispatch. Deferred agent tools run through `orchestrate`; add the name in [`deferred.go`](../../internal/agent/tools/deferred.go) if legacy XML must also accept it.
4. If the tool needs env/context, extend [`toolenv/env.go`](../../internal/agent/toolenv/env.go), wire fields in [`runtime/exec.go`](../../internal/agent/runtime/exec.go) `toolEnv()`, read from handler via `tools.Env` alias ([`tools/env.go`](../../internal/agent/tools/env.go)).
5. Update the appropriate `dump_*.go` listing for prompt exposure. Keep a required nonempty `intent` in the schema and SDK contract. Planning is session state, not a separate execution mode.
6. Test: new or extended file in [`test/`](../../test/) with `t.TempDir()` for filesystem tools.
7. Docs: [Native tools](../architecture/native-tools.md), [Plan vs build](../architecture/plan-vs-build.md) if mode-specific.

MCP tools are separate — configure `mcp.json`, not this path ([MCP integration](../architecture/mcp-integration.md)).

## Change the agent turn loop or legacy XML

1. User-message preparation: [`internal/agent/runtime/turns.go`](../../internal/agent/runtime/turns.go). The stream/turn loop is [`turnloop/loop.go`](../../internal/agent/runtime/turnloop/loop.go), wired through [`bridge.go`](../../internal/agent/runtime/bridge.go).
2. Native vs legacy resolution: [`legacy.go`](../../internal/agent/runtime/legacy.go).
3. Terminal tool lines / legacy stream writer: [`tool_print.go`](../../internal/agent/runtime/tool_print.go).
4. XML parse/stream: [`internal/tooling/`](../../internal/tooling/).
5. Test: [`legacy_runtime_test.go`](../../test/legacy_runtime_test.go), [`legacy_tools_test.go`](../../test/legacy_tools_test.go).
6. Docs: [Agent turn pipeline](../architecture/agent-turn-pipeline.md).

Preserve: fail-closed stream integrity ([`llm/stream/completion.go`](../../internal/llm/stream/completion.go)), SIGINT cancel via `WithCancelCause`.

## Modify REPL input or tab completion

1. Keys/buffer: [`repl/editor/read.go`](../../internal/agent/runtime/repl/editor/read.go).
2. Redraw: [`repl/editor/refresh.go`](../../internal/agent/runtime/repl/editor/refresh.go).
3. Loop dispatch: [`repl/loop.go`](../../internal/agent/runtime/repl/loop.go).
4. Completion: [`replcomplete/`](../../internal/agent/runtime/replcomplete/) + wiring [`replcomplete_runtime.go`](../../internal/agent/runtime/replcomplete_runtime.go).
5. Add test exports in [`editor/editorhistory.go`](../../internal/agent/runtime/repl/editor/editorhistory.go) if needed.
6. Test: [`repl_editor_test.go`](../../test/repl_editor_test.go), [`repl_complete_*_test.go`](../../test/).
7. Docs: [Runtime — REPL input](../architecture/runtime-repl.md).

## Add a web search engine

1. Implement [`search.Engine`](../../internal/search/engine.go) in new file under [`internal/search/`](../../internal/search/).
2. Register a direct engine with `search.Register` in its implementation and add its config keys. [`web_search.go`](../../internal/agent/tools/web_search.go) calls the registry; the internal MCP route is wired in [`search/router.go`](../../internal/search/router.go).
3. Test: focused test with HTTP stub if the engine calls the network.
4. Docs: [Configuration — web search](../user-guide/configuration.md), [Supporting packages](../architecture/supporting-packages.md).

## Change deep research

1. Job lifecycle and record snapshots: [`internal/research/job.go`](../../internal/research/job.go) and [`types.go`](../../internal/research/types.go).
2. Engine rounds, extraction, and report rendering: [`internal/research/engine.go`](../../internal/research/engine.go) and [`html/`](../../internal/research/html/).
3. Runtime/native/slash surfaces: [`researchmanager.go`](../../internal/agent/runtime/researchmanager.go), [`deep_research.go`](../../internal/agent/tools/deep_research.go), and [`research.go`](../../internal/agent/commands/research.go).
4. Keep status reads independent from background mutations; test the runtime and web adapters through [`test/web_surfaces_test.go`](../../test/web_surfaces_test.go) and run the Linux `-race` command before committing.
5. Docs: [Deep research](../architecture/research.md), [Usage — `/research`](../user-guide/usage-and-commands.md#research), [Configuration](../user-guide/configuration.md#deep-research), and [Data layout](../user-guide/data-layout.md#deep-research-files).

## Add or change an LLM provider path

1. Provider config: [`internal/config/`](../../internal/config/), wizard [`commands/connect/`](../../internal/agent/commands/connect/).
2. Backend factory: [`internal/llm/factory.go`](../../internal/llm/factory.go).
3. Protocol adapter: `openai_backend.go` or `anthropic_*.go`.
4. OAuth (ChatGPT Sub): [`internal/auth/openai/codex/`](../../internal/auth/openai/codex/), [`providersetup/`](../../internal/providersetup/).
5. Test: `httptest` — see [`api_resilience_*_test.go`](../../test/), [`provider_auth_test.go`](../../test/provider_auth_test.go).
6. Docs: [Configuration](../user-guide/configuration.md), [LLM layer](../architecture/llm-layer.md).

## Cursor sidecar / bridge change

1. Go process/install: [`internal/integrations/cursor/`](../../internal/integrations/cursor/).
2. Node proxy: [`integrations/cursor/src/`](../../integrations/cursor/src/) — especially [`legacy.ts`](../../integrations/cursor/src/legacy.ts), [`chat.ts`](../../integrations/cursor/src/chat.ts).
3. Runtime hooks: [`cursor_sidecar.go`](../../internal/agent/runtime/cursor_sidecar.go), [`cursor_native_display.go`](../../internal/agent/runtime/cursor_native_display.go).
4. Rebuild embed: `go run scripts/cursor_bundler.go build && go run scripts/cursor_bundler.go bundle` (or `make build`).
5. Test: Go [`stream_cursor_tool_test.go`](../../test/stream_cursor_tool_test.go); TS `make cursor-proxy-test`.
6. Docs: [Cursor integration](../architecture/cursor-integration.md) — update tool bridge table if aliases change.

## Docs change checklist

1. Update the architecture or user article for the behavior change.
2. Add or link tests in the article if non-obvious.
3. Run `make check-docs` (markdown links, anchors, cited paths, package index).

Design rationale stays in **architecture** articles; there is no separate ADR folder.

## See also

- [Testing](testing.md)
- [Building and releases](building-and-releases.md)
- [Runtime hub](../architecture/runtime.md)
