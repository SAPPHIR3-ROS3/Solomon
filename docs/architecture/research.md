# Deep research

## Purpose

Deep research is Solomon's asynchronous, project-scoped workflow for answering
a question with multiple web searches, page extraction, evidence synthesis,
and a persisted HTML report. It is a native capability at the chat surface
and a deferred capability in agent mode; both paths use the same runtime and
research manager.

## Lifecycle

```mermaid
sequenceDiagram
  participant Surface as Chat / slash / orchestrate
  participant RT as Runtime
  participant M as research.Manager
  participant E as research.Engine
  participant Web as Search + fetch routers
  participant Store as project research files
  participant GUI as GUI research panel

  Surface->>RT: deepResearch(query) or /research query
  RT->>M: Start
  M->>Store: persist initial running record
  M-->>Surface: jobId, title, status=running
  M->>E: run in background
  loop each round
    E->>Web: search queries and fetch source pages
    Web-->>E: normalized hits / Markdown
    E->>M: progress and checkpoint snapshot
    M->>Store: atomic JSON update
  end
  E->>M: final report and metadata
  M->>Store: JSON record + HTML report
  M-->>RT: completion callback
  GUI->>Store: GET project research / report
```

`deepResearch` returns as soon as the job has been registered. The caller uses
`researchStatus` or `/research status` to inspect progress; completion is also
reported asynchronously in the terminal unless machine-output mode is active.
An ephemeral session cannot start a persisted research job because there is no
project partition in which to store its checkpoint and report.

## Surfaces

| Surface | Entry point | Behavior |
|---------|-------------|----------|
| Chat native tools | `deepResearch`, `researchStatus` | Start a background job and inspect it by `jobId` |
| Agent / Code Mode | deferred research entries | Discover with `searchTools`, then execute through `orchestrate` |
| Terminal REPL | `/research` | Start, list, inspect, cancel, delete, and resume jobs |
| GUI | Deep research tab in the right panel | List project jobs, open a completed HTML report, and delete a job from its context menu |
| Local server | `GET /__solomon/projects/<project>/research` | Return persisted job metadata |
| Local server | `GET /__solomon/projects/<project>/research/<id>/report` | Return the persisted report HTML |
| Local server | `DELETE /__solomon/projects/<project>/research/<id>` | Delete the job record and its report |

The GUI reads the same files as the terminal and does not create a second
research store. Selecting a job opens its report view, and its context menu
deletes it. Starting, stopping, and resuming a job remain available through
chat tools or `/research`.

## Job state and controls

Statuses are `running`, `paused`, `done`, `failed`, and `cancelled`. Progress
phases are `planning`, `searching`, `reading`, `analyzing`, `writing`, and
`error`. A paused job retains its plan, findings, used queries, fetched URLs,
and URL-attempt metadata so `/research resume <id|title>` can continue it.

The slash command accepts a job id, slug, or title (titles are
case-insensitive):

```text
/research <query>
/research list
/research status <id|title>
/research stop <id|title>
/research delete <id|title>
/research resume <id|title>
```

`stop` and `cancel` request cancellation of the live job. `delete` removes
both the JSON record and the HTML report. `/research` without an argument is
equivalent to `list`; `remove`, `rm`, `continue`, and `cancel` are accepted
aliases where applicable.

## Engine and limits

Each run performs the following high-level work:

1. Build a research plan, including the perspectives a vague question can be
   read from, and classify the question when the category was not supplied.
   The plan does not name products or vendors from model memory.
2. Run a general discovery round first, with generic queries and twice the URL
   budget. Later rounds target gaps: options that sources mention but nobody
   has investigated yet (ranked by the data sources attach to them and by
   mentions; the strongest get their own searches, up to two extra queries per
   round), uncovered perspectives, single-source and disputed facts. Queries
   stay short and repeats are skipped.
3. Search, normalize and deduplicate URLs, cap sources per site or repository,
   fetch pages, and extract findings with atomic claims and mentioned options.
4. Build a claim ledger: a fact is verified when a primary source states it or
   two independent sources agree, and disputed when sources disagree. The last
   third of the time budget is reserved for writing.
5. Token budget: the model estimates the gathering budget in the plan and
   revises it after every round from what the rounds actually cost. Gathering
   stops when it is spent; rounds and time limits still apply. Tokens are
   counted from provider usage, or estimated when the provider reports none.
6. Write the report once from the ledger and evidence, answer per perspective
   when the question is vague, render it as HTML and ensure a TL;DR section.
   The HTML uses the report heading as page title, adds a contents list for
   longer reports, highlights the TL;DR, and lists sources with their domain
   and how often the report cites them.

The user-facing limits are configured in `config.toml`:

| Key | Default | Meaning |
|-----|---------|---------|
| `research_max_rounds` | `8` | Maximum search rounds |
| `research_max_urls_per_round` | `3` | Maximum new source URLs read per round; the first discovery round reads twice as many |
| `research_max_content_chars` | `15000` | Maximum page Markdown sent to extraction per URL |
| `subagent_timeout_minutes` | `20` | Overall research time budget, in minutes |

The engine treats an empty result set as a failure when it cannot gather any
findings, and records URL-level failures instead of silently presenting a
successful-looking report. The final job record contains search/fetch
metadata, source findings, usage statistics, and the last error when a run
fails or pauses.

## Web backend routing

When `web_search_engine = "internal"`, the engine uses the runtime-injected
search and fetch routers. The routers read host-managed `internal` entries
from `mcp.json` and construct only the known `exa` and `parallel` adapters.
Those MCP tools stay behind the manager and are never exposed as generic model
tools. If both primary adapters fail, the native CloakBrowser adapter opens an
isolated tab for the single request, extracts the result, and closes the tab.

Search and fetch share the persisted balance file
`~/.solomon/websearch-usage.json`. A primary attempt is reserved before the
call, so failures count toward usage. The scheduler prefers the backend with
the lower count, remembers the backend that should be tried next after a
fallback, and clears counts and preference when the UTC month changes. If the
file cannot be updated, a process-local volatile store preserves routing for
the current process.

Every normalized result carries provider/adapter, fallback, and attempt
metadata where the backend supports it. The research engine also stores URL
attempt outcomes such as fetch failure, empty content, extraction failure,
low-quality content, robots.txt blocks, and successful extraction.

Pages fetched directly by Solomon follow the host's `robots.txt` (the
`solomon` group, otherwise `*`; longest match wins, `*` and `$` supported) and
wait at least one second between requests to the same host, or the declared
`Crawl-delay` up to ten seconds. A missing or unreadable `robots.txt` allows
the fetch. Under per-link web approval the check is skipped, since every page
is approved by the user. Pages fetched through the `internal` routers are left
to the providers.

## Persistence and concurrency

Project records are stored at:

```text
~/.solomon/projects/<project-id>/research/<slug>.json
~/.solomon/projects/<project-id>/research/<slug>.html
```

The manager owns the in-memory active-record map and protects it with a
mutex. The background engine never mutates a record that is visible to a
status caller. Each progress or terminal update clones the record and all
its slices while holding the lock, replaces the stored snapshot, unlocks,
and then persists the independent value. `Get`, `Start`, `Resume`, and
callbacks also receive independent snapshots.

This contract is required because the terminal and GUI can poll status while
the research goroutine is updating progress. It prevents the Linux race
detector failure that occurred when `ResearchStatus` read a `JobRecord` while
`updateProgress` wrote it.

## Code map

| Area | Entry point |
|------|-------------|
| Job lifecycle | [`internal/research/job.go`](../../internal/research/job.go) |
| Engine rounds | [`internal/research/engine.go`](../../internal/research/engine.go), [`internal/research/round.go`](../../internal/research/round.go), [`internal/research/queries.go`](../../internal/research/queries.go) |
| Claims, options and report | [`internal/research/ledger.go`](../../internal/research/ledger.go), [`internal/research/options.go`](../../internal/research/options.go), [`internal/research/report.go`](../../internal/research/report.go) |
| Web routing | [`internal/research/web.go`](../../internal/research/web.go), [`internal/research/politeness.go`](../../internal/research/politeness.go), [`internal/webfetch/robots.go`](../../internal/webfetch/robots.go), [`internal/search/router.go`](../../internal/search/router.go), [`internal/webfetch/router.go`](../../internal/webfetch/router.go) |
| Runtime callbacks | [`internal/agent/runtime/researchmanager.go`](../../internal/agent/runtime/researchmanager.go) |
| Native tool handlers | [`internal/agent/tools/deep_research.go`](../../internal/agent/tools/deep_research.go), [`internal/agent/tools/research_status.go`](../../internal/agent/tools/research_status.go) |
| Slash command | [`internal/agent/commands/research.go`](../../internal/agent/commands/research.go) |
| HTTP project API | [`internal/server/project_api.go`](../../internal/server/project_api.go) |
| HTML renderer | [`internal/research/html/`](../../internal/research/html/) |
| Cross-surface regression | [`test/web_surfaces_test.go`](../../test/web_surfaces_test.go) |

## See also

- [Native tools](native-tools.md)
- [MCP integration](mcp-integration.md)
- [Runtime — orchestration](runtime-orchestration.md)
- [Data layout](../user-guide/data-layout.md)
- [Configuration — deep research](../user-guide/configuration.md#deep-research)
