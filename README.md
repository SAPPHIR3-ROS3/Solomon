<p align="center">
  <img src="icon.png" width="160" alt="Solomon">
</p>

<h1 align="center">Solomon</h1>

<p align="center">
  <b>The AI agent that runs on your machine, with the model you choose.</b><br/>
  Written in Go for your terminal, desktop, browser, phone, editor and CI.
</p>

<p align="center">
  <a href="https://github.com/SAPPHIR3-ROS3/Solomon/releases"><img src="https://img.shields.io/github/v/release/SAPPHIR3-ROS3/Solomon?color=6f42c1&label=release" alt="Latest release"></a>
  <a href="https://go.dev/"><img src="https://img.shields.io/badge/Go-1.27.5+-00ADD8?logo=go&logoColor=white" alt="Go 1.27.5+"></a>
  <img src="https://img.shields.io/badge/platform-linux%20%7C%20macOS%20%7C%20windows-lightgrey" alt="Platforms">
  <a href="https://opensource.org/licenses/MIT"><img src="https://img.shields.io/badge/License-MIT-blue.svg" alt="License: MIT"></a>
  <img src="https://img.shields.io/badge/status-early%20release-orange" alt="Status: early release">
</p>

<p align="center">
  <a href="#quickstart">Quickstart</a> ·
  <a href="#what-makes-it-different">What makes it different</a> ·
  <a href="#one-agent-everywhere">Interfaces</a> ·
  <a href="#how-it-works">How it works</a> ·
  <a href="docs/README.md">Docs</a> ·
  <a href="https://sapphir3-ros3.github.io/Solomon/">Website</a>
</p>

<p align="center">
  <img src="site/assets/gui.gif" width="860" alt="The Solomon web app: the agent adds a limit to a login endpoint, runs the tests, then answers a second request with an interactive chart">
  <br/><sub>The real app running a scripted demo model. Waits are shortened.</sub>
</p>

Solomon reads your project, edits files, runs commands, searches the web and hands work to other agents. Connect any OpenAI-compatible or Anthropic API, a model running on your own hardware, or your ChatGPT, Claude or Cursor account. Chats, plans and settings stay on your computer in `~/.solomon`.

> [!WARNING]
> **Early release.** Commands, behavior and file formats can still change. Please [report what breaks](https://github.com/SAPPHIR3-ROS3/Solomon/issues).

## Quickstart

**macOS / Linux**

```bash
curl -fsSL https://raw.githubusercontent.com/SAPPHIR3-ROS3/Solomon/main/scripts/install.sh | bash
```

**Windows (PowerShell)**

```powershell
irm https://raw.githubusercontent.com/SAPPHIR3-ROS3/Solomon/main/scripts/install.ps1 | iex
```

**Start in any project**

```bash
cd /path/to/your/project
solomon .
```

The first run asks for a provider and a model. Then try one of these:

```text
Explain how this project starts, and show me the files that matter
Find every HTTP call without a timeout and fix them
/research Which embedded databases fit a Go desktop app?
```

`/help` lists every command. For other ways to install, see [Installation and PATH](docs/user-guide/installation.md).

## What makes it different

### It writes a program instead of calling tools one by one

In agent mode, the model writes a short Go script and Solomon runs it in a WebAssembly sandbox. One model turn can search, read files in parallel, edit and test. Only what the script prints goes back to the model, so bulky intermediate results stay out of its context.

```go
package main

import (
	"fmt"
	"sdk"
	"strings"
)

func main() {
	files, _ := sdk.GrepFiles(`http\.Get\(`, "find unbounded HTTP calls")
	calls, _ := sdk.Parallel(len(files), func(i int) (int, error) {
		src, err := sdk.ReadFile(files[i], "count calls without a timeout")
		return strings.Count(src, "http.Get("), err
	})
	for i, call := range calls {
		fmt.Println(files[i], call.Value, call.Err)
	}
	tests, _ := sdk.ShellResult("go test ./...", "check the baseline")
	fmt.Println("tests exit", tests.Exit)
}
```

### You can go back

Every message and tool step has a checkpoint such as `[#012]`. `/goto 12` returns the chat to that point and restores the files changed with Solomon's edit tools. The path you left is kept as a branch, so you can return to it. Shell commands that name the files they change, such as `mv`, `rm` and `sed -i`, are undone too; Solomon warns you when a command may have changed something else.

<p align="center">
  <img src="site/assets/terminal.gif" width="860" alt="Solomon in the terminal: the agent writes a Go script, edits two files and runs the tests, then /goto 1 returns the chat and files to an earlier checkpoint">
</p>

### Its answers can be things you use

In the web and desktop apps, a reply can contain an interactive chart, a form, a calculator, a step-by-step explainer, UI mockups to choose from or a before/after slider. With a suitable model, Solomon also generates images and video. You can attach videos as well as images: every model receives a transcript of the speech, and models without video input receive timed frames in place of the file. It can read, search, merge and annotate PDFs too.

### Its research shows its evidence

`/research` works in the background, looks for gaps and searches again. A fact counts as verified when a primary source states it or two independent sources agree. Disagreements are marked as disputed. You get an HTML report with its sources, and paused jobs can be resumed.

### You decide how far it can go

Set separate limits for files, web and commands. By default, the model's commands run in the operating system's own sandbox, or in Docker or Podman on Linux if you choose them, and leaving it needs your approval. If the sandbox is unavailable, a sandboxed command fails instead of quietly running on your computer.

| Control | From strictest to most open |
|---|---|
| **Files** | None → Workspace → User → System |
| **Web** | None → Ask → Ask for new links → Open |
| **Usage** | Read only → Ask first → Ask for execution → Full access |

API keys and login tokens live in an [encrypted vault](docs/architecture/vault.md) on Windows, Linux and macOS, with an optional master password. It needs the `solomonh` helper, which the installer offers to set up.

### It can delegate

Subagents take on part of a job, inline or in the background, and each can use a different model. Send a quick search to a cheap model and keep the strongest one for the hard part. `/agents` shows everything that is running, across all your projects.

### You can ask it to change itself

Ask Solomon to redesign its own web interface. It prepares the source, edits it and reloads the page live without interrupting your chats, and it can switch back to the original. This needs Node.js.

Add [skills](docs/user-guide/usage-and-commands.md#installing-skills), MCP servers and your own rules, or keep the `AGENTS.md` you already have.

## One agent, everywhere

| Where | How | Good for |
|---|---|---|
| **Terminal** | `solomon .` | Working beside your shell, with `@file` mentions and pasted images |
| **Desktop** | `solomon desktop` | Chat, code editor, terminal and Git in one window |
| **Browser** | `solomon server start` | The same workspace from another computer |
| **Phone** | Open the server address | Following or steering a job away from your desk |
| **Editor** | `solomon acp` | Any client that supports the [Agent Client Protocol](docs/user-guide/acp.md) |
| **CI** | `solomon exec --jsonl "…"` | Scripts and pipelines with JSON events and stable exit codes |

The terminal, desktop, browser and phone share the same projects and chats.

<details>
<summary><b>Install the web app on your phone</b></summary>

Open Solomon using your server's HTTPS address. On Android, choose **Install app** in Chrome's menu. On iPhone, open Solomon in Safari, choose **Add to Home Screen**, and enable **Open as Web App** if shown. If you previously added a shortcut, remove it and install Solomon again.

If you normally connect over HTTP on your LAN or tailnet, use an HTTPS reverse proxy for the Solomon server. See [Phone and remote access](docs/user-guide/phone-and-remote-access.md).

</details>

<details>
<summary><b>Use it in CI</b></summary>

```bash
solomon exec "summarize the README"
solomon temp exec "explain this stack trace"
solomon exec --jsonl --fail-on-tool-error "run go test ./..."
```

With `--json` or `--jsonl`, stdout contains only JSON. Exit codes are `0` success, `2` usage, `3` configuration, `4` API, `5` tool error and `6` timeout or cancellation. Start from the [GitHub Actions example](docs/development/ci-github-actions.example.yml).

</details>

## Small things that add up

- **`/btw`** asks a side question while the main answer is still streaming.
- **`/terminal on`** turns the prompt into a shell, with the agent one `!` away.
- **Plans are files** with checkable tasks, so they outlive the chat that created them.
- **Quota bars** show whether you are using a subscription faster than it refills.
- **A built-in headless browser** lets the agent click through pages and inspect network, console and performance.
- **Long tool output** is shortened for the model and saved in full on disk, where it can be read later.
- **Models without tool calling** can still use tools through an XML fallback.

The [feature catalog](docs/features.md) has the rest.

## How it works

```mermaid
flowchart TB
  user(["You"])

  subgraph clients["Interfaces"]
    terminal["Terminal"]
    gui["Desktop, browser and phone"]
    editor["Editor (solomon acp)"]
    headless["CI (solomon exec)"]
  end

  user --> terminal & gui & editor & headless

  subgraph daemon["Local daemon (solomon server)"]
    pty["Terminal sessions"]
    chat["Chat API"]
    acp["ACP server"]
    console["One-shot runs"]
  end

  terminal --> pty
  gui -->|"WebSocket"| pty
  gui -->|"HTTP + SSE"| chat
  pty --> runtime["Agent runtime"]
  chat --> runtime
  editor --> acp --> runtime
  headless --> console --> runtime

  runtime <-->|"streamed turns"| providers["Your models"]
  runtime -->|"orchestrate"| script["Go script in WASM"]
  runtime -->|"direct tools"| policy
  script --> policy{"Files, Web and Usage limits"}
  policy --> tools["Files, web, media and MCP"]
  policy --> shell["Commands in the OS sandbox"]
  runtime <--> storage[("Local state (~/.solomon)")]
  vault[("Encrypted vault")] -->|"keys"| daemon
```

Read the [architecture overview](docs/architecture/overview.md), or follow [one agent turn](docs/architecture/agent-turn-pipeline.md) from prompt to result.

## Build from source

```bash
git clone https://github.com/SAPPHIR3-ROS3/Solomon.git
cd Solomon
make build     # ./solomon
make test      # full test suite
make install   # full local install with integrations
```

Contributions are welcome. Start with the [contributor guide](docs/development/contributing.md) and the [cookbook](docs/development/cookbook.md).

## Documentation

| I want to… | Read |
|---|---|
| Learn the commands | [Usage and commands](docs/user-guide/usage-and-commands.md) |
| Set up providers, search and permissions | [Configuration](docs/user-guide/configuration.md) |
| Teach Solomon my project's rules | [Project instructions](docs/user-guide/project-instructions.md) |
| Fix a problem | [Troubleshooting](docs/user-guide/troubleshooting.md) |
| Find my way around the code | [Package index](docs/architecture/package-index.md) |
| See what is planned | [Planned features](docs/features.md#planned-features-in-the-future) |

## License

Released under the [MIT License](LICENSE).

## Acknowledgements

<details>
<summary><b>Projects Solomon is built on</b></summary>

Thanks to the maintainers and contributors of the projects Solomon uses. The [Go manifest](go.mod) and npm lockfiles for the [GUI](gui/package-lock.json), [Cursor integration](integrations/cursor/package-lock.json), and [Claude integration](integrations/claude/package-lock.json) record the pinned versions. The inventory includes direct runtime and development dependencies. It also credits bundled assets.

Tool output compression comes from [Headroom](https://github.com/headroomlabs-ai/headroom) by the Headroom Contributors. Solomon ports its algorithms to Go: how many items to keep, and which JSON items, log lines and search matches matter most. The [notice](internal/compression/NOTICE) lists the ported parts and the changes. Thank you for designing them and sharing them under Apache-2.0.

| License | Projects and packages |
| --- | --- |
| Apache-2.0 | `github.com/openai/openai-go/v3`, `github.com/tetratelabs/wazero`, `@connectrpc/connect-node`, `pdfjs-dist`, `playwright-core`, `typescript`, [Headroom compression algorithms](internal/compression/NOTICE) |
| Apache-2.0 and MIT (code), CC-BY-4.0 (non-specification documentation) | `github.com/modelcontextprotocol/go-sdk` |
| BSD-2-Clause | `github.com/gen2brain/gav1d`, `github.com/godbus/dbus/v5`, `github.com/gorilla/websocket` |
| BSD-3-Clause | `github.com/gofrs/flock`, `golang.org/x/crypto`, `golang.org/x/image`, `golang.org/x/net`, `golang.org/x/oauth2`, `golang.org/x/sys`, `golang.org/x/term`, `google.golang.org/protobuf` |
| MIT | `github.com/anthropics/anthropic-sdk-go`, `github.com/charmbracelet/bubbletea`, `github.com/charmbracelet/lipgloss`, `github.com/charmbracelet/x/ansi`, `github.com/chzyer/readline`, `github.com/creack/pty`, `github.com/gen2brain/aac`, `github.com/gen2brain/demux`, `github.com/gen2brain/h264`, `github.com/gen2brain/h265`, `github.com/JohannesKaufmann/html-to-markdown/v2`, `github.com/klippa-app/go-pdfium`, `github.com/muesli/termenv`, `github.com/ncruces/go-sqlite3`, `github.com/pelletier/go-toml/v2`, `github.com/pion/opus`, `github.com/pkoukk/tiktoken-go`, `github.com/rivo/uniseg`, `github.com/wailsapp/wails/v2`, `github.com/yuin/goldmark`, `@codemirror/autocomplete`, `@codemirror/commands`, `@codemirror/lang-go`, `@codemirror/language`, `@codemirror/legacy-modes`, `@codemirror/search`, `@codemirror/state`, `@codemirror/view`, `@lezer/highlight`, `@mermaid-js/mermaid-cli`, `@shikijs/core`, `@shikijs/engine-oniguruma`, `@shikijs/langs`, `@shikijs/types`, `@types/node`, `@types/react-dom`, `@types/react`, `@vitejs/plugin-react`, `@xterm/addon-fit`, `@xterm/xterm`, `esbuild`, `katex`, `mermaid`, `@mermaid-js/layout-elk`, `@mermaid-js/plugin-math`, `react-dom`, `react-markdown`, `react`, `rehype-katex`, `remark-gfm`, `remark-math`, `vite`, [Anime.js](site/assets/vendor/anime-LICENSE.md), [VSCode Icons](gui/public/vscode-icons/LICENSE.txt), [Cursor Agent protocol definitions and Go bindings](internal/auth/cursor/agentproto/NOTICE) |
| MIT and BSD-3-Clause | `github.com/gen2brain/vpx` |
| MIT and Apache-2.0 (per file) | `gopkg.in/yaml.v3` |
| MIT for the wrapper. See [CloakBrowser](https://github.com/CloakHQ/CloakBrowser) for binary terms. | [CloakBrowser](https://github.com/CloakHQ/CloakBrowser/blob/main/LICENSE) |
| OFL-1.1 | [Inter](https://github.com/rsms/inter/blob/master/LICENSE.txt), [Instrument Serif](https://github.com/google/fonts/blob/main/ofl/instrumentserif/OFL.txt), and [JetBrains Mono](https://github.com/JetBrains/JetBrainsMono/blob/master/OFL.txt) |
| [Anthropic commercial terms](https://www.anthropic.com/legal/commercial-terms) | `@anthropic-ai/claude-agent-sdk` |
| [Cursor SDK terms](https://cursor.com/terms-of-service) | `@cursor/sdk` |

</details>
