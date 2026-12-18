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

Thanks to the maintainers and contributors of the projects Solomon uses. The [Go manifest](go.mod) and npm lockfiles for the [GUI](gui/package-lock.json), [Cursor integration](integrations/cursor/package-lock.json), and [Claude integration](integrations/claude/package-lock.json) record the pinned versions. The inventory includes direct runtime and development dependencies.

### Go modules

| License | Module |
| --- | --- |
| Apache-2.0 | `github.com/openai/openai-go/v2`, `github.com/tetratelabs/wazero` |
| Apache-2.0 and MIT (code), CC-BY-4.0 (non-specification documentation) | `github.com/modelcontextprotocol/go-sdk` |
| BSD-2-Clause | `github.com/godbus/dbus/v5`, `github.com/gorilla/websocket` |
| BSD-3-Clause | `github.com/gofrs/flock`, `golang.org/x/image`, `golang.org/x/net`, `golang.org/x/oauth2`, `golang.org/x/sys`, `golang.org/x/term`, `google.golang.org/protobuf` |
| MIT | `github.com/anthropics/anthropic-sdk-go`, `github.com/charmbracelet/bubbletea`, `github.com/charmbracelet/lipgloss`, `github.com/charmbracelet/x/ansi`, `github.com/chzyer/readline`, `github.com/creack/pty`, `github.com/JohannesKaufmann/html-to-markdown/v2`, `github.com/klippa-app/go-pdfium`, `github.com/muesli/termenv`, `github.com/ncruces/go-sqlite3`, `github.com/pelletier/go-toml/v2`, `github.com/pkoukk/tiktoken-go`, `github.com/rivo/uniseg`, `github.com/wailsapp/wails/v2`, `github.com/yuin/goldmark` |
| MIT and Apache-2.0 (per file) | `gopkg.in/yaml.v3` |

### npm packages

| License | Package |
| --- | --- |
| Apache-2.0 | `@connectrpc/connect-node`, `pdfjs-dist`, `playwright-core`, `typescript` |
| MIT | `@codemirror/autocomplete`, `@codemirror/commands`, `@codemirror/lang-go`, `@codemirror/language`, `@codemirror/legacy-modes`, `@codemirror/search`, `@codemirror/state`, `@codemirror/view`, `@lezer/highlight`, `@mermaid-js/mermaid-cli`, `@mermaid-js/mermaid-zenuml`, `@shikijs/core`, `@shikijs/engine-oniguruma`, `@shikijs/langs`, `@shikijs/types`, `@types/node`, `@types/react-dom`, `@types/react`, `@vitejs/plugin-react`, `@xterm/addon-fit`, `@xterm/xterm`, `esbuild`, `katex`, `mermaid`, `react-dom`, `react-markdown`, `react`, `rehype-katex`, `remark-gfm`, `remark-math`, `vite` |
| [Anthropic commercial terms](https://www.anthropic.com/legal/commercial-terms) | `@anthropic-ai/claude-agent-sdk` |
| [Cursor SDK terms](https://cursor.com/terms-of-service) | `@cursor/sdk` |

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
