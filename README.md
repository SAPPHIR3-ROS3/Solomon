<p align="center">
  <img src="icon.png" width="180" alt="Solomon">
</p>

<h1 align="center">Solomon</h1>

<p align="center">
  <b>A local-first terminal agent for any LLM.</b><br/>
  One Go binary. Your provider, your keys, your workspace.
</p>

<p align="center">
  <a href="https://github.com/SAPPHIR3-ROS3/Solomon/releases"><img src="https://img.shields.io/github/v/release/SAPPHIR3-ROS3/Solomon?color=6f42c1&label=release" alt="Latest release"></a>
  <a href="https://go.dev/"><img src="https://img.shields.io/badge/Go-1.27.3+-00ADD8?logo=go&logoColor=white" alt="Go 1.27.3+"></a>
  <img src="https://img.shields.io/badge/platform-linux%20%7C%20macOS%20%7C%20windows-lightgrey" alt="Platforms">
  <a href="https://opensource.org/licenses/MIT"><img src="https://img.shields.io/badge/License-MIT-blue.svg" alt="License: MIT"></a>
  <img src="https://img.shields.io/badge/status-early%20release-orange" alt="Status: early release">
</p>

<p align="center">
  <a href="https://sapphir3-ros3.github.io/Solomon/">Website</a> ·
  <a href="#quickstart">Quickstart</a> ·
  <a href="#features">Features</a> ·
  <a href="#what-makes-it-different">What makes it different</a> ·
  <a href="#how-it-works">How it works</a> ·
  <a href="docs/README.md">Documentation</a>
</p>

> [!WARNING]
> **Early release — preview software, not production-ready.** APIs, behavior, and on-disk formats may change without notice. Expect rough edges and [open an issue](https://github.com/SAPPHIR3-ROS3/Solomon/issues) with feedback.

---

## Why Solomon

Most coding agents are tied to one vendor, one IDE, or one hosted service. Solomon is a **terminal harness** that attaches to your project and talks to whatever model you choose: any OpenAI-compatible endpoint, the Anthropic Messages API, or your existing ChatGPT, Claude, and Cursor subscriptions.

Everything it knows about your work — config, sessions, plans, skills, logs — lives under `~/.solomon`, keyed by workspace, and never inside your repository.

| | |
|---|---|
| **Local-first** | State stays on your machine under `~/.solomon`, partitioned per project |
| **Bring your own model** | OpenAI-compatible APIs, Anthropic, ChatGPT Sub, Claude Sub, Cursor Sub |
| **Code mode** | The agent writes Go scripts that batch file, shell, and search operations in a WASM sandbox |
| **Scriptable** | `solomon exec --jsonl` for pipelines and CI with stable exit codes |
| **Extensible** | Skills, MCP servers, custom rules, and `AGENTS.md` instructions |

## Quickstart

**macOS / Linux**

```bash
curl -fsSL https://raw.githubusercontent.com/SAPPHIR3-ROS3/Solomon/main/scripts/install.sh | bash
```

**Windows (PowerShell)**

```powershell
irm https://raw.githubusercontent.com/SAPPHIR3-ROS3/Solomon/main/scripts/install.ps1 | iex
```

Then open any project and start a session:

```bash
cd /path/to/your/project
solomon .
```

The first run launches an interactive setup for provider, API key, and model. Prefer Go directly? `go install github.com/SAPPHIR3-ROS3/Solomon/v2026/cmd/solomon@latest` — see [Installation and PATH](docs/user-guide/installation.md) for details.

```text
/agent      agent mode: orchestrate, searchTools, subagents
/chat       chat mode: web search, docs, research
/connect    add a provider
/models     switch model
/help       full command list
```

## Features

<table>
<tr>
<td width="50%" valign="top">

### Agent at work
- Read, edit, create, rename, and delete files
- Glob and regexp search in one `find` tool
- Real shell commands with timeouts
- Nested **subagents**, sync or in background
- Durable **plans** with a `buildPlan` handoff

</td>
<td width="50%" valign="top">

### Knowledge and the web
- Web search: DuckDuckGo, SearxNG, Google PSE, Brave, Bing, or Exa/Parallel
- URL fetch with markdown conversion
- **Deep research** jobs with evidence checks and HTML reports
- Embedded docs search with `/docs`

</td>
</tr>
<tr>
<td width="50%" valign="top">

### A REPL built for work
- Multiline input, streaming output, reasoning display
- `@file` mentions and clipboard images
- Checkpoints with `/goto` rewind and branches
- `/btw` side questions while the model streams
- Shell-first mode with `/terminal on`

</td>
<td width="50%" valign="top">

### Beyond the terminal
- `solomon exec` one-shot and ephemeral runs
- `--json` / `--jsonl` output for CI
- Local server for the web GUI and desktop client
- Reachable on loopback, LAN, and Tailscale
- Built-in release updates and config backup

</td>
</tr>
</table>

The full, ranked catalog lives in [docs/features.md](docs/features.md).

### Install the web app on your phone

Open Solomon using your server's HTTPS address. On Android, choose **Install app** in Chrome's menu. On iPhone, open Solomon in Safari, choose **Add to Home Screen**, and enable **Open as Web App** if shown. If you previously added a shortcut, remove it and install Solomon again.

If you normally connect over HTTP on your LAN or tailnet, use an HTTPS reverse proxy for the Solomon server.

## What makes it different

- **Checkpoint rewind** — every turn gets an id like `[#012]`; `/goto` rewinds or forks the transcript instead of starting over.
- **Plans as artifacts** — plans are files with checkable todos, not just a read-only mode.
- **Tool output spill** — oversized results are truncated for the model but saved in full to a local path it can read later.
- **Fail-closed streaming** — inconsistent SSE chunks are rejected so the saved transcript always stays coherent.
- **Dual transcript for skills** — `/skill:name` stays readable in history while the model receives the expanded skill.
- **Safe skill installs** — only `skills add` commands pass, executed as argv and never through `sh -c`.
- **Legacy XML tool calling** — a fallback, or a forced mode, for backends without reliable native function calling.

## How it works

```mermaid
flowchart LR
  user([You]) --> repl[REPL / exec / GUI]
  repl --> runtime[Agent runtime]
  runtime --> llm[LLM layer]
  llm --> providers[(OpenAI-compatible<br/>Anthropic<br/>ChatGPT / Claude / Cursor Sub)]
  runtime --> orch[orchestrate<br/>Go to WASM sandbox]
  orch --> tools[Files · Shell · Search · Web · Plans]
  runtime --> ext[Skills · MCP · AGENTS.md]
  runtime --> store[(~/.solomon<br/>sessions · plans · logs)]
```

Each message starts a turn: Solomon streams the reply, runs any tool calls, feeds the results back, and loops until the model is done. In agent mode the model discovers tools with `searchTools` and chains many operations in one `orchestrate` script, keeping round trips and context usage low. Details: [Architecture overview](docs/architecture/overview.md) and [Agent turn pipeline](docs/architecture/agent-turn-pipeline.md).

## Headless and CI

```bash
solomon exec "summarize the README"
solomon temp exec "explain this stack trace"
solomon exec --jsonl --fail-on-tool-error "run go test ./..."
```

Machine mode writes JSON only to stdout and uses stable exit codes (`0` ok, `3` config, `4` API, `5` tool policy, `6` timeout). A ready-made workflow is in [ci-github-actions.example.yml](docs/development/ci-github-actions.example.yml).

## Build from source

```bash
git clone https://github.com/SAPPHIR3-ROS3/Solomon.git
cd Solomon
make build     # ./solomon
make test      # full test suite
make install   # full local install with integrations
```

## Documentation

| Topic | Where |
|---|---|
| Install | [Installation and PATH](docs/user-guide/installation.md) |
| First steps | [Usage and commands](docs/user-guide/usage-and-commands.md#quickstart) |
| Configuration | [Providers, web search, tools](docs/user-guide/configuration.md) |
| Project instructions | [AGENTS.md and custom rules](docs/user-guide/project-instructions.md) |
| Architecture | [Overview](docs/architecture/overview.md) · [Package index](docs/architecture/package-index.md) |
| Troubleshooting | [Common problems and diagnostics](docs/user-guide/troubleshooting.md) |
| Contributing | [Contributor guide](docs/development/contributing.md) · [Cookbook](docs/development/cookbook.md) · [Testing](docs/development/testing.md) |
| Roadmap | [Planned features](docs/features.md#planned-features-in-the-future) |

## License

Released under the [MIT License](LICENSE).

## Acknowledgements

Thanks to the maintainers and contributors of the projects Solomon uses. The [Go manifest](go.mod) and npm lockfiles for the [GUI](gui/package-lock.json), [Cursor integration](integrations/cursor/package-lock.json), and [Claude integration](integrations/claude/package-lock.json) record the pinned versions. The inventory includes direct dependencies, locked transitive dependencies, and development tools.

### Go modules

| License | Module |
| --- | --- |
| Apache-2.0 | `github.com/go-logr/logr`, `github.com/go-logr/stdr`, `github.com/jolestar/go-commons-pool/v2`, `github.com/openai/openai-go/v2`, `github.com/pb33f/go-yaml`, `github.com/pb33f/ordered-map/v2`, `github.com/tetratelabs/wazero`, `github.com/tkrajina/go-reflector`, `go.opentelemetry.io/auto/sdk`, `go.opentelemetry.io/otel/log`, `go.opentelemetry.io/otel/metric`, `go.opentelemetry.io/otel/trace` |
| Apache-2.0 | `go.opentelemetry.io/otel` |
| Apache-2.0 and MIT (code), CC-BY-4.0 (non-specification documentation) | `github.com/modelcontextprotocol/go-sdk` |
| BSD-2-Clause | `github.com/godbus/dbus/v5`, `github.com/gorilla/websocket`, `github.com/pkg/browser`, `github.com/pkg/errors` |
| BSD-3-Clause | `github.com/bahlo/generic-list-go`, `github.com/gofrs/flock`, `github.com/google/uuid`, `github.com/yosida95/uritemplate/v3`, `golang.org/x/crypto`, `golang.org/x/image`, `golang.org/x/net`, `golang.org/x/oauth2`, `golang.org/x/sync`, `golang.org/x/sys`, `golang.org/x/term`, `golang.org/x/text` |
| BSD-3-Clause | `golang.org/x/time`, `google.golang.org/protobuf` |
| ISC | `github.com/jchv/go-winloader` |
| MIT | `github.com/anthropics/anthropic-sdk-go`, `github.com/aymanbagabas/go-osc52/v2`, `github.com/bep/debounce`, `github.com/buger/jsonparser`, `github.com/cespare/xxhash/v2`, `github.com/charmbracelet/bubbletea`, `github.com/charmbracelet/colorprofile`, `github.com/charmbracelet/lipgloss`, `github.com/charmbracelet/x/ansi`, `github.com/charmbracelet/x/cellbuf`, `github.com/charmbracelet/x/term`, `github.com/chzyer/readline` |
| MIT | `github.com/clipperhouse/displaywidth`, `github.com/clipperhouse/uax29/v2`, `github.com/creack/pty`, `github.com/dlclark/regexp2`, `github.com/erikgeiser/coninput`, `github.com/gabriel-vasile/mimetype`, `github.com/go-ole/go-ole`, `github.com/google/jsonschema-go`, `github.com/invopop/jsonschema`, `github.com/JohannesKaufmann/dom`, `github.com/JohannesKaufmann/html-to-markdown/v2`, `github.com/klippa-app/go-pdfium` |
| MIT | `github.com/kr/text`, `github.com/labstack/echo/v4`, `github.com/labstack/gommon`, `github.com/leaanthony/go-ansi-parser`, `github.com/leaanthony/gosod`, `github.com/leaanthony/slicer`, `github.com/leaanthony/u`, `github.com/lucasb-eyer/go-colorful`, `github.com/mattn/go-colorable`, `github.com/mattn/go-isatty`, `github.com/mattn/go-localereader`, `github.com/mattn/go-runewidth` |
| MIT | `github.com/muesli/ansi`, `github.com/muesli/cancelreader`, `github.com/muesli/termenv`, `github.com/ncruces/go-sqlite3`, `github.com/ncruces/julianday`, `github.com/pelletier/go-toml/v2`, `github.com/pkoukk/tiktoken-go`, `github.com/rivo/uniseg`, `github.com/samber/lo`, `github.com/segmentio/encoding`, `github.com/standard-webhooks/standard-webhooks/libraries`, `github.com/tidwall/gjson` |
| MIT | `github.com/tidwall/match`, `github.com/tidwall/pretty`, `github.com/tidwall/sjson`, `github.com/valyala/bytebufferpool`, `github.com/valyala/fasttemplate`, `github.com/wailsapp/go-webview2`, `github.com/wailsapp/wails/v2`, `github.com/xo/terminfo`, `github.com/yuin/goldmark` |
| MIT and Apache-2.0 (per file) | `gopkg.in/yaml.v3` |
| MIT-0 | `github.com/ncruces/go-sqlite3-wasm/v6`, `github.com/segmentio/asm` |
| Unlicense OR MIT | `git.sr.ht/~jackmordaunt/go-toast/v2` |

### npm packages

| License | Package |
| --- | --- |
| (Apache-2.0 AND BSD-3-Clause) | `@bufbuild/protobuf` |
| (MPL-2.0 OR Apache-2.0) | `dompurify` |
| 0BSD | `tslib` |
| Apache-2.0 | `@anthropic-ai/sdk`, `@chevrotain/cst-dts-gen`, `@chevrotain/gast`, `@chevrotain/regexp-to-ast`, `@chevrotain/types`, `@chevrotain/utils`, `@connectrpc/connect-node`, `@connectrpc/connect-web`, `@connectrpc/connect`, `@internationalized/date`, `@internationalized/number`, `@internationalized/string` |
| Apache-2.0 | `@opentelemetry/api`, `@react-aria/focus`, `@react-aria/interactions`, `@react-types/shared`, `@swc/helpers`, `@typescript/typescript-aix-ppc64`, `@typescript/typescript-darwin-arm64`, `@typescript/typescript-darwin-x64`, `@typescript/typescript-freebsd-arm64`, `@typescript/typescript-freebsd-x64`, `@typescript/typescript-linux-arm64`, `@typescript/typescript-linux-arm` |
| Apache-2.0 | `@typescript/typescript-linux-loong64`, `@typescript/typescript-linux-mips64el`, `@typescript/typescript-linux-ppc64`, `@typescript/typescript-linux-riscv64`, `@typescript/typescript-linux-s390x`, `@typescript/typescript-linux-x64`, `@typescript/typescript-netbsd-arm64`, `@typescript/typescript-netbsd-x64`, `@typescript/typescript-openbsd-arm64`, `@typescript/typescript-openbsd-x64`, `@typescript/typescript-sunos-x64`, `@typescript/typescript-win32-arm64` |
| Apache-2.0 | `@typescript/typescript-win32-x64`, `chevrotain`, `class-variance-authority`, `detect-libc`, `pdfjs-dist`, `playwright-core`, `react-aria`, `react-stately`, `typescript` |
| BSD-2-Clause | `entities`, `json-schema-typed` |
| BSD-3-Clause | `antlr4`, `d3-array@2.12.1`, `d3-ease`, `d3-path@1.0.9`, `d3-sankey`, `d3-shape`, `fast-uri`, `highlight.js`, `qs`, `rw`, `source-map-js` |
| EPL-2.0 OR GPL-3.0-or-later | `elkjs` |
| ISC | `@statsig/client-core`, `@statsig/js-client`, `@ungap/structured-clone`, `d3-array`, `d3-axis`, `d3-brush`, `d3-chord`, `d3-color`, `d3-contour`, `d3-delaunay`, `d3-dispatch`, `d3-drag` |
| ISC | `d3-dsv`, `d3-fetch`, `d3-force`, `d3-format`, `d3-geo`, `d3-hierarchy`, `d3-interpolate`, `d3-path`, `d3-polygon`, `d3-quadtree`, `d3-random`, `d3-scale-chromatic` |
| ISC | `d3-scale`, `d3-selection`, `d3-shape@3.2.1`, `d3-time-format`, `d3-time`, `d3-timer`, `d3-transition`, `d3-zoom`, `d3`, `delaunator`, `hast-util-from-dom`, `inherits` |
| ISC | `internmap`, `isexe`, `once`, `picocolors`, `setprototypeof`, `which`, `wrappy`, `zod-to-json-schema` |
| MIT | `@antfu/install-pkg`, `@babel/runtime`, `@braintree/sanitize-url`, `@codemirror/autocomplete`, `@codemirror/commands`, `@codemirror/lang-go`, `@codemirror/language`, `@codemirror/legacy-modes`, `@codemirror/search`, `@codemirror/state`, `@codemirror/streamparser`, `@codemirror/view` |
| MIT | `@emnapi/core`, `@emnapi/runtime`, `@emnapi/wasi-threads`, `@esbuild/aix-ppc64`, `@esbuild/android-arm64`, `@esbuild/android-arm`, `@esbuild/android-x64`, `@esbuild/darwin-arm64`, `@esbuild/darwin-x64`, `@esbuild/freebsd-arm64`, `@esbuild/freebsd-x64`, `@esbuild/linux-arm64` |
| MIT | `@esbuild/linux-arm`, `@esbuild/linux-ia32`, `@esbuild/linux-loong64`, `@esbuild/linux-mips64el`, `@esbuild/linux-ppc64`, `@esbuild/linux-riscv64`, `@esbuild/linux-s390x`, `@esbuild/linux-x64`, `@esbuild/netbsd-arm64`, `@esbuild/netbsd-x64`, `@esbuild/openbsd-arm64`, `@esbuild/openbsd-x64` |
| MIT | `@esbuild/openharmony-arm64`, `@esbuild/sunos-x64`, `@esbuild/win32-arm64`, `@esbuild/win32-ia32`, `@esbuild/win32-x64`, `@floating-ui/core`, `@floating-ui/dom`, `@floating-ui/react-dom`, `@floating-ui/react`, `@floating-ui/utils`, `@headlessui/react`, `@headlessui/tailwindcss` |
| MIT | `@hono/node-server`, `@iconify/types`, `@iconify/utils`, `@lezer/common`, `@lezer/go`, `@lezer/highlight`, `@lezer/lr`, `@marijn/find-cluster-break`, `@mermaid-js/mermaid-cli`, `@mermaid-js/mermaid-zenuml`, `@mermaid-js/parser`, `@modelcontextprotocol/sdk` |
| MIT | `@napi-rs/canvas-android-arm64`, `@napi-rs/canvas-darwin-arm64`, `@napi-rs/canvas-darwin-x64`, `@napi-rs/canvas-linux-arm-gnueabihf`, `@napi-rs/canvas-linux-arm64-gnu`, `@napi-rs/canvas-linux-arm64-musl`, `@napi-rs/canvas-linux-riscv64-gnu`, `@napi-rs/canvas-linux-x64-gnu`, `@napi-rs/canvas-linux-x64-musl`, `@napi-rs/canvas-win32-arm64-msvc`, `@napi-rs/canvas-win32-x64-msvc`, `@napi-rs/canvas` |
| MIT | `@napi-rs/wasm-runtime`, `@oxc-project/types`, `@rolldown/binding-android-arm-eabi`, `@rolldown/binding-android-arm64`, `@rolldown/binding-darwin-arm64`, `@rolldown/binding-darwin-x64`, `@rolldown/binding-freebsd-x64`, `@rolldown/binding-linux-arm-gnueabihf`, `@rolldown/binding-linux-arm64-gnu`, `@rolldown/binding-linux-arm64-musl`, `@rolldown/binding-linux-ppc64-gnu`, `@rolldown/binding-linux-s390x-gnu` |
| MIT | `@rolldown/binding-linux-x64-gnu`, `@rolldown/binding-linux-x64-musl`, `@rolldown/binding-openharmony-arm64`, `@rolldown/binding-wasm32-wasi`, `@rolldown/binding-win32-arm64-msvc`, `@rolldown/binding-win32-x64-msvc`, `@rolldown/pluginutils`, `@shikijs/core`, `@shikijs/engine-oniguruma`, `@shikijs/langs`, `@shikijs/primitive`, `@shikijs/types` |
| MIT | `@shikijs/vscode-textmate`, `@stablelib/base64`, `@tanstack/react-virtual`, `@tanstack/virtual-core`, `@tybys/wasm-util`, `@types/d3-array`, `@types/d3-axis`, `@types/d3-brush`, `@types/d3-chord`, `@types/d3-color`, `@types/d3-contour`, `@types/d3-delaunay` |
| MIT | `@types/d3-dispatch`, `@types/d3-drag`, `@types/d3-dsv`, `@types/d3-ease`, `@types/d3-fetch`, `@types/d3-force`, `@types/d3-format`, `@types/d3-geo`, `@types/d3-hierarchy`, `@types/d3-interpolate`, `@types/d3-path`, `@types/d3-polygon` |
| MIT | `@types/d3-quadtree`, `@types/d3-random`, `@types/d3-scale-chromatic`, `@types/d3-scale`, `@types/d3-selection`, `@types/d3-shape`, `@types/d3-time-format`, `@types/d3-time`, `@types/d3-timer`, `@types/d3-transition`, `@types/d3-zoom`, `@types/d3` |
| MIT | `@types/debug`, `@types/estree-jsx`, `@types/estree`, `@types/geojson`, `@types/hast`, `@types/katex`, `@types/mdast`, `@types/ms`, `@types/node`, `@types/react-dom`, `@types/react`, `@types/trusted-types` |
| MIT | `@types/unist`, `@upsetjs/venn.js`, `@vitejs/plugin-react`, `@xterm/addon-fit`, `@xterm/xterm`, `@zenuml/core`, `accepts`, `ajv-formats`, `ajv`, `aria-hidden`, `bail`, `body-parser` |
| MIT | `bytes`, `call-bind-apply-helpers`, `call-bound`, `ccount`, `character-entities-html4`, `character-entities-legacy`, `character-entities`, `character-reference-invalid`, `clsx`, `color-name`, `color-string`, `comma-separated-tokens` |
| MIT | `commander`, `content-disposition`, `content-type`, `cookie-signature`, `cookie`, `cors`, `cose-base`, `crelt`, `cross-spawn`, `csstype`, `cytoscape-cose-bilkent`, `cytoscape-fcose` |
| MIT | `cytoscape`, `dagre-d3-es`, `dayjs`, `debug`, `decode-named-character-reference`, `depd`, `dequal`, `devlop`, `dunder-proto`, `ee-first`, `encodeurl`, `es-define-property` |
| MIT | `es-errors`, `es-object-atoms`, `es-toolkit`, `esbuild`, `escape-html`, `escape-string-regexp`, `estree-util-is-identifier-name`, `etag`, `eventsource-parser`, `eventsource`, `express-rate-limit`, `express` |
| MIT | `extend`, `fast-deep-equal`, `fdir`, `finalhandler`, `forwarded`, `fresh`, `fsevents`, `function-bind`, `get-intrinsic`, `get-proto`, `gopd`, `hachure-fill` |
| MIT | `has-symbols`, `hasown`, `hast-util-from-html-isomorphic`, `hast-util-from-html`, `hast-util-from-parse5`, `hast-util-is-element`, `hast-util-parse-selector`, `hast-util-to-html`, `hast-util-to-jsx-runtime`, `hast-util-to-text`, `hast-util-whitespace`, `hastscript` |
| MIT | `hono`, `html-to-image`, `html-url-attributes`, `html-void-elements`, `http-errors`, `iconv-lite`, `import-meta-resolve`, `inline-style-parser`, `ip-address`, `ipaddr.js`, `is-alphabetical`, `is-alphanumerical` |
| MIT | `is-decimal`, `is-hexadecimal`, `is-plain-obj`, `is-promise`, `jose`, `jotai`, `json-schema-to-ts`, `json-schema-traverse`, `katex`, `khroma`, `layout-base`, `lodash-es` |
| MIT | `longest-streak`, `markdown-table`, `marked`, `math-intrinsics`, `mdast-util-find-and-replace`, `mdast-util-from-markdown`, `mdast-util-gfm-autolink-literal`, `mdast-util-gfm-footnote`, `mdast-util-gfm-strikethrough`, `mdast-util-gfm-table`, `mdast-util-gfm-task-list-item`, `mdast-util-gfm` |
| MIT | `mdast-util-math`, `mdast-util-mdx-expression`, `mdast-util-mdx-jsx`, `mdast-util-mdxjs-esm`, `mdast-util-phrasing`, `mdast-util-to-hast`, `mdast-util-to-markdown`, `mdast-util-to-string`, `media-typer`, `merge-descriptors`, `mermaid`, `micromark-core-commonmark` |
| MIT | `micromark-extension-gfm-autolink-literal`, `micromark-extension-gfm-footnote`, `micromark-extension-gfm-strikethrough`, `micromark-extension-gfm-table`, `micromark-extension-gfm-tagfilter`, `micromark-extension-gfm-task-list-item`, `micromark-extension-gfm`, `micromark-extension-math`, `micromark-factory-destination`, `micromark-factory-label`, `micromark-factory-space`, `micromark-factory-title` |
| MIT | `micromark-factory-whitespace`, `micromark-util-character`, `micromark-util-chunked`, `micromark-util-classify-character`, `micromark-util-combine-extensions`, `micromark-util-decode-numeric-character-reference`, `micromark-util-decode-string`, `micromark-util-edit-map`, `micromark-util-encode`, `micromark-util-html-tag-name`, `micromark-util-normalize-identifier`, `micromark-util-resolve-all` |
| MIT | `micromark-util-sanitize-uri`, `micromark-util-subtokenize`, `micromark-util-symbol`, `micromark-util-types`, `micromark`, `mime-db`, `mime-types`, `ms`, `nanoid`, `negotiator`, `object-assign`, `object-inspect` |
| MIT | `on-finished`, `package-manager-detector`, `parse-entities`, `parse5`, `parseurl`, `path-data-parser`, `path-key`, `path-to-regexp`, `picomatch`, `pkce-challenge`, `points-on-curve`, `points-on-path` |
| MIT | `postcss`, `property-information`, `proxy-addr`, `range-parser`, `raw-body`, `react-dom`, `react-markdown`, `react`, `rehype-katex`, `remark-gfm`, `remark-math`, `remark-parse` |
| MIT | `remark-rehype`, `remark-stringify`, `require-from-string`, `rolldown`, `roughjs`, `router`, `safer-buffer`, `scheduler`, `send`, `serve-static`, `shebang-command`, `shebang-regex` |
| MIT | `side-channel-list`, `side-channel-map`, `side-channel-weakmap`, `side-channel`, `space-separated-tokens`, `standardwebhooks`, `statuses`, `stringify-entities`, `style-mod`, `style-to-js`, `style-to-object`, `stylis` |
| MIT | `tabbable`, `tailwind-merge`, `tailwindcss`, `tinyexec`, `tinyglobby`, `toidentifier`, `trim-lines`, `trough`, `ts-algebra`, `ts-dedent`, `type-is`, `undici-types` |
| MIT | `unified`, `unist-util-find-after`, `unist-util-is`, `unist-util-position`, `unist-util-remove-position`, `unist-util-stringify-position`, `unist-util-visit-parents`, `unist-util-visit`, `unpipe`, `use-sync-external-store`, `vary`, `vfile-location` |
| MIT | `vfile-message`, `vfile`, `vite`, `w3c-keyname`, `web-namespaces`, `zod`, `zwitch` |
| MPL-2.0 | `lightningcss-android-arm64`, `lightningcss-darwin-arm64`, `lightningcss-darwin-x64`, `lightningcss-freebsd-x64`, `lightningcss-linux-arm-gnueabihf`, `lightningcss-linux-arm64-gnu`, `lightningcss-linux-arm64-musl`, `lightningcss-linux-x64-gnu`, `lightningcss-linux-x64-musl`, `lightningcss-win32-arm64-msvc`, `lightningcss-win32-x64-msvc`, `lightningcss` |
| Unlicense | `fast-sha256`, `robust-predicates` |
| [Anthropic commercial terms](https://www.anthropic.com/legal/commercial-terms) | `@anthropic-ai/claude-agent-sdk-darwin-arm64`, `@anthropic-ai/claude-agent-sdk-darwin-x64`, `@anthropic-ai/claude-agent-sdk-linux-arm64-musl`, `@anthropic-ai/claude-agent-sdk-linux-arm64`, `@anthropic-ai/claude-agent-sdk-linux-x64-musl`, `@anthropic-ai/claude-agent-sdk-linux-x64`, `@anthropic-ai/claude-agent-sdk-win32-arm64`, `@anthropic-ai/claude-agent-sdk-win32-x64`, `@anthropic-ai/claude-agent-sdk` |
| [Cursor SDK terms](https://cursor.com/terms-of-service) | `@cursor/sdk-darwin-arm64`, `@cursor/sdk-darwin-x64`, `@cursor/sdk-linux-arm64`, `@cursor/sdk-linux-x64`, `@cursor/sdk-win32-x64`, `@cursor/sdk` |

### Bundled assets and external projects

| Project | License |
| --- | --- |
| [Anime.js](site/assets/vendor/anime-LICENSE.md) | MIT |
| [VSCode Icons](gui/public/vscode-icons/LICENSE.txt) | MIT |
| [Cursor Agent protocol definitions and Go bindings](internal/auth/cursor/agentproto/NOTICE) | MIT |
| [Inter](https://github.com/rsms/inter/blob/master/LICENSE.txt), [Instrument Serif](https://github.com/google/fonts/blob/main/ofl/instrumentserif/OFL.txt), and [JetBrains Mono](https://github.com/JetBrains/JetBrainsMono/blob/master/OFL.txt) | OFL-1.1 |
| [CloakBrowser](https://github.com/CloakHQ/CloakBrowser/blob/main/LICENSE) | MIT for the wrapper. See [CloakBrowser](https://github.com/CloakHQ/CloakBrowser) for binary terms. |
| [SQLite](https://www.sqlite.org/copyright.html) | Public domain for SQLite itself. The Go and WASM wrappers have separate licenses listed above. |
| [PDFium](https://pdfium.googlesource.com/pdfium/+/refs/heads/main/LICENSE) | BSD-3-Clause, with separate notices for third-party code. |

### Bundled syntax grammar sources

| License | Project |
| --- | --- |
| Apache-2.0 | [moby/moby](https://github.com/moby/moby) |
| BSD-3-Clause | [dart-lang/dart-syntax-highlight](https://github.com/dart-lang/dart-syntax-highlight) |
| EPL-2.0 | [redhat-developer/vscode-java](https://github.com/redhat-developer/vscode-java) |
| MIT | [daaain/Handlebars](https://github.com/daaain/Handlebars), [davidrios/pug-tmbundle](https://github.com/davidrios/pug-tmbundle), [dotenv-org/dotenv-vscode](https://github.com/dotenv-org/dotenv-vscode), [dotnet/csharp-tmLanguage](https://github.com/dotnet/csharp-tmLanguage), [dotnet/roslyn](https://github.com/dotnet/roslyn), [dustypomerleau/rust-syntax](https://github.com/dustypomerleau/rust-syntax), [emilast/vscode-logfile-highlighter](https://github.com/emilast/vscode-logfile-highlighter), [ionide/ionide-fsgrammar](https://github.com/ionide/ionide-fsgrammar), [James-Yu/LaTeX-Workshop](https://github.com/James-Yu/LaTeX-Workshop), [jeff-hykin/better-c-syntax](https://github.com/jeff-hykin/better-c-syntax), [jeff-hykin/better-cpp-syntax](https://github.com/jeff-hykin/better-cpp-syntax), [jeff-hykin/better-objc-syntax](https://github.com/jeff-hykin/better-objc-syntax) |
| MIT | [jeff-hykin/better-objcpp-syntax](https://github.com/jeff-hykin/better-objcpp-syntax), [jeff-hykin/better-shell-syntax](https://github.com/jeff-hykin/better-shell-syntax), [jeff-hykin/better-snippet-syntax](https://github.com/jeff-hykin/better-snippet-syntax), [jlelong/vscode-latex-basics](https://github.com/jlelong/vscode-latex-basics), [jtbandes/swift-tmlanguage](https://github.com/jtbandes/swift-tmlanguage), [MagicStack/MagicPython](https://github.com/MagicStack/MagicPython), [microsoft/TypeScript-TmLanguage](https://github.com/microsoft/TypeScript-TmLanguage), [microsoft/vscode-markdown-tm-grammar](https://github.com/microsoft/vscode-markdown-tm-grammar), [mmims/language-batchfile](https://github.com/mmims/language-batchfile), [NVIDIA/cuda-cpp-grammar](https://github.com/NVIDIA/cuda-cpp-grammar), [PowerShell/EditorSyntax](https://github.com/PowerShell/EditorSyntax), [radium-v/Better-Less](https://github.com/radium-v/Better-Less) |
| MIT | [RedCMD/YAML-Syntax-Highlighter](https://github.com/RedCMD/YAML-Syntax-Highlighter), [REditorSupport/vscode-R-syntax](https://github.com/REditorSupport/vscode-R-syntax), [Shopify/ruby-lsp](https://github.com/Shopify/ruby-lsp), [sumneko/lua.tmbundle](https://github.com/sumneko/lua.tmbundle), [textmate/git.tmbundle](https://github.com/textmate/git.tmbundle), [tgjones/shaders-tmLanguage](https://github.com/tgjones/shaders-tmLanguage) |
| [MIT](https://github.com/JuliaEditorSupport/atom-language-julia/blob/HEAD/LICENSE.md) | [JuliaEditorSupport/atom-language-julia](https://github.com/JuliaEditorSupport/atom-language-julia) |
| [TextMate Bundle License](https://github.com/KapitanOczywisty/language-php/blob/HEAD/LICENSE.md) | [KapitanOczywisty/language-php](https://github.com/KapitanOczywisty/language-php) |
| [MIT](https://github.com/atom/language-clojure/blob/HEAD/LICENSE.md) | [atom/language-clojure](https://github.com/atom/language-clojure) |
| [MIT](https://github.com/atom/language-coffee-script/blob/HEAD/LICENSE.md) | [atom/language-coffee-script](https://github.com/atom/language-coffee-script) |
| [MIT](https://github.com/atom/language-sass/blob/HEAD/LICENSE.md) | [atom/language-sass](https://github.com/atom/language-sass) |
| [TextMate Bundle License](https://github.com/atom/language-xml/blob/HEAD/LICENSE.md) | [atom/language-xml](https://github.com/atom/language-xml) |
| [TextMate Bundle License](https://github.com/fadeevab/make.tmbundle/blob/HEAD/LICENSE.md) | [fadeevab/make.tmbundle](https://github.com/fadeevab/make.tmbundle) |
| [Upstream license](https://github.com/kkos/oniguruma/blob/HEAD/COPYING) | [kkos/oniguruma](https://github.com/kkos/oniguruma) |
| [MIT](https://github.com/microsoft/vscode-JSON.tmLanguage/blob/HEAD/LICENSE) | [microsoft/vscode-JSON.tmLanguage](https://github.com/microsoft/vscode-JSON.tmLanguage) |
| [TextMate Bundle License](https://github.com/microsoft/vscode-css/blob/HEAD/LICENSE.txt) | [microsoft/vscode-css](https://github.com/microsoft/vscode-css) |
| [MIT](https://github.com/microsoft/vscode-mssql/blob/HEAD/LICENSE.txt) | [microsoft/vscode-mssql](https://github.com/microsoft/vscode-mssql) |
| [Upstream terms](https://github.com/textmate/asp.vb.net.tmbundle) | [textmate/asp.vb.net.tmbundle](https://github.com/textmate/asp.vb.net.tmbundle) |
| [Upstream terms](https://github.com/textmate/c.tmbundle) | [textmate/c.tmbundle](https://github.com/textmate/c.tmbundle) |
| [Upstream terms](https://github.com/textmate/diff.tmbundle) | [textmate/diff.tmbundle](https://github.com/textmate/diff.tmbundle) |
| [Upstream terms](https://github.com/textmate/groovy.tmbundle) | [textmate/groovy.tmbundle](https://github.com/textmate/groovy.tmbundle) |
| [Upstream terms](https://github.com/textmate/html.tmbundle) | [textmate/html.tmbundle](https://github.com/textmate/html.tmbundle) |
| [Upstream terms](https://github.com/textmate/ini.tmbundle) | [textmate/ini.tmbundle](https://github.com/textmate/ini.tmbundle) |
| [Upstream terms](https://github.com/textmate/perl.tmbundle) | [textmate/perl.tmbundle](https://github.com/textmate/perl.tmbundle) |
| [MIT](https://github.com/trond-snekvik/vscode-rst/blob/HEAD/LICENSE.txt) | [trond-snekvik/vscode-rst](https://github.com/trond-snekvik/vscode-rst) |
| [MIT](https://github.com/walles/git-commit-message-plus/blob/HEAD/LICENSE) | [walles/git-commit-message-plus](https://github.com/walles/git-commit-message-plus) |
| [MIT](https://github.com/worlpaker/go-syntax/blob/HEAD/LICENSE) | [worlpaker/go-syntax](https://github.com/worlpaker/go-syntax) |
