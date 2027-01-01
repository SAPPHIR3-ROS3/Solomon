# Installation and PATH

How to install Solomon and ensure `solomon` is on your shell `PATH`.

## Requirements

- [Go](https://go.dev/) **1.27.5+** ([`go.mod`](../../go.mod))
- Node.js **22+** and npm for the native CloakBrowser fallback (the standard installer ensures them)
- Network access for the install script
- Desktop runtime: WebView2 on Windows; GTK3 and WebKit2GTK 4.1 on Linux.
  macOS uses the system WebKit runtime. The Linux installers automatically install
  missing desktop libraries and Bubblewrap on Ubuntu/Debian (including Mint and Pop!_OS),
  Fedora, Arch/Manjaro, openSUSE and Alpine, provided the enabled repositories offer
  WebKitGTK 4.1. Source builds also install the development packages. Installing
  system packages may require `sudo` or `doas` authorization. `go install` is
  not supported and fails.

The standard installer also installs the official CloakBrowser npm wrapper and
its public browser build under `~/.solomon/cloakbrowser` (roughly a few hundred
megabytes), adds the no-key Exa and Parallel internal entries to
`~/.solomon/mcp.json`, and defaults `web_search_engine` to `internal`. It also
persists the stable server port in `config.toml`, taking
`SOLOMON_SERVER_PORT` (or, on macOS and Linux, a `.env` value in the current
directory) when provided, then the port already configured, then `64000`. No API key is
required. A binary that you download or
build yourself comes without the browser; run the following separately if you want the `internal` web backend:

```bash
mkdir -p "$HOME/.solomon/cloakbrowser"
cd "$HOME/.solomon/cloakbrowser"
npm install --ignore-scripts --no-audit --no-fund cloakbrowser@0.6.5 playwright-core
CLOAKBROWSER_CACHE_DIR="$PWD/cache" npx --no-install cloakbrowser install
```

On Alpine and other musl systems install `bash` and `curl` first
(`apk add bash curl`), and use the installer as root or with `sudo` or `doas`
configured for your user. The installer adds the desktop libraries with `apk`,
the release has a desktop app built for musl, and the CloakBrowser wrapper
drives the Chromium of the system, because the CloakBrowser build needs glibc.

## Install script (recommended)

Installs Go **1.27.5+** and Node.js **22+** if needed, ensures `make` is available, configures your shell `PATH`, installs Solomon, and provisions the official CloakBrowser fallback.

On macOS, missing Node.js/npm and `make` are installed through Homebrew. On Apple Silicon, the installer starts by detecting Homebrew, or runs its official installer if missing, even when the other dependencies are already available. On Intel Macs it does this only when Node.js/npm or `make` is missing. Homebrew may require administrator credentials and Xcode Command Line Tools; if its setup fails, resolve the reported error and rerun the Solomon installer. The installed Node runtime is added to the current and future shell PATH without forcing links or using MacPorts.

**macOS / Linux:**

```bash
curl -fsSL https://raw.githubusercontent.com/SAPPHIR3-ROS3/Solomon/main/scripts/install.sh | bash
```

From a clone: `./scripts/install.sh`

**Windows (PowerShell):**

```powershell
irm https://raw.githubusercontent.com/SAPPHIR3-ROS3/Solomon/main/scripts/install.ps1 | iex
```

From a clone: `powershell -ExecutionPolicy Bypass -File .\scripts\install.ps1`

The online installer sets the execution policy bypass automatically for the
current PowerShell process; it does not change the user or machine policy.
For a local script, use the `-ExecutionPolicy Bypass -File` command above:
a blocked `.ps1` cannot change its own policy before it starts.
The installer refreshes the current process PATH after installing GNU Make,
so installation continues in the same terminal.

On Windows, the installer extends the npm wrapper's fixed browser download
timeout to 60 minutes per server and retries a failed browser installation up
to three times. This changes only the installed wrapper's download timeout;
its integrity checks and extraction remain in place. If installation still
fails, check the connection and rerun the same install command. Already prepared
dependencies are reused.

In a terminal, installers show a checklist with the duration of each step and a
progress bar for the Go and Solomon downloads. When a step fails, the last lines
of its output appear below it; on Linux and macOS the complete output stays in
the log file named there. Without a terminal or with `CI` set, installers print
each stage and all output instead.

On failure, installers report the
stage, operation, command/location, original error or exit code, and suggested
next checks. The original errors of external tools stay visible: for example,
a download timeout, an HTTP error, a checksum mismatch and a permission error
are reported separately. Include the failed step and its output when reporting an
installation problem.

Reload the terminal, then run `solomon version`.

All installation methods produce the same CLI and native desktop application.
The first normal CLI launch (including `solomon init` or `solomon desktop`, but
not `solomon version`) downloads the desktop asset for the CLI's release and CPU,
checks its checksum, and registers it with the OS. Standard installers perform
this step automatically through `solomon init`; with a downloaded binary, just
run Solomon normally. No separate GUI installation command is required.

The standard installers finish by trying to install the signed `solomonh` helper
for Agent Permissions, which requires administrator authorization. If this step
fails, Solomon stays installed and Agent Permissions are unchanged.

Windows gets a Start menu entry and an **Installed apps** registration. Linux
gets an application menu entry and icon. macOS gets `~/Applications/Solomon.app`
registered with Launch Services. `solomon desktop` opens the native GUI and
starts its local server automatically.

Subsequent launches use the installed GUI without network access. Updating
the CLI to another release refreshes the GUI on its next launch. Development
builds reuse an existing local GUI, or resolve the latest release when missing.
Help and internal server/worker processes do not trigger installation.

`solomon desktop install [release-tag]` remains available to reinstall manually.
From a checkout, `make desktop-install` builds and installs the local GUI through
the same coordinated runtime handoff as `make hot-install` on all three platforms.

## Build from a clone

```bash
git clone https://github.com/SAPPHIR3-ROS3/Solomon.git
cd Solomon
make build
```

Produces `./solomon` (Unix/macOS) or `./solomon.exe` (Windows). Release workflow and CI checks: [Building and releases](../development/building-and-releases.md).

For GUI development from a clone, `make hot-install` verifies the locked npm
dependencies for `gui` and installs them when they are missing, incomplete or
different from `package-lock.json`.
It prepares the CLI, native desktop and dependencies before stopping the server,
then verifies the replacement and reopens native clients. On Windows, if the
development server uses this checkout and its npm dependencies are not ready, it
stops the server first. The handoff waits up to 30 minutes for running chats to finish;
`make hot-install NOW=1` skips the wait. It preserves the prior
server mode and port on all platforms, or uses development mode for a first
installation. Failed deployment restores the previous installation. To run only that
dependency check, use `make gui-deps`.

Use `solomon upgrade` to update an active release installation. Standalone release
installers require Solomon to be closed; they do not replace files underneath
active clients. Downloads require a matching release checksum.

Updates from the app, `solomon upgrade`, `/upgrade`, and automatic updates use
precompiled release binaries; they do not need Go to be installed or upgraded.
For split installations, the coordinator verifies both CLI and desktop before
stopping clients, then restores both if deployment or restart fails. The Go
requirement above applies when building from source and to the installer setup.

## Verify install

```bash
solomon version
```

## Binary location

The installers and `make hot-install` place the binary in `$(go env GOBIN)` when `GOBIN` is set; otherwise it uses `$(go env GOPATH)/bin` — by default `~/go/bin` on macOS and Linux, and `%USERPROFILE%\go\bin` on Windows. The installers add this directory to your PATH; if that failed, add it as shown below.

**Check that the binary exists:**

```bash
# macOS / Linux
ls "$(go env GOPATH)/bin/solomon"
```

```powershell
# Windows (PowerShell)
Test-Path "$(go env GOPATH)\bin\solomon.exe"
```

If the file is there but `solomon` is not found, configure PATH below.

## macOS / Linux

**zsh** (default on macOS) — add to `~/.zshrc`:

```bash
export PATH="$PATH:$(go env GOPATH)/bin"
```

Or append in one step:

```bash
echo 'export PATH="$PATH:$(go env GOPATH)/bin"' >> ~/.zshrc
source ~/.zshrc
```

**bash** — add to `~/.bashrc` (`~/.bash_profile` on macOS):

```bash
export PATH="$PATH:$(go env GOPATH)/bin"
```

Or append in one step:

```bash
echo 'export PATH="$PATH:$(go env GOPATH)/bin"' >> ~/.bashrc
source ~/.bashrc
```

**fish** — add to `~/.config/fish/config.fish`:

```fish
fish_add_path (go env GOPATH)/bin
```

Verify: `which solomon` then `solomon version`.

## Windows

**PowerShell profile** — add to `$PROFILE` (run `notepad $PROFILE` if the file does not exist yet):

```powershell
$env:Path += ";$(go env GOPATH)\bin"
```

**Current session only** (PowerShell):

```powershell
$env:Path += ";$(go env GOPATH)\bin"
```

**Permanent user PATH** (PowerShell, no profile file):

```powershell
[Environment]::SetEnvironmentVariable("Path", [Environment]::GetEnvironmentVariable("Path", "User") + ";$(go env GOPATH)\bin", "User")
```

Restart the terminal, then run `solomon version`.

## Alternative: set `GOBIN`

If you already have a directory on your PATH (e.g. `~/.local/bin` on macOS/Linux), you can install Solomon there instead:

```bash
go env -w GOBIN="$HOME/.local/bin"
curl -fsSL https://raw.githubusercontent.com/SAPPHIR3-ROS3/Solomon/main/scripts/install.sh | bash
```

On Windows, use a path already on your PATH (e.g. `%USERPROFILE%\.local\bin`) and set `GOBIN` accordingly before running the installer again.

## See also

- [Quickstart](usage-and-commands.md#quickstart)
- [Building and releases](../development/building-and-releases.md)
- [Overview](../architecture/overview.md)
