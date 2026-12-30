# Building and releases

## Development checks

From the repository root:

```bash
go vet ./...
go test ./... -count=1
CGO_ENABLED=1 go run ./scripts/test_shards -race       # Linux CI parity
go build ./cmd/solomon
```

[.github/workflows/release.yml](../../.github/workflows/release.yml) runs checks beside parallel test parts, including the two checks in `make check-docs`. Linux enables CGO and the race detector; macOS and Windows run non-race tests. Linux and Windows use three parts; macOS uses two. Each test process has a ten-minute timeout; each CI job has a thirty-minute limit. See [CI parts](testing.md#ci-parts) for the shard runner and its race exclusions.

The workflow also runs:

- `check_doc_paths.go` — markdown links between docs, `#` anchors, and cited code paths
- `check_package_index.go` — every Go package under `internal/` and `cmd/` listed in [Package index](../architecture/package-index.md)

Strategy, helpers, and when to mock: **[Testing](testing.md)**. Feature recipes: **[Cookbook](cookbook.md)**.

## Tests (quick reference)

Root-module Go tests live under [`test/`](../../test/); platform suites use `test/windows/` and `test/darwin/`. The separate TUI modules have their own `test/` folders. Full guide: [Testing](testing.md).

```bash
go test ./... -count=1
CGO_ENABLED=1 go run ./scripts/test_shards -race       # Linux CI parity
go test ./test -run TestSlashDispatch -count=1
```

### Coverage map (summary)

| Area | Example test files |
|------|-------------------|
| Slash dispatch | `slash_dispatch_test.go` |
| Legacy XML tools | `legacy_tools_test.go`, `legacy_runtime_test.go` |
| REPL editor / completion | `repl_editor_test.go`, `repl_complete_test.go`, `repl_complete_path_test.go` |
| Checkpoints | `checkpoint_truncate_test.go`, `checkpoint_staging_test.go` |
| LLM / stream | `stream_integrity_test.go`, `api_resilience_test.go`, `anthropic_test.go` |
| Tools | `edit_file_test.go`, `find_test.go`, `tooloutput_test.go` |
| Skills | `skills_test.go`, `skills_search_test.go` |
| MCP | `mcp_config_test.go`, `mcp_adapter_test.go` |
| Deep research / web surfaces | `web_surfaces_test.go`, `research_store_test.go` |
| Auth / Codex | `provider_auth_test.go`, `codex_chat_request_test.go` |
| CI events | `cievents_test.go` |
| Cursor integration | `cursor_paths_test.go`, `stream_cursor_tool_test.go` — [Cursor integration](../architecture/cursor-integration.md#debug-playbook) |
| Updater | `updater_test.go`, `commands_update_test.go` |

Prefer regression tests in `test/` when fixing REPL, turn pipeline, or tool behavior.

## Local build via Makefile

```bash
make build
```

Produces `solomon` (Unix/macOS) or `solomon.exe` (Windows). `CGO_ENABLED=0` per [Makefile](../../Makefile).
Builds from a non-tagged or dirty checkout carry a `<base>-dev-<commit>` version
and are compared against the latest release commit before startup auto-update.
Replacement requires two checks: the release must be proven to descend from the
local commit, and the pre-build source tree must match that commit's committed
tree. Dirty builds, missing source snapshots, divergent commits, and unavailable
ancestry checks prevent replacement. Commit timestamps can protect a newer local
build, but never authorize replacement on their own.
A release version can be supplied
explicitly with `make VERSION=vYYYY.MDD.N build` when needed. A `VERSION`
inherited from the shell is ignored unless it was resolved by a parent Make
invocation, so a stale environment value cannot pin subsequent installations.
Every Make build reads tags from Git remote `origin` using `git ls-remote`
and selects the newest release tag. If origin is unreachable or has no valid
release tags, it uses local tags. This does not fetch or modify local tags and
does not call the GitHub API. No release number is hardcoded.
The resolver runs once and shares its
result with recursive Make invocations, keeping CLI and desktop versions aligned.
Development builds retain their source commit and `-dirty` marker even when the
release baseline advances.

Makefile and release builds also embed the Git source-tree hash captured before
compilation and version stamping. The update check displays the release tag only
when both the full current commit and this input tree match the release's source
commit. Uncommitted source changes retain `-dirty`; a newer commit retains `-dev`.
Generated outputs ignored by Git do not change this source fingerprint. The
release workflow tags a generated-assets commit on top of the tested source
commit. Source matching uses the tagged commit and tree, not its parent.
Executable checksums still verify downloads, but do not determine development
status. Builds made directly with `go build` lack this source snapshot and cannot
be promoted to a release by the source-tree comparison.

An explicit `solomon upgrade` checks the installed binary's version and replaces
development builds with the latest published release, including dirty builds or
builds at the same or a newer source commit. Source ancestry checks apply to
automatic updates; they do not block this explicit request.

The running daemon is the version authority for the desktop app, TUI and
`solomon version`. Use `solomon version --binary` only to inspect the installed
binary independently of the daemon. If no daemon is available, the normal
version command reports that fact instead of substituting a binary version.

On Linux, Windows and macOS, `solomon upgrade` and TUI updates use a detached coordinator. It
downloads and verifies the release before interrupting work, closes the native
Solomon clients, stops the daemon and its PTYs/workers, replaces the binary, and
starts the daemon in its previous mode. In normal mode it serves the release's
bundled UI; in dev mode it restarts Vite in the previous GUI directory. Desktop windows are
reopened and attached TUIs re-enter through the installed CLI. The desktop shell
loads UI assets and API data from the daemon, so it does not retain a separate
frontend version. A failed installation restores the previous binary and restarts
the runtime. Progress and errors are written to `~/.solomon/logs/update/update.log`
(under `SOLOMON_HOME` when configured). Native clients register a graceful shutdown handshake on all three platforms.
Windows runs the coordinator from a separate executable copy to release installation
locks, and reopens TUI transports in a new console. Unix TUI transports resume in
their existing terminal. CI runs the runtime handoff tests on all three platforms.

## Application icon

The shared icon is generated from the terminal and GUI Braille art in
[`internal/logo/logo.txt`](../../internal/logo/logo.txt) and its color map in
[`internal/logo/colors.txt`](../../internal/logo/colors.txt). The Go renderer is
[`internal/logo/icon.go`](../../internal/logo/icon.go). After editing either
source file, run:

```bash
go generate ./internal/logo
```

This updates the root `icon.svg` and `icon.png`, plus the desktop app assets.
The GUI's Vite configuration runs the generator before serving or building, so
the favicon and Wails platform icons stay in sync. Treat generated icon files as
outputs; edit the two source maps instead.

## Install from module path

Module path: `github.com/SAPPHIR3-ROS3/Solomon/v2026`

```bash
go install github.com/SAPPHIR3-ROS3/Solomon/v2026/cmd/solomon@latest
go install github.com/SAPPHIR3-ROS3/Solomon/v2026/cmd/solomon@v2026.527.2
```

Release tags use calendar semver `vYYYY.MDD.N` (month×100+day in the middle component, e.g. `v2026.527.2` = 2026, May 27, revision 2).

## Yearly module path updates

When the calendar year advances, create a new major module path (e.g. `.../Solomon/v2027`) and update imports. Older paths remain installable via their existing tags (`@v2026.527.2` on `/v2026`, etc.).

## Releases

### CI and calendar tags

[release.yml](../../.github/workflows/release.yml) is the only release process. Its parts are independent jobs:

| Start | Result |
|-------|--------|
| Push, pull request | vet, tests and build |
| Push to `main` that changed `solomonh` or the vault | the same, then a [helper revision](#helper-revisions) |
| First `main` push to finish tests and helper jobs that day | the same, then the [nightly](#nightly-builds) |
| **Run workflow**, `Full release` | a new release |
| **Run workflow**, `Helper revision` or `Withdraw helper revision` | publishes or withdraws a helper revision |
| **Run workflow** with `smoke_release_tag` | checks a published release again |

**Actions → Release → Run workflow** creates tag `vYYYY.MDD.N`, GitHub release assets, and a GitHub release. The release starts as a prerelease, which no client follows:

1. `candidate_smoke` installs the real assets on Linux, Windows and macOS, by tag: the install command, the desktop, `go install`, and the signed helper (see [Helper revisions](#helper-revisions)). It also builds a development Solomon from the tag and checks that it stores and uses keys in the vault through the release (see [Vault keeper](../architecture/vault.md#vault-keeper)); `nightly_smoke` does the same.
2. `promote` makes it the latest release only when every platform passed.
3. `post_release_smoke` upgrades earlier versions, which can only reach the latest release.
4. `rollback` withdraws the release and restores the previous one when any of these steps fails. It records the number in `refs/withdrawn/<tag>`, and the next release takes the following one: Go keeps the contents of a version forever, so a reused number would install the withdrawn code. `candidate_smoke` also checks that the assets report the version of the release and that its source is the one Go recorded.

Prebuilt binaries are attached per platform; the install scripts download those assets by default.

The release workflow also builds Wails desktop assets on native Windows,
Linux, and macOS runners for amd64 and arm64. macOS assets contain a
`Solomon.app` bundle; Linux and Windows assets contain the desktop executable.
All desktop artifacts must build successfully before the release tag and
checksums are published. The first CLI launch completes GUI installation using
these assets, including when the CLI was built with plain `go install`.

The release tag points to a commit containing the generated Cursor and frontend
bundles. These assets stay out of the development branch. Before pushing the tag,
CI compiles an archive of that commit for Linux, Windows and macOS without running
the bundlers, so missing embedded files fail before publication. Upgrade smoke
tests give older Unix releases a controlling terminal for their restart scripts.
They check the installed binary with `version --binary` and wait for both the
binary and daemon to reach the target version. To recheck a published release
without creating another tag, run the workflow with `smoke_release_tag` set to
that release tag.
Windows upgrade checks start the CLI through WMI with the runner user's environment,
because the Actions job forbids the process breakaway requested by older updaters.

### Nightly builds

The first commit that passes CI on a given day (`Europe/Rome`, when the checks end) becomes the prerelease `nightly-YYYY-MM-DD`. The order of the pushes does not matter: a push that fails is ignored, one that passes after midnight belongs to the new day, and when two run together the first to pass wins.

`nightly_plan` runs after the tests and the helper jobs of the push. It claims the day with the ref `refs/nightly/YYYY-MM-DD`, which only one run can create, and stops when the claim or the tag exists. The build then uses the same `desktop_assets` and `release` jobs as a stable release, on the commit that passed, with the same assets and signature. `nightly_smoke` then installs the published `solomonh` on Linux, Windows and macOS and checks that it serves the vault to the nightly. `nightly_finish` removes the claim and, when the build or this check failed, the tag and the prerelease, so the next commit that passes becomes the nightly. A failed nightly turns the run red, but its tests and helper revision still count as passed.

A nightly is never promoted to the latest release, so only clients with `update_channel = "nightly"` see it.

Versions compare by date: a stable release of the same day is newer than its nightly. A nightly always uses the newest `solomonh` of the latest stable release. That helper serves every signed Solomon, nightlies included, since `v2026.1215.0` r10; with an older one Solomon offers the update.

### Helper revisions

A push to `main` that changes `cmd/solomonh/`, `internal/vault/` or the updater files that decide which releases the vault trusts (listed in `scripts/release/helper/plan.sh`) publishes a helper revision instead of a full release. Changes count since the last push whose tests and helper jobs passed, so a revision blocked by a failure goes out with the fix. The workflow builds every platform's helper as revision `rN` of the current release (`solomonh-<tag>-rN-<os>-<arch>`), with the same `main.version` and a `main.revision` that `solomonh version` prints. The original assets stay in place, and the release's `checksums.txt` keeps every earlier line, so helpers installed from earlier revisions of that release still verify. Only the new lines are appended and the manifest is signed again. A push whose helper sources match the release tag publishes nothing while no revision exists.

Nothing is published before it was tried:

1. `helper_candidate` builds and signs the binaries and keeps them as a workflow artifact, with the previous signed manifest.
2. `helper_smoke` installs that candidate on Linux, Windows and macOS over the published helper, with the client code path, then goes back to the published helper and returns to the candidate. Each step checks the digest, `version`, the service and that Agent Permissions did not change. It also stores a key through the signed Solomon of the release and follows it after every step, a service restart and a daemon restart: the key is no longer in `config.toml`, reaches its provider, and stays closed to other processes. The candidate must then serve the newest nightly the same way. A release whose Solomon has no vault on that system, or a helper without the service, skips this part. The program is `scripts/release/helper/smoke`; it runs only on a CI runner.
3. `helper_publish` waits for the tests of the same run, then uploads the same binaries, the assets before the manifest. It stops if the latest release or its manifest changed in the meantime, and leaves the revision to a newer push when there is one.
4. `helper_published` installs the revision as a client. If publishing or this check fails, `helper_rollback` restores the saved manifest and deletes that revision's assets. Clients stop accepting the revision as soon as the manifest is restored. The rollback then downloads the manifest again and fails loudly if it is unsigned or still lists the revision.

An update of Solomon (`solomon upgrade`, `/upgrade`, automatic updates, the GUI button) also installs the helper of that release when the installed one is outdated. The helper goes first and needs administrator authorization; if it fails or is refused, Solomon is updated anyway and the helper is offered again.

To withdraw a revision that already passed, run **Actions → Release** with `Withdraw helper revision`. It removes the newest revision's lines from the signed manifest and deletes its assets. Clients that installed it then see the previous revision as an available helper update, and permission changes require it again. The job runs only while no full release is in progress, and a full release starts again from revision 1.

## See also

- [Installation and PATH](../user-guide/installation.md)
- [Overview](../architecture/overview.md)
- [Testing](testing.md)
- [Startup and CLI](../architecture/startup-and-cli.md)

## Native desktop client (Linux)

The desktop client embeds the production React UI. It connects to the same
Solomon daemon used by the web client and starts that daemon when needed.
Closing the window leaves daemon-owned chats and terminals running.

Native source builds need GTK 3 and WebKitGTK 4.1 development packages and Bubblewrap. `make desktop-build` checks them and installs missing packages through a supported package manager, using `sudo` or `doas` when needed. To prepare the development libraries manually on Debian:

```bash
sudo apt install libgtk-3-dev libwebkit2gtk-4.1-dev
make desktop-install
```

For a local development-package installation, Make also checks
`${XDG_DATA_HOME:-~/.local/share}/solomon/desktop-devlibs` (override with
`DESKTOP_DEVLIBS`). Its `usr/lib/<multiarch>/pkgconfig` files must point to the
local headers and libraries, and library symlinks must resolve to installed
runtime libraries. Keep this directory outside `/tmp` so cleanup does not break
later builds. The local include path also invalidates stale CGO cache entries.

This installs `solomon` and `solomon-desktop` in `BIN_DIR` (the Go binary
directory by default), plus the Solomon icon and launcher under
`${XDG_DATA_HOME:-~/.local/share}`. Open **Solomon** from **Show Applications**.
`desktop-install` uses the coordinated runtime handoff and preserves the daemon's prior mode after restart.
A release carries two Linux desktops per architecture: the glibc one and, for
Alpine, `solomon-desktop-<tag>-linux-<arch>-musl`, built in a container by
`scripts/release/desktop_musl.sh`.
The desktop gateway adapts native WebView requests for older running daemons.

On Linux, `make hot-install` updates the CLI, web frontend, integrations and
native desktop client, including its icon and application-menu entry, then
closes the running native clients, then restarts the daemon in its previous mode
and reopens those clients using the installed binaries. The command verifies the
daemon's build and waits for each reopened client to register before reporting
success. Chat history and settings remain saved. It builds the native client before
stopping the daemon; failure to install or detect GTK/WebKit development packages
or Bubblewrap aborts the command while the existing daemon keeps running. `make desktop-install` uses the same coordinated restart rather than preserving
the running daemon process.

In a terminal, the progress appears as a checklist with a **Build** and an
**Install** group, ordered so compilation and dependency preparation finish before
shutdown. Each step shows its duration, and steps with nothing to do are marked as
already installed or unchanged. Tool output goes to the rebuild log; when a step
fails, its last lines appear below it. Colors use the sapphire palette on
true-color terminals and azure elsewhere; `NO_COLOR` disables them. Without a
terminal, with `CI` set or with `TERM=dumb`, the full output is printed instead.

### Rebuild from inside Solomon

`make hot-install` (and its aliases `make install` and `make desktop-install`)
also works from a Solomon terminal. The build runs in your terminal, so failures
and `sudo` prompts appear there and leave the running Solomon untouched. The
handoff (stop, install, restart) then runs in a detached process whose output is
streamed back to the terminal: stopping Solomon kills its terminals, which would
otherwise kill `make` halfway through. In a Solomon terminal the stream ends when
Solomon stops while the installation continues. Ctrl-C after the build only
stops following the output. The Agent Permissions helper (`solomonh`) comes from
the signed release rather than from the build, so it is installed in the
foreground right after the build and before the handoff, while the terminal can
still answer the `sudo` prompt; the prompt appears only when the installed
helper differs from the release's. `make unsigned-hot-install` installs the
helper built from the checkout instead, for work on `cmd/solomonh`; see
[Agent Permissions](../user-guide/configuration.md).

```bash
make hot-install          # restart once running chats finish
make hot-install NOW=1    # restart as soon as the build succeeds
```

The handoff waits up to 30 minutes for daemon chat runs to finish
(`active_runs` in `/health`) before stopping Solomon; TUI sessions are not
counted. `SOLOMON_HOT_INSTALL_WAIT_IDLE=<duration>` changes the limit. Clients
that stay open reload when the daemon's source tree changes, even if the
development version string is unchanged.

The same rebuild can be started without a terminal from
**Settings → Advanced → Rebuild from source**, with `/rebuild [directory] [--now]`
in a chat or the TUI, or with `solomon server rebuild [directory] [--now]`. These
ask the daemon to run `make hot-install` in a detached coordinator. Having no
terminal, they cannot ask for a `sudo` password: when the helper needs an update
they leave it unchanged and say so in the log; run `make hot-install` in a
terminal to update it. Without a
directory they use the current workspace when it is a Solomon checkout
(including a worktree), otherwise the last rebuilt checkout.

Every rebuild, whichever way it starts, gets an ID (its start time, such as
`20261215-090512`) and records the checkout, commit, branch, number of
uncommitted changes, the daemon version before and after, the trigger (`make`,
`cli`, `slash` or `settings`), the outcome and its duration. The output is kept
in `SOLOMON_HOME/logs/update/rebuild/<id>.log` (the 30 most recent) and the
records in `SOLOMON_HOME/logs/update/rebuild/history.jsonl`, one JSON object per
rebuild. `solomon server rebuild status|history` and `/rebuild status|history`
print them. The coordinator drops `VERSION`, `SOLOMON_BUILD_VERSION_RESOLVED`,
`SOLOMON_TERMINAL_ID` and recursive Make variables that a daemon inherits, so
each rebuild computes a fresh version stamp.

For separate builds:

```bash
make gui-build       # compile and stage the shared embedded frontend
make desktop-build   # build gui/desktop/build/bin/solomon-desktop
```

`make build` and `make install` also compile the web frontend. Direct `go build`
uses the last staged frontend; run `make gui-build` first to refresh it.
`SOLOMON_BINARY` can point the desktop client at a CLI outside its own directory.
Standalone builds enable CGO and use the `desktop,production` tags, plus
`webkit2_41` on Linux. The split Linux desktop uses `production,webkit2_41`;
the ordinary CLI build keeps CGO disabled.
