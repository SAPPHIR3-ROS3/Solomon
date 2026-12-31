import{n as e}from"./rolldown-runtime-sJBDdmOt.js";var t;function n(){return(n=e((()=>{t=`# Portal: Building & releasing

How to build, test, and tag Solomon from source.

## Articles

| Article | Summary |
|---------|---------|
| [wiki.md](wiki.md) | Single-source documentation: GitHub Wiki and Pages publishing |
| [contributing.md](contributing.md) | First contribution, local setup and pre-PR checks |
| [building-and-releases.md](building-and-releases.md) | \`go vet\`, build, release workflow, CI |
| [testing.md](testing.md) | Test layout, pyramid, helpers, when to mock |
| [chat-performance.md](chat-performance.md) | In-app thread timings and reproducible navigation benchmark |
| [profiling.md](profiling.md) | CPU, memory and lock profiles of the daemon |
| [cookbook.md](cookbook.md) | Recipes: slash, tools, REPL, providers, Cursor |
| [ci-github-actions.example.yml](ci-github-actions.example.yml) | Example workflow: \`--jsonl\` stream and \`--json\` report |

## Suggested order

**Contributor**

1. [Contributing](contributing.md)
2. [Building and releases — Development checks](building-and-releases.md#development-checks)
3. [Testing](testing.md)
4. [Cookbook](cookbook.md) — for the kind of change you are making
5. [Overview](../architecture/overview.md) — package map
6. Architecture article for the area (see [architecture portal](../architecture/README.md))

## See also

- [Main documentation index](../README.md)
- [Startup and CLI](../architecture/startup-and-cli.md)
`})))()}var r;function i(){return(i=e((()=>{r="# Building and releases\n\n## Development checks\n\nFrom the repository root:\n\n```bash\ngo vet ./...\ngo test ./... -count=1\nCGO_ENABLED=1 go run ./scripts/test_shards -race       # Linux CI parity\ngo build ./cmd/solomon\n```\n\n[.github/workflows/release.yml](../../.github/workflows/release.yml) runs checks beside parallel test parts, including the two checks in `make check-docs`. Linux enables CGO and the race detector; macOS and Windows run non-race tests. Linux and Windows use three parts; macOS uses two. Each test process has a ten-minute timeout; each CI job has a thirty-minute limit. See [CI parts](testing.md#ci-parts) for the shard runner and its race exclusions.\n\nThe workflow also runs:\n\n- `check_doc_paths.go` — markdown links between docs, `#` anchors, and cited code paths\n- `check_package_index.go` — every Go package under `internal/` and `cmd/` listed in [Package index](../architecture/package-index.md)\n\nStrategy, helpers, and when to mock: **[Testing](testing.md)**. Feature recipes: **[Cookbook](cookbook.md)**.\n\n## Tests (quick reference)\n\nRoot-module Go tests live under [`test/`](../../test/); platform suites use `test/windows/` and `test/darwin/`. The separate TUI modules have their own `test/` folders. Full guide: [Testing](testing.md).\n\n```bash\ngo test ./... -count=1\nCGO_ENABLED=1 go run ./scripts/test_shards -race       # Linux CI parity\ngo test ./test -run TestSlashDispatch -count=1\n```\n\n### Coverage map (summary)\n\n| Area | Example test files |\n|------|-------------------|\n| Slash dispatch | `slash_dispatch_test.go` |\n| Legacy XML tools | `legacy_tools_test.go`, `legacy_runtime_test.go` |\n| REPL editor / completion | `repl_editor_test.go`, `repl_complete_test.go`, `repl_complete_path_test.go` |\n| Checkpoints | `checkpoint_truncate_test.go`, `checkpoint_staging_test.go` |\n| LLM / stream | `stream_integrity_test.go`, `api_resilience_test.go`, `anthropic_test.go` |\n| Tools | `edit_file_test.go`, `find_test.go`, `tooloutput_test.go` |\n| Skills | `skills_test.go`, `skills_search_test.go` |\n| MCP | `mcp_config_test.go`, `mcp_adapter_test.go` |\n| Deep research / web surfaces | `web_surfaces_test.go`, `research_store_test.go` |\n| Auth / Codex | `provider_auth_test.go`, `codex_chat_request_test.go` |\n| CI events | `cievents_test.go` |\n| Cursor integration | `cursor_paths_test.go`, `stream_cursor_tool_test.go` — [Cursor integration](../architecture/cursor-integration.md#debug-playbook) |\n| Updater | `updater_test.go`, `commands_update_test.go` |\n\nPrefer regression tests in `test/` when fixing REPL, turn pipeline, or tool behavior.\n\n## Local build via Makefile\n\n```bash\nmake build\n```\n\nProduces `solomon` (Unix/macOS) or `solomon.exe` (Windows). `CGO_ENABLED=0` per [Makefile](../../Makefile).\nBuilds from a non-tagged or dirty checkout carry a `<base>-dev-<commit>` version\nand are compared against the latest release commit before startup auto-update.\nReplacement requires two checks: the release must be proven to descend from the\nlocal commit, and the pre-build source tree must match that commit's committed\ntree. Dirty builds, missing source snapshots, divergent commits, and unavailable\nancestry checks prevent replacement. Commit timestamps can protect a newer local\nbuild, but never authorize replacement on their own.\nA release version can be supplied\nexplicitly with `make VERSION=vYYYY.MDD.N build` when needed. A `VERSION`\ninherited from the shell is ignored unless it was resolved by a parent Make\ninvocation, so a stale environment value cannot pin subsequent installations.\nEvery Make build reads tags from Git remote `origin` using `git ls-remote`\nand selects the newest release tag. If origin is unreachable or has no valid\nrelease tags, it uses local tags. This does not fetch or modify local tags and\ndoes not call the GitHub API. No release number is hardcoded.\nThe resolver runs once and shares its\nresult with recursive Make invocations, keeping CLI and desktop versions aligned.\nDevelopment builds retain their source commit and `-dirty` marker even when the\nrelease baseline advances.\n\nMakefile and release builds also embed the Git source-tree hash captured before\ncompilation and version stamping. The update check displays the release tag only\nwhen both the full current commit and this input tree match the release's source\ncommit. Uncommitted source changes retain `-dirty`; a newer commit retains `-dev`.\nGenerated outputs ignored by Git do not change this source fingerprint. The\nrelease workflow tags a generated-assets commit on top of the tested source\ncommit. Source matching uses the tagged commit and tree, not its parent.\nExecutable checksums still verify downloads, but do not determine development\nstatus. Builds made directly with `go build` lack this source snapshot and cannot\nbe promoted to a release by the source-tree comparison.\n\nAn explicit `solomon upgrade` checks the installed binary's version and replaces\ndevelopment builds with the latest published release, including dirty builds or\nbuilds at the same or a newer source commit. Source ancestry checks apply to\nautomatic updates; they do not block this explicit request.\n\nThe running daemon is the version authority for the desktop app, TUI and\n`solomon version`. Use `solomon version --binary` only to inspect the installed\nbinary independently of the daemon. If no daemon is available, the normal\nversion command reports that fact instead of substituting a binary version.\n\nOn Linux, Windows and macOS, `solomon upgrade` and TUI updates use a detached coordinator. It\ndownloads and verifies the release before interrupting work, closes the native\nSolomon clients, stops the daemon and its PTYs/workers, replaces the binary, and\nstarts the daemon in its previous mode. In normal mode it serves the release's\nbundled UI; in dev mode it restarts Vite in the previous GUI directory. Desktop windows are\nreopened and attached TUIs re-enter through the installed CLI. The desktop shell\nloads UI assets and API data from the daemon, so it does not retain a separate\nfrontend version. A failed installation restores the previous binary and restarts\nthe runtime. Progress and errors are written to `~/.solomon/logs/update/update.log`\n(under `SOLOMON_HOME` when configured). Native clients register a graceful shutdown handshake on all three platforms.\nWindows runs the coordinator from a separate executable copy to release installation\nlocks, and reopens TUI transports in a new console. Unix TUI transports resume in\ntheir existing terminal. CI runs the runtime handoff tests on all three platforms.\n\n## Application icon\n\nThe shared icon is generated from the terminal and GUI Braille art in\n[`internal/logo/logo.txt`](../../internal/logo/logo.txt) and its color map in\n[`internal/logo/colors.txt`](../../internal/logo/colors.txt). The Go renderer is\n[`internal/logo/icon.go`](../../internal/logo/icon.go). After editing either\nsource file, run:\n\n```bash\ngo generate ./internal/logo\n```\n\nThis updates the root `icon.svg` and `icon.png`, plus the desktop app assets.\nThe GUI's Vite configuration runs the generator before serving or building, so\nthe favicon and Wails platform icons stay in sync. Treat generated icon files as\noutputs; edit the two source maps instead.\n\n## Install from module path\n\nModule path: `github.com/SAPPHIR3-ROS3/Solomon/v2026`\n\n```bash\ngo install github.com/SAPPHIR3-ROS3/Solomon/v2026/cmd/solomon@latest\ngo install github.com/SAPPHIR3-ROS3/Solomon/v2026/cmd/solomon@v2026.527.2\n```\n\nRelease tags use calendar semver `vYYYY.MDD.N` (month×100+day in the middle component, e.g. `v2026.527.2` = 2026, May 27, revision 2).\n\n## Yearly module path updates\n\nWhen the calendar year advances, create a new major module path (e.g. `.../Solomon/v2027`) and update imports. Older paths remain installable via their existing tags (`@v2026.527.2` on `/v2026`, etc.).\n\n## Releases\n\n### CI and calendar tags\n\n[release.yml](../../.github/workflows/release.yml) is the only release process. Its parts are independent jobs:\n\n| Start | Result |\n|-------|--------|\n| Push, pull request | vet, tests and build |\n| Push to `main` that changed `solomonh` or the vault | the same, then a [helper revision](#helper-revisions) |\n| First `main` push to finish tests and helper jobs that day | the same, then the [nightly](#nightly-builds) |\n| **Run workflow**, `Full release` | a new release |\n| **Run workflow**, `Helper revision` or `Withdraw helper revision` | publishes or withdraws a helper revision |\n| **Run workflow** with `smoke_release_tag` | checks a published release again |\n\n**Actions → Release → Run workflow** creates tag `vYYYY.MDD.N`, GitHub release assets, and a GitHub release. The release starts as a prerelease, which no client follows:\n\n1. `candidate_smoke` installs the real assets on Linux, Windows and macOS, by tag: the install command, the desktop, `go install`, and the signed helper (see [Helper revisions](#helper-revisions)). It also builds a development Solomon from the tag and checks that it stores and uses keys in the vault through the release (see [Vault keeper](../architecture/vault.md#vault-keeper)); `nightly_smoke` does the same.\n2. `promote` makes it the latest release only when every platform passed.\n3. `post_release_smoke` upgrades earlier versions, which can only reach the latest release.\n4. `rollback` withdraws the release and restores the previous one when any of these steps fails. It records the number in `refs/withdrawn/<tag>`, and the next release takes the following one: Go keeps the contents of a version forever, so a reused number would install the withdrawn code. `candidate_smoke` also checks that the assets report the version of the release and that its source is the one Go recorded.\n\nPrebuilt binaries are attached per platform; the install scripts download those assets by default.\n\nThe release workflow also builds Wails desktop assets on native Windows,\nLinux, and macOS runners for amd64 and arm64. macOS assets contain a\n`Solomon.app` bundle; Linux and Windows assets contain the desktop executable.\nAll desktop artifacts must build successfully before the release tag and\nchecksums are published. The first CLI launch completes GUI installation using\nthese assets, including when the CLI was built with plain `go install`.\n\nThe release tag points to a commit containing the generated Cursor and frontend\nbundles. These assets stay out of the development branch. Before pushing the tag,\nCI compiles an archive of that commit for Linux, Windows and macOS without running\nthe bundlers, so missing embedded files fail before publication. Upgrade smoke\ntests give older Unix releases a controlling terminal for their restart scripts.\nThey check the installed binary with `version --binary` and wait for both the\nbinary and daemon to reach the target version. To recheck a published release\nwithout creating another tag, run the workflow with `smoke_release_tag` set to\nthat release tag.\nWindows upgrade checks start the CLI through WMI with the runner user's environment,\nbecause the Actions job forbids the process breakaway requested by older updaters.\n\n### Nightly builds\n\nThe first commit that passes CI on a given day (`Europe/Rome`, when the checks end) becomes the prerelease `nightly-YYYY-MM-DD`. The order of the pushes does not matter: a push that fails is ignored, one that passes after midnight belongs to the new day, and when two run together the first to pass wins.\n\n`nightly_plan` runs after the tests and the helper jobs of the push. It claims the day with the ref `refs/nightly/YYYY-MM-DD`, which only one run can create, and stops when the claim or the tag exists. The build then uses the same `desktop_assets` and `release` jobs as a stable release, on the commit that passed, with the same assets and signature. `nightly_smoke` then installs the published `solomonh` on Linux, Windows and macOS and checks that it serves the vault to the nightly. `nightly_finish` removes the claim and, when the build or this check failed, the tag and the prerelease, so the next commit that passes becomes the nightly. A failed nightly turns the run red, but its tests and helper revision still count as passed.\n\nA nightly is never promoted to the latest release, so only clients with `update_channel = \"nightly\"` see it.\n\nVersions compare by date: a stable release of the same day is newer than its nightly. A nightly always uses the newest `solomonh` of the latest stable release. That helper serves every signed Solomon, nightlies included, since `v2026.1215.0` r10; with an older one Solomon offers the update.\n\n### Helper revisions\n\nA push to `main` that changes `cmd/solomonh/`, `internal/vault/` or the updater files that decide which releases the vault trusts (listed in `scripts/release/helper/plan.sh`) publishes a helper revision instead of a full release. Changes count since the last push whose tests and helper jobs passed, so a revision blocked by a failure goes out with the fix. The workflow builds every platform's helper as revision `rN` of the current release (`solomonh-<tag>-rN-<os>-<arch>`), with the same `main.version` and a `main.revision` that `solomonh version` prints. The original assets stay in place, and the release's `checksums.txt` keeps every earlier line, so helpers installed from earlier revisions of that release still verify. Only the new lines are appended and the manifest is signed again. A push whose helper sources match the release tag publishes nothing while no revision exists.\n\nNothing is published before it was tried:\n\n1. `helper_candidate` builds and signs the binaries and keeps them as a workflow artifact, with the previous signed manifest.\n2. `helper_smoke` installs that candidate on Linux, Windows and macOS over the published helper, with the client code path, then goes back to the published helper and returns to the candidate. Each step checks the digest, `version`, the service and that Agent Permissions did not change. It also stores a key through the signed Solomon of the release and follows it after every step, a service restart and a daemon restart: the key is no longer in `config.toml`, reaches its provider, and stays closed to other processes. The candidate must then serve the newest nightly the same way. A release whose Solomon has no vault on that system, or a helper without the service, skips this part. The program is `scripts/release/helper/smoke`; it runs only on a CI runner.\n3. `helper_publish` waits for the tests of the same run, then uploads the same binaries, the assets before the manifest. It stops if the latest release or its manifest changed in the meantime, and leaves the revision to a newer push when there is one.\n4. `helper_published` installs the revision as a client. If publishing or this check fails, `helper_rollback` restores the saved manifest and deletes that revision's assets. Clients stop accepting the revision as soon as the manifest is restored. The rollback then downloads the manifest again and fails loudly if it is unsigned or still lists the revision.\n\nAn update of Solomon (`solomon upgrade`, `/upgrade`, automatic updates, the GUI button) also installs the helper of that release when the installed one is outdated. The helper goes first and needs administrator authorization; if it fails or is refused, Solomon is updated anyway and the helper is offered again.\n\nTo withdraw a revision that already passed, run **Actions → Release** with `Withdraw helper revision`. It removes the newest revision's lines from the signed manifest and deletes its assets. Clients that installed it then see the previous revision as an available helper update, and permission changes require it again. The job runs only while no full release is in progress, and a full release starts again from revision 1.\n\n## See also\n\n- [Installation and PATH](../user-guide/installation.md)\n- [Overview](../architecture/overview.md)\n- [Testing](testing.md)\n- [Startup and CLI](../architecture/startup-and-cli.md)\n\n## Native desktop client (Linux)\n\nThe desktop client embeds the production React UI. It connects to the same\nSolomon daemon used by the web client and starts that daemon when needed.\nClosing the window leaves daemon-owned chats and terminals running.\n\nNative source builds need GTK 3 and WebKitGTK 4.1 development packages and Bubblewrap. `make desktop-build` checks them and installs missing packages through a supported package manager, using `sudo` or `doas` when needed. To prepare the development libraries manually on Debian:\n\n```bash\nsudo apt install libgtk-3-dev libwebkit2gtk-4.1-dev\nmake desktop-install\n```\n\nFor a local development-package installation, Make also checks\n`${XDG_DATA_HOME:-~/.local/share}/solomon/desktop-devlibs` (override with\n`DESKTOP_DEVLIBS`). Its `usr/lib/<multiarch>/pkgconfig` files must point to the\nlocal headers and libraries, and library symlinks must resolve to installed\nruntime libraries. Keep this directory outside `/tmp` so cleanup does not break\nlater builds. The local include path also invalidates stale CGO cache entries.\n\nThis installs `solomon` and `solomon-desktop` in `BIN_DIR` (the Go binary\ndirectory by default), plus the Solomon icon and launcher under\n`${XDG_DATA_HOME:-~/.local/share}`. Open **Solomon** from **Show Applications**.\n`desktop-install` uses the coordinated runtime handoff and preserves the daemon's prior mode after restart.\nA release carries two Linux desktops per architecture: the glibc one and, for\nAlpine, `solomon-desktop-<tag>-linux-<arch>-musl`, built in a container by\n`scripts/release/desktop_musl.sh`.\nThe desktop gateway adapts native WebView requests for older running daemons.\n\nOn Linux, `make hot-install` updates the CLI, web frontend, integrations and\nnative desktop client, including its icon and application-menu entry, then\ncloses the running native clients, then restarts the daemon in its previous mode\nand reopens those clients using the installed binaries. The command verifies the\ndaemon's build and waits for each reopened client to register before reporting\nsuccess. Chat history and settings remain saved. It builds the native client before\nstopping the daemon; failure to install or detect GTK/WebKit development packages\nor Bubblewrap aborts the command while the existing daemon keeps running. `make desktop-install` uses the same coordinated restart rather than preserving\nthe running daemon process.\n\nIn a terminal, the progress appears as a checklist with a **Build** and an\n**Install** group, ordered so compilation and dependency preparation finish before\nshutdown. Each step shows its duration, and steps with nothing to do are marked as\nalready installed or unchanged. Tool output goes to the rebuild log; when a step\nfails, its last lines appear below it. Colors use the sapphire palette on\ntrue-color terminals and azure elsewhere; `NO_COLOR` disables them. Without a\nterminal, with `CI` set or with `TERM=dumb`, the full output is printed instead.\n\n### Rebuild from inside Solomon\n\n`make hot-install` (and its aliases `make install` and `make desktop-install`)\nalso works from a Solomon terminal. The build runs in your terminal, so failures\nand `sudo` prompts appear there and leave the running Solomon untouched. The\nhandoff (stop, install, restart) then runs in a detached process whose output is\nstreamed back to the terminal: stopping Solomon kills its terminals, which would\notherwise kill `make` halfway through. In a Solomon terminal the stream ends when\nSolomon stops while the installation continues. Ctrl-C after the build only\nstops following the output. The Agent Permissions helper (`solomonh`) comes from\nthe signed release rather than from the build, so it is installed in the\nforeground right after the build and before the handoff, while the terminal can\nstill answer the `sudo` prompt; the prompt appears only when the installed\nhelper differs from the release's. `make unsigned-hot-install` installs the\nhelper built from the checkout instead, for work on `cmd/solomonh`; see\n[Agent Permissions](../user-guide/configuration.md).\n\n```bash\nmake hot-install          # restart once running chats finish\nmake hot-install NOW=1    # restart as soon as the build succeeds\n```\n\nThe handoff waits up to 30 minutes for daemon chat runs to finish\n(`active_runs` in `/health`) before stopping Solomon; TUI sessions are not\ncounted. `SOLOMON_HOT_INSTALL_WAIT_IDLE=<duration>` changes the limit. Clients\nthat stay open reload when the daemon's source tree changes, even if the\ndevelopment version string is unchanged.\n\nThe same rebuild can be started without a terminal from\n**Settings → Advanced → Rebuild from source**, with `/rebuild [directory] [--now]`\nin a chat or the TUI, or with `solomon server rebuild [directory] [--now]`. These\nask the daemon to run `make hot-install` in a detached coordinator. Having no\nterminal, they cannot ask for a `sudo` password: when the helper needs an update\nthey leave it unchanged and say so in the log; run `make hot-install` in a\nterminal to update it. Without a\ndirectory they use the current workspace when it is a Solomon checkout\n(including a worktree), otherwise the last rebuilt checkout.\n\nEvery rebuild, whichever way it starts, gets an ID (its start time, such as\n`20261215-090512`) and records the checkout, commit, branch, number of\nuncommitted changes, the daemon version before and after, the trigger (`make`,\n`cli`, `slash` or `settings`), the outcome and its duration. The output is kept\nin `SOLOMON_HOME/logs/update/rebuild/<id>.log` (the 30 most recent) and the\nrecords in `SOLOMON_HOME/logs/update/rebuild/history.jsonl`, one JSON object per\nrebuild. `solomon server rebuild status|history` and `/rebuild status|history`\nprint them. The coordinator drops `VERSION`, `SOLOMON_BUILD_VERSION_RESOLVED`,\n`SOLOMON_TERMINAL_ID` and recursive Make variables that a daemon inherits, so\neach rebuild computes a fresh version stamp.\n\nFor separate builds:\n\n```bash\nmake gui-build       # compile and stage the shared embedded frontend\nmake desktop-build   # build gui/desktop/build/bin/solomon-desktop\n```\n\n`make build` and `make install` also compile the web frontend. Direct `go build`\nuses the last staged frontend; run `make gui-build` first to refresh it.\n`SOLOMON_BINARY` can point the desktop client at a CLI outside its own directory.\nStandalone builds enable CGO and use the `desktop,production` tags, plus\n`webkit2_41` on Linux. The split Linux desktop uses `production,webkit2_41`;\nthe ordinary CLI build keeps CGO disabled.\n"})))()}var a;function o(){return(o=e((()=>{a=`# Measuring thread navigation

Thread switches automatically record a bounded history of 100 samples on the
device. Open **Settings → Advanced → Chat performance**, switch between threads,
then return and choose **Refresh measurements**. **Copy report** and **Export JSON**
include every phase; the report survives reloads and hot installations in the
same browser profile. **Clear measurements** starts a fresh measurement session.
The report includes IDs and timings, but no message text, titles, project paths,
or attachment data. The GUI build timestamp appears in the panel and in each
sample, so exports distinguish measurements taken before and after a hot install.

The browser console also exposes \`window.solomonPerformance.report()\`, \`.clear()\`
and \`.download()\` after the first navigation or opening the diagnostics panel.

| Metric | Meaning |
| --- | --- |
| \`cached\` | The requested transcript was already in frontend memory |
| \`selectedMs\` | Time from navigation handler entry to selecting the transcript |
| \`commitMs\` | Time until ChatView's layout effect, including React and Markdown rendering |
| \`paintOpportunityMs\` | Time to the second animation frame after commit; a paint opportunity proxy |
| \`chat.endpoint\` | Resolving the desktop daemon URL |
| \`chat.headers\` | Fetch until response headers; includes browser scheduling and network/server time |
| \`chat.body\` / \`chat.json\` | Reading the response body / synchronous JSON parsing |
| \`chat.normalize\` / \`cache.save\` | Payload conversion / saving the frontend snapshot |
| \`chat.total\` | Entire transcript request and conversion |
| \`git.branches\` / \`git.worktrees\` | Concurrent Git metadata requests |
| \`longTasks\` | Browser tasks longer than 50 ms overlapping navigation through 500 ms after the paint opportunity |
| \`highlighting\` | Aggregate elapsed highlighting promises, including grammar loading; not pure CPU time |

Ready does **not** mean every asynchronous syntax highlight or image has finished.
Spans overlap and must not be added together. Long tasks are unavailable in some
WebViews and include other work on the same browser main thread. Hidden windows
throttle animation frames; measure while the app is visible. Counts and character
size help compare equally sized histories. Errors and cancelled samples are kept
but excluded from latency percentiles. Capture both cold first opens and repeated
switches: a fast cache selection with a slow commit points to rendering rather than
a missing prefetch.

## Reproducible benchmark

From \`gui\`:

\`\`\`sh
npm run benchmark:chat -- --messages 20,100,300 --repeats 6 --output /tmp/chat-performance.json
\`\`\`

This builds a separate, optimized production fixture, runs the actual ChatView
and useChatRuntime in headless Chromium, and reports first-load and cached median,
p95 and maximum latency. Histories contain Markdown, tables and code blocks. The
server is simulated with a declared delay (default 50 ms; change with
\`--server-delay\`). The first two switches populate the cache, followed by the
requested number of repeated switches. It does not contact the user's daemon or
change conversations. Temporary bundles are removed after the run. Set
\`SOLOMON_TEST_BROWSER\` to select a Chromium executable.

Synthetic results expose size-dependent rendering costs; they are not measurements
of the installed desktop WebView or the user's real transcripts. Use the exported
in-app report to validate the actual regression before choosing an optimization.

## Whole application benchmark

\`gui/scripts/benchmark-app/run.mjs\` drives the real GUI of a disposable daemon:
startup, side panel, first and repeated chat opens, editor and settings. It reads
the daemon state from \`--home\`, so point it to a copy of \`~/.solomon\` served on
another port, never to the live one. From \`gui\`:

\`\`\`sh
node scripts/benchmark-app/run.mjs --home /tmp/lab/.solomon --chats "first chat|second chat" --repeats 5
node scripts/benchmark-app/run.mjs --home /tmp/lab/.solomon --chats "first chat|second chat" --engine desktop --desktop <solomon-desktop>
\`\`\`

\`--hover <ms>\` rests on a chat before the click, which lets the GUI prepare it.
\`--requests\` lists the slowest requests and \`--output\` writes every sample as JSON.

The GUI loads pages on demand (\`src/shell/pages.tsx\`). New component stylesheets
belong in \`src/pageStyles.ts\`, which keeps their cascade order.

## Component benchmark

\`gui/scripts/benchmark-app/components\` measures every component that shows data.
It builds the GUI with the React profiler, serves it against a disposable daemon
and walks through chats, history, search, files, cards, settings and the other
pages. For each step it records script, style and layout time, DOM nodes and the
self time, renders and nodes of every component.

From \`gui\`:

\`\`\`sh
node scripts/benchmark-app/components/census.mjs --out /tmp/before --daemon http://127.0.0.1:64900 --chats "first chat|second chat"
node scripts/benchmark-app/components/compare.mjs /tmp/before /tmp/after
\`\`\`

\`--gui <tree>\` measures another checkout and \`--only <regex>\` repeats single steps.
\`compare.mjs\` also compares the text and the screenshots of every step.
Compare two builds against the same copy of \`~/.solomon\`, never the live one.

Rules that keep the numbers low:

- Tool bodies, collapsed activity and chart tables are built when first opened.
- A chat first renders the latest turns, then fills two screens; earlier turns
  arrive while scrolling. The commit graph renders only the visible rows.
- Avoid \`:has()\` and \`tag + tag\` selectors on containers that change often, and
  do not let custom properties that change on \`.app-shell\` reach the transcript.

## Terminal surfaces

\`internal/termcolor/ink.go\` and \`tui prototipe/surface\` keep the escape sequences
of each colour instead of converting it on every word, and pad plain lines
without the general layout code. Anything unusual (tabs, wrapping, wide or
combining characters) still goes through lipgloss; \`TestTerminalInksMatchLipgloss\`
and \`TestSurfaceMatchesLipgloss\` check that both paths return the same bytes.
\`internal/tokcount/memo.go\` remembers token counts by text, so usage lines do not
count the whole conversation again on every turn.

## Linux desktop engine and interactions

The native Wails client on Linux uses WebKitGTK, which can behave differently
from Chromium. Run the production fixture in an isolated GTK WebView under Xvfb:

\`\`\`sh
node gui/scripts/benchmark-chat-navigation.mjs --engine webkitgtk --floating-letters --tools --interactions --messages 100,300,1000 --repeats 6 --max-cached-ms 750 --output /tmp/desktop-chat-performance.json
\`\`\`

Requires \`xvfb-run\`, \`/usr/bin/python3\`, PyGObject and the WebKit2 4.1 GI bindings.
It uses the installed WebKitGTK engine and a desktop \`ServerBridge\` fixture;
it does not attach to or restart the live Wails app and never writes real chats.
The JSON report identifies the engine/version and includes cold and cached
navigation timings. \`--tools\` adds tool cards; \`--interactions\` exercises draft
restoration, tool expansion/collapse, scrolling during transcript updates,
prepending older history without moving the reading anchor, returning to the
bottom, returning from Editor, and rapid thread switches. It counts card geometry
reads after the interface settles and fails if idle decoration repeatedly
measures historical cards. Uncaught errors and rejected promises fail the run.
\`--engine chromium\` runs the same fixture and assertions in Chromium.

Only the last turns mount initially, then earlier ones until two screens are
filled. Older history appears in pages before scrolling reaches the start or when selecting
**Load earlier messages**. The window and reading position survive
thread and Editor switches, and are stored in session storage for reloads. Parsed Markdown trees use a bounded memory cache;
no rendered DOM or component interaction state is shared between messages.

\`npm run test:desktop:linux\` runs the WebKitGTK interaction checks with a 750 ms
cached p95 budget. Reports are written before timing-budget failures are raised.

\`npm run test:animation:desktop\` measures actual canvas draw cadence in isolated
WebKitGTK at high letter density, with 100- and 300-message histories and tool
cards. Each streaming sample lasts at least five seconds. It reports idle and
streaming FPS, frame-gap p95/p99/maximum, frames exceeding 25/50 ms, draw-time p95
and range measurements per frame. It fails below 55 average FPS or above a 50 ms
maximum frame gap; the JSON report is written before a budget failure. These
numbers describe the test host, not a guarantee for every desktop/GPU. Keep this
timing run isolated from builds and other test workloads.

Flight targets are cached until content, scrolling, fonts or layout changes.
Highlights remain registered between frames and are removed as letters land;
they are still rebound synchronously when Markdown replaces text nodes.
Historical indexed entries retain identity through tail updates, including
fallback checkpoint context, so unchanged user/assistant turns can skip React
renders during token presentation. A browser regression verifies zero range
measurements and zero highlight rebuilds across unchanged in-flight frames.

\`npm run test:composer\` and \`npm run test:composer:desktop\` check the real ChatView
in Chromium and isolated WebKitGTK. Sending a follow-up must leave the preceding
answer's completed duration intact, with no live counter until the new assistant
turn begins. Composer checks cover the final character moving a complete word
to the next line, editing inside that word, deletion moving it back, explicit
newlines, long unbroken input and width changes without another keystroke. They
also reject page errors, including ResizeObserver feedback loops.

These interaction checks also cover reasoning availability: first-token timings
without reasoning text show a static "thought briefly" label with no expansion
control, including collapsed tool activity. Actual reasoning remains expandable with or without a duration and
appears when its streamed text arrives. Collapsed tool summaries aggregate only
the durations of messages containing reasoning text.

Floating-letter presentation has a separate queue: a visual token contains up to
four Unicode graphemes and advances every 60 ms. Fast network chunks and dropped
frames never reveal a full line to catch up. A finished stream drains its queue;
disabling the effect or reduced-motion preference reveals the stored text
immediately. Navigating away cancels the queue and reopening a thread does not
replay its history. Native interaction checks include burst pacing, stream
completion with queued tokens, and leaving the view during a queued response.

Presentation identifies a response by its role and checkpoint sequence. The
temporary streaming ID becomes a server ID in the final snapshot; treating that
as a new response used to reset the visual queue and replay the settled text.
The queue and canvas now share the checkpoint identity while message actions
continue using the server ID. Browser and native checks replace IDs with a real
\`chat_snapshot\` event during the queue and after landing, checking monotonic
progress, small token steps and zero flights for already settled letters. A
separate checkpoint containing identical text must still animate normally.

The native checks also finish an incomplete bold span after its letters have
landed and count subsequent flight paints. Closing Markdown syntax must produce
zero new flights for existing glyphs. Text reconciliation keeps each response's
rendered baseline, preserves retained glyph positions across formatting changes,
and bounds the detailed diff so long rewrites cannot create quadratic work.

Inline delimiter tests also close \`**\`, \`*\`, \`__\`, \`_\`, \`~~\` and backticks while
letters are still flying. A MutationObserver samples highlight bindings in the
same commit, before the next animation frame: each range must already reference
the new formatted text. This catches a one-frame reveal/hide flash that checking
only completed animations cannot detect. Rebound flights retain their original
start time and update their font without restarting their trajectory.
`})))()}var s;function c(){return(c=e((()=>{s=`# Contributing

Use this guide for a first local change. Keep the change focused, include a regression test for behavior changes, and update the affected documentation in the same patch. Never commit credentials, personal configuration, session data or logs.

## Conduct and responsibility

Keep discussions respectful, constructive, and focused on the work. Assume good faith. Harassment and abuse are unacceptable.

AI-assisted contributions are welcome. The human submitting the change is responsible for all code it contains, including code generated by AI. Review, understand, and verify the full change before submitting it.

## Prerequisites and checkout

Install Git, Go at the version required by [go.mod](../../go.mod), Node.js 22+ with npm, and GNU Make. Native desktop development additionally requires the platform toolchain: GTK3/WebKitGTK 4.1 development packages on Linux, Xcode Command Line Tools on macOS, or the Windows desktop build prerequisites and WebView2. The CLI build does not require the Linux desktop headers.

\`\`\`bash
git clone https://github.com/SAPPHIR3-ROS3/Solomon.git
cd Solomon
make build
\`\`\`

\`make build\` prepares the Cursor integration, builds/stages the shared GUI, and compiles the CLI with version metadata. It can download existing locked dependencies. Do not add or update dependencies as an incidental part of a fix; discuss such changes separately with the maintainer.

Avoid \`make install\` or \`make hot-install\` just to compile a patch: these modify the installed application and coordinate a runtime restart. See [Building and releases](building-and-releases.md) for deployment and desktop requirements. \`make hot-install\` also works from a Solomon terminal; see [Rebuild from inside Solomon](building-and-releases.md#rebuild-from-inside-solomon).

## Find the relevant code

| Area | Location | Guide |
|---|---|---|
| CLI and daemon commands | \`cmd/solomon/\` | [Startup and CLI](../architecture/startup-and-cli.md) |
| Agent turns and tools | \`internal/agent/\` | [Agent turn pipeline](../architecture/agent-turn-pipeline.md) |
| Providers and streaming | \`internal/llm/\` | [LLM layer](../architecture/llm-layer.md) |
| Daemon HTTP, SSE and PTYs | \`internal/server/\` | [Local server](../architecture/server.md) |
| Shared React frontend | \`gui/src/\` | [GUI side panels](gui-side-panels.md) |
| Native Wails client | \`gui/desktop/\` | [Building and releases](building-and-releases.md) |
| Documentation | \`docs/\` | [Documentation index](../README.md) |

Use the [package index](../architecture/package-index.md) for the complete Go package map and the [cookbook](cookbook.md) for feature-specific recipes.

## Local development

For frontend dependencies and a development daemon, from the repository root:

\`\`\`bash
make gui-deps
solomon server status
\`\`\`

If no daemon is running, start \`solomon server start dev /absolute/path/to/Solomon/gui\`. If one is running, the same explicit command switches its frontend at runtime while preserving chats and terminal processes. Missing frontend dependencies are installed automatically before activation. Open the URL printed by \`solomon server status\`. \`make desktop-dev\` connects Wails to the running development server.

For interface personalization from an installed binary, ask Solomon in chat to
customize its interface. The \`customizeUI\` tool prepares version-matched sources
under \`SOLOMON_HOME/customization/gui\`, installs dependencies, and enables hot
reload without restarting the daemon. The equivalent CLI command is
\`solomon server customize\`. Existing source edits are preserved. Node.js and npm
are prerequisites. Use \`solomon server start normal\` to restore the bundled UI;
the editable sources remain on disk.

For a production frontend check, run \`make gui-build\`; direct \`go build\` does not refresh staged frontend assets. Use \`make desktop-build\` when changing the native client.

## Keep interfaces aligned

Keep shared behavior consistent across the CLI, web GUI, and desktop app. Differences are appropriate when a change is specific to one interface. Verify shared changes through each affected interface and describe any intentional differences in the pull request.

## Checks before a pull request

After preparing the build assets with \`make build\`, run:

\`\`\`bash
go vet ./...
go test ./... -count=1
make check-docs
npm --prefix gui test
npm --prefix gui run build
git diff --check
\`\`\`

For Linux CI parity, also run \`CGO_ENABLED=1 go run ./scripts/test_shards -race\` with a working C compiler. If the Cursor sidecar changed, run \`make cursor-proxy-test\`. Browser/device suites have separate prerequisites; see [Testing](testing.md). Do not use live paid model calls as ordinary regression tests.

Place root-module Go tests under \`test/\` (native suites use \`test/windows/\` and \`test/darwin/\`), separate TUI-module tests in their module's \`test/\`, GUI tests in \`gui/tests/\`, browser checks in \`gui/e2e/\`, and sidecar tests in \`integrations/cursor/test/\`. Prefer existing helpers, temporary directories and local HTTP fixtures. Root-suite tests that override \`SOLOMON_HOME\` should use \`setSolomonHome(t, home)\` so database pools are released during cleanup. Keep files at or below 500 lines and split by responsibility when necessary.

## Documentation-only changes

\`\`\`bash
make check-docs
git diff --check
\`\`\`

The existing checker verifies local Markdown links, heading anchors and cited code paths; the package checker verifies coverage of Go packages in the index. Both already run in the release CI matrix. They do not verify remote URL availability or prove that prose matches runtime behavior. Review documented commands against source and preview Markdown manually, including fenced examples and tables. No new documentation framework is required.

## Commits and pull requests

Write short, factual commit messages in English using \`type(scope): summary\`, with an optional scope. Use the body when the reason for the change needs context. Keep each pull request focused on one logical change.

- Explain the problem, chosen scope and observable behavior in English.
- List checks actually run, their results, and any platform or environment limitations.
- Include regression coverage and relevant documentation links.
- Review the diff for unrelated changes, generated assets and sensitive data.
- Keep release/tag creation separate from ordinary contribution checks.

## Reporting bugs

Include the Solomon version or commit, operating system and architecture, and how you ran Solomon, including the affected interface and any relevant mode or configuration. Give the shortest steps to reproduce the bug, the expected behavior, and what actually happened. For shared behavior, note which interfaces you checked and whether their results differ.

## See also

- [Testing](testing.md)
- [Building and releases](building-and-releases.md)
- [Troubleshooting](../user-guide/troubleshooting.md)
`})))()}var l;function u(){return(u=e((()=>{l="# Cookbook\n\nStep-by-step recipes for common changes. Each lists files, order, tests, and docs. Testing detail: [Testing](testing.md). Package context: [architecture portal](../architecture/README.md).\n\n## Add a slash command\n\n1. Implement handler in [`internal/agent/commands/`](../../internal/agent/commands/) (new file or existing).\n2. Register in [`builtin_slash.go`](../../internal/agent/commands/builtin_slash.go) (`slashBuiltin` entry with keys, help text and dispatch).\n3. [`help.go`](../../internal/agent/commands/help.go) derives `Registry` and the sorted `/help` catalogue from that entry; no second registration is needed.\n4. Wire callbacks on [`commands.Deps`](../../internal/agent/commands/deps.go) if the command needs runtime state — set in [`slash_deps.go`](../../internal/agent/runtime/slash_deps.go).\n5. Optional: first-arg completion in [`replcomplete/slash_args.go`](../../internal/agent/runtime/replcomplete/slash_args.go).\n6. Test: [`test/slash_dispatch_test.go`](../../test/slash_dispatch_test.go) using [`testDeps`](../../test/helpers_test.go).\n7. Docs: [Usage and commands](../user-guide/usage-and-commands.md) if user-facing.\n\n**Do not** parse slash lines outside [`slash/dispatch.go`](../../internal/agent/slash/dispatch.go).\n\n## Add a native tool (plan or build)\n\n1. Implement tool in [`internal/agent/tools/`](../../internal/agent/tools/) (handler func).\n2. For a directly exposed tool, register its OpenAI schema in [`params.go`](../../internal/agent/tools/params.go) for agent or chat mode. For a deferred tool, add its catalog entry and SDK signature in [`search_tools.go`](../../internal/agent/tools/search_tools.go), plus its helper in [`internal/sandbox/sdk/`](../../internal/sandbox/sdk/).\n3. Route execution in [`exec.go`](../../internal/agent/tools/exec.go), including internal-name recognition, mode guards and dispatch. Deferred agent tools run through `orchestrate`; add the name in [`deferred.go`](../../internal/agent/tools/deferred.go) if legacy XML must also accept it.\n4. If the tool needs env/context, extend [`toolenv/env.go`](../../internal/agent/toolenv/env.go), wire fields in [`runtime/exec.go`](../../internal/agent/runtime/exec.go) `toolEnv()`, read from handler via `tools.Env` alias ([`tools/env.go`](../../internal/agent/tools/env.go)).\n5. Update the appropriate `dump_*.go` listing for prompt exposure. Keep a required nonempty `intent` in the schema and SDK contract. Planning is session state, not a separate execution mode.\n6. Test: new or extended file in [`test/`](../../test/) with `t.TempDir()` for filesystem tools.\n7. Docs: [Native tools](../architecture/native-tools.md), [Plan vs build](../architecture/plan-vs-build.md) if mode-specific.\n\nMCP tools are separate — configure `mcp.json`, not this path ([MCP integration](../architecture/mcp-integration.md)).\n\n## Change the agent turn loop or legacy XML\n\n1. User-message preparation: [`internal/agent/runtime/turns.go`](../../internal/agent/runtime/turns.go). The stream/turn loop is [`turnloop/loop.go`](../../internal/agent/runtime/turnloop/loop.go), wired through [`bridge.go`](../../internal/agent/runtime/bridge.go).\n2. Native vs legacy resolution: [`legacy.go`](../../internal/agent/runtime/legacy.go).\n3. Terminal tool lines / legacy stream writer: [`tool_print.go`](../../internal/agent/runtime/tool_print.go).\n4. XML parse/stream: [`internal/tooling/`](../../internal/tooling/).\n5. Test: [`legacy_runtime_test.go`](../../test/legacy_runtime_test.go), [`legacy_tools_test.go`](../../test/legacy_tools_test.go).\n6. Docs: [Agent turn pipeline](../architecture/agent-turn-pipeline.md).\n\nPreserve: fail-closed stream integrity ([`llm/stream/completion.go`](../../internal/llm/stream/completion.go)), SIGINT cancel via `WithCancelCause`.\n\n## Modify REPL input or tab completion\n\n1. Keys/buffer: [`repl/editor/read.go`](../../internal/agent/runtime/repl/editor/read.go).\n2. Redraw: [`repl/editor/refresh.go`](../../internal/agent/runtime/repl/editor/refresh.go).\n3. Loop dispatch: [`repl/loop.go`](../../internal/agent/runtime/repl/loop.go).\n4. Completion: [`replcomplete/`](../../internal/agent/runtime/replcomplete/) + wiring [`replcomplete_runtime.go`](../../internal/agent/runtime/replcomplete_runtime.go).\n5. Add test exports in [`editor/editorhistory.go`](../../internal/agent/runtime/repl/editor/editorhistory.go) if needed.\n6. Test: [`repl_editor_test.go`](../../test/repl_editor_test.go), [`repl_complete_*_test.go`](../../test/).\n7. Docs: [Runtime — REPL input](../architecture/runtime-repl.md).\n\n## Add a web search engine\n\n1. Implement [`search.Engine`](../../internal/search/engine.go) in new file under [`internal/search/`](../../internal/search/).\n2. Register a direct engine with `search.Register` in its implementation and add its config keys. [`web_search.go`](../../internal/agent/tools/web_search.go) calls the registry; the internal MCP route is wired in [`search/router.go`](../../internal/search/router.go).\n3. Test: focused test with HTTP stub if the engine calls the network.\n4. Docs: [Configuration — web search](../user-guide/configuration.md), [Supporting packages](../architecture/supporting-packages.md).\n\n## Change deep research\n\n1. Job lifecycle and record snapshots: [`internal/research/job.go`](../../internal/research/job.go) and [`types.go`](../../internal/research/types.go).\n2. Engine rounds, extraction, and report rendering: [`internal/research/engine.go`](../../internal/research/engine.go) and [`html/`](../../internal/research/html/).\n3. Runtime/native/slash surfaces: [`researchmanager.go`](../../internal/agent/runtime/researchmanager.go), [`deep_research.go`](../../internal/agent/tools/deep_research.go), and [`research.go`](../../internal/agent/commands/research.go).\n4. Keep status reads independent from background mutations; test the runtime and web adapters through [`test/web_surfaces_test.go`](../../test/web_surfaces_test.go) and run the Linux `-race` command before committing.\n5. Docs: [Deep research](../architecture/research.md), [Usage — `/research`](../user-guide/usage-and-commands.md#research), [Configuration](../user-guide/configuration.md#deep-research), and [Data layout](../user-guide/data-layout.md#deep-research-files).\n\n## Add or change an LLM provider path\n\n1. Provider config: [`internal/config/`](../../internal/config/), wizard [`commands/connect/`](../../internal/agent/commands/connect/).\n2. Backend factory: [`internal/llm/factory.go`](../../internal/llm/factory.go).\n3. Protocol adapter: `openai_backend.go` or `anthropic_*.go`.\n4. OAuth (ChatGPT Sub): [`internal/auth/openai/codex/`](../../internal/auth/openai/codex/), [`providersetup/`](../../internal/providersetup/).\n5. Test: `httptest` — see [`api_resilience_*_test.go`](../../test/), [`provider_auth_test.go`](../../test/provider_auth_test.go).\n6. Docs: [Configuration](../user-guide/configuration.md), [LLM layer](../architecture/llm-layer.md).\n\n## Cursor sidecar / bridge change\n\n1. Go process/install: [`internal/integrations/cursor/`](../../internal/integrations/cursor/).\n2. Node proxy: [`integrations/cursor/src/`](../../integrations/cursor/src/) — especially [`legacy.ts`](../../integrations/cursor/src/legacy.ts), [`chat.ts`](../../integrations/cursor/src/chat.ts).\n3. Runtime hooks: [`cursor_sidecar.go`](../../internal/agent/runtime/cursor_sidecar.go), [`cursor_native_display.go`](../../internal/agent/runtime/cursor_native_display.go).\n4. Rebuild embed: `go run scripts/cursor_bundler.go build && go run scripts/cursor_bundler.go bundle` (or `make build`).\n5. Test: Go [`stream_cursor_tool_test.go`](../../test/stream_cursor_tool_test.go); TS `make cursor-proxy-test`.\n6. Docs: [Cursor integration](../architecture/cursor-integration.md) — update tool bridge table if aliases change.\n\n## Docs change checklist\n\n1. Update the architecture or user article for the behavior change.\n2. Add or link tests in the article if non-obvious.\n3. Run `make check-docs` (markdown links, anchors, cited paths, package index).\n\nDesign rationale stays in **architecture** articles; there is no separate ADR folder.\n\n## See also\n\n- [Testing](testing.md)\n- [Building and releases](building-and-releases.md)\n- [Runtime hub](../architecture/runtime.md)\n"})))()}var d;function f(){return(f=e((()=>{d=`# GUI side panels

The desktop GUI has a project sidebar on the left and a file explorer on the
right. Both panels can be opened independently from their always-visible title
bar controls.

## Resizing

Each panel is resized from its inner edge and stores its preferred width in
browser local storage. The visible width is constrained by two rules:

1. It grows only as far as needed to show the longest currently visible row,
   including icons, indentation, padding, and a chat's relative-time label.
2. The welcome composer remains centered and has priority. A panel stops before
   its configured gap to the composer, even when a row would otherwise require
   more room.

The width calculation uses the rendered rows rather than string-length
estimates, so ellipsized labels can request the correct available width.

## Scroll fades

Both panels fade their scrollable lists at the top and bottom edges. Opacity
ramps with scroll position over a short distance so the fade appears only when
content is clipped in that direction.

## File explorer

The right panel lists directory entries one level at a time and expands folders
on demand. Expanded folders and scroll position are restored per project from
browser local storage.

A filter field above the file list matches entry names with a case-insensitive
substring. While filtering, only matching files and ancestor folders remain
visible; folders that contain loaded matches stay expanded so results stay
reachable. The filter only sees entries already loaded into the tree.

Selected filenames and folders use dedicated icons from \`gui/public/vscode-icons\`,
including Makefile, \`go.mod\` / \`go.sum\`, LICENSE variants, and the \`.git\`
folder.

## File explorer data

The editor stores its open tabs, drafts, expanded folders, and root collapse
state separately for each project. Each tab also restores its cursor, selection,
and scroll viewport when switching views or reopening the page. Enter keeps
the current indentation, and bracket/quote pairs close automatically without
a language server. Edits autosave after 500 ms of inactivity
and flush when the editor unmounts or the page is hidden. Writes to the same
file run in order, including across Editor / Agent navigation. Failed saves
retain a local draft; restored clean tabs read their current contents from disk.

The web development endpoint and the Wails desktop bridge both take a
registered project ID plus a relative directory path. They reject paths that
escape the registered project root.

## Chat navigation

Each project/chat has its own composer draft. Unsent text and terminal clips
are saved in browser local storage; attached images remain available while
navigating within the current page. A completed send clears only its original
draft, and leaves newer edits and other chats untouched. Chat reading positions
are retained in browser session storage, including whether the view was
following the latest message or scrolled up to read earlier content.
`})))()}var p;function m(){return(m=e((()=>{p=`# Diagnostic logging

Solomon writes operational diagnostics to the log database \`~/.solomon/logs.db\`
(table \`log_event\`); the daily files under \`~/.solomon/logs/\` are only a
fallback when the database cannot be opened. Entries use \`[DIAGNOSTIC]\` and include their severity in
\`severity\`, a precise timestamp, and the emitting \`source_pid\`. They respect the configured log level and do not create GUI
notifications. The existing seven-day retention remains in effect.

## Investigation fields

- HTTP failures include a generated \`request_id\`, method, registered route,
  operation, status, elapsed time, response size, and available error context.
  \`X-Solomon-Request-ID\` returns the same identifier to the client. Request
  query strings, headers, bodies, and response bodies are not recorded.
- Failed, canceled, timed-out, or slow subprocesses include their operation,
  executable name, PID, exit code, process state, duration, and context error.
  Arguments, shell scripts, environment variables, and command output are
  excluded. Successful subprocesses shorter than one second remain quiet.
- Git baseline subprocesses inherit the HTTP request identifier. This connects
  an editor request to a specific Git PID and distinguishes cancellation from
  the five-second baseline deadline. Files absent from the committed tree,
  repositories without commits, and ordinary non-repository probes are normal
  results. Canceled editor requests do not create error notifications; actual
  Git failures still retain process diagnostics.
- On Linux, signal exits also record available system memory, parent RSS and
  swap, and cumulative kernel and cgroup OOM counters when readable. Counters
  are evidence to correlate with the event; a nonzero historical counter alone
  does not establish the cause of a particular exit.
- Managed process shutdown paths record the PID and requested termination
  reason before signaling the process.
- HTTP server failures include the latest available profiler RSS and Go heap
  sample and the observed RSS peak. These are sampled values, not a heap dump
  captured at the instant of failure.
- Outbound HTTP diagnostics include method, host, status, duration, error type,
  the error message, cancellation, and route-change context. Messages pass
  through report redaction, which replaces paths, query strings, IP addresses,
  e-mail addresses and credentials; headers and bodies are excluded.
- Chat lifecycle, stream write failures, rejected chat cache entries,
  configuration persistence stages, ACP protocol/output failures, sidecar
  exits, and desktop proxy fallback have explicit diagnostic events.
- Desktop daemon handling records the error text and duration of startup,
  automatic recovery, proxy failures (canceled client requests stay at info),
  the Settings daemon toggle, each "Restart services" stage (authorization,
  stop, forced stop, start) and report delivery. \`server start\` failures and a
  daemon exiting with an error are recorded by the CLI.

## Diagnostic reports

The optional note is sent as written, so it can carry a contact; everything else
in the report is redacted. \`solomon support\` reads the log database read-only. Errors and warnings get
most of the 32 KiB log budget and info lines fill the rest, so a burst of info
cannot push out the cause of a failure. Lines that differ only in numbers or
identifiers are collapsed into the newest one with
\`[repeated N times since <time>]\`. The GUI adds up to 30 recent error and
warning notifications that it raised itself (they otherwise live only in the
WebView storage) as \`[gui]\` lines, followed by the daemon diagnostics.

## GUI and protocol coverage

The desktop and ACP entry points initialize persistent logging independently
of the interactive CLI. GUI runtime exceptions, unhandled promise rejections,
React root errors, and selected background failures send metadata to the local
daemon. The payload contains an error class, stage, asset basename and numeric
location, never an exception message or document content.

GUI delivery is limited to ten events per minute per client and twenty per
minute at the daemon. Payloads are limited to 1 KiB. Delivery uses a three-second
timeout and does not retry recursively. If the daemon is unavailable, the
browser console receives the same metadata. Expected aborts remain quiet.
Healthy HTTP polling remains quiet; mutations and requests taking at least one
second are logged. Diagnostic strings are bounded, made single-line, and
passed through credential and personal-data redaction.

Each GUI page load also posts \`POST /__solomon/client-page-load\` with the navigation type, the component that requested the reload (\`daemon-restart\`, \`vite-reconnect\`, \`vite-update\`, \`startup-retry\`, \`error-boundary\` or empty), the time since the page was last hidden, whether the browser session is new, whether the app runs standalone, and the client platform derived from the user agent. The daemon validates the fields, accepts twenty events per minute and logs them as \`GUI page load\`. Interpretation is described in [Phone and remote access](../user-guide/phone-and-remote-access.md#unexpected-reloads).

Logging storage failures have a rate-limited stderr fallback, without calling
the logger recursively. This covers directory creation, opening and writing
the notification journal, and writing or rotating daily logs.

## Repository audit

Run \`go run ./scripts/logging\` from the repository. It scans owned Go,
TypeScript, JavaScript, Python, shell and PowerShell sources, including the CLI,
backend, desktop, GUI, integrations, TUI, prototype, site and build scripts.
Generated code, bundled assets, dependencies and tests are excluded. It reports
per-directory inventory and candidates involving subprocesses without local
logging, ignored results, or empty exception handlers.

The initial audit covered approximately 1,100 files. Candidates were reviewed
by their observation boundary: HTTP handlers, tool dispatch, provider retry
loops, persistence entry points, subprocess supervision, and standalone command
stderr. Pure transformations do not need their own logs when their callers
already record the failure. Hash writes, normal EOF, optional availability
probes, best-effort response-body closes, and cleanup after an already reported
failure intentionally remain quiet. Promise handlers that settle a queue after
the original caller receives its rejection are not independent error losses.

The inventory is heuristic and remains useful after this pass; a reported
candidate is not automatically a defect, and its absence does not prove that
every possible failure is observable. Diagnostic changes require a new build
and normal application restart to affect already running binaries.
`})))()}var h;function g(){return(g=e((()=>{h=`# Memory diagnostics

The daemon samples its Go heap and owned Linux processes every ten seconds. It
keeps the latest 60 samples in memory (about ten minutes) and an observed RSS peak
for the lifetime of the collector. \`GET /__solomon/memory\` returns this bounded
history through the existing daemon API. Nothing is persisted; external transmission occurs only through report submission.
Anonymous reports include the metrics as a JSON string in the \`memory\` field.
The complete serialized HTTP payload is limited to 48 KiB. Logs retain their
32 KiB raw allowance; the encoded memory string is limited to 16 KiB. Oldest
samples are removed as needed, preserving the observed peak and newest samples.
If JSON escaping and metadata overflow the total budget, the oldest log text is
trimmed on Unicode boundaries. Local diagnostics retain the full 60 samples.

The process groups are the daemon itself, desktop clients registered in this
Solomon home's lifecycle registry, and WebKit helpers descended from those
clients. Desktop registration must match the process creation identity and the
actual executable file; executable basenames are restricted to Solomon binaries.
Only processes belonging to the current OS user are measured. PID reuse, stale
registrations, and mismatched executables are rejected. The collector follows
WebKit and sandbox wrapper children, not arbitrary applications launched by the
desktop. It never selects all WebKit processes by name. Discovery is bounded to
256 processes and 16 descendant levels per scan.

This scope excludes external browsers, tool commands, provider CLIs, MCP servers,
Vite, and independent terminal clients. Only registered desktop clients are
included; an unregistered client is omitted rather than guessed. On non-Linux
systems the Go heap remains available and \`processMetricsAvailable\` is false.
Incomplete access to desktop helpers can undercount their usage. RSS is resident
memory, not virtual address space; summed RSS can count shared pages more than
once. Swap is reported separately. The peak is sampled, not an OS high-water mark.
This is footprint monitoring, not an allocation stack profiler or a heap dump. For
stacks, see [Profiling](profiling.md).

The output schema contains only fixed group names, counts, byte values, GC
counts, and elapsed seconds. It contains no PIDs, process arguments, filesystem
paths, environment variables, user identifiers, chat content, or memory contents.

## Report budget

The approved serialized report budget is 48 KiB, including all fields and JSON
escaping. Memory metrics receive at most 16 KiB of encoded JSON string data.
Tests cover populated maximum counters, sample trimming, Unicode logs, and
escaping expansion. The remote receiver is outside this repository; its schema
and body limit have not been verified or changed. Local tests use a mock receiver
and never send diagnostic data to the production endpoint.

## Snapshot recursion fix

File change capture excludes every \`solomon-changes-*\` path component, including
explicit targets and resolved symlink aliases. Directory traversal prunes these
folders and Git discovery also filters them. Session loading removes contaminated
internal snapshot entries from ledgers and saved turn summaries, including branch
and archived messages, without deleting legitimate project changes. Existing
transcript files are not rewritten by inspection; the ordinary save lifecycle
persists the cleaned session when it next saves.

Sidebar listing streams only session metadata and message times, rather than
retaining complete transcripts and ledgers for every chat. A bounded metadata
cache is invalidated by file identity, size, or modification time. The first read still scans
the complete JSON file and may allocate individual large strings while skipping
values. Opening an old bloated transcript still needs its initial full decode;
this change does not perform an on-disk migration of the user's saved chats.
Subagent polling waits for each response and aborts requests on selection changes.
`})))()}var _;function v(){return(v=e((()=>{_=`# Memory measurements

Measured on 2026-10-15 with Node 20.19.2, Vite 8.1.5, Linux and 16 available
logical CPUs. Values describe these local runs, rather than memory limits.

The baseline already has selective dependency prebundling in \`vite.config.ts\`.
Each measurement uses a separate Vite process and an isolated headless browser.
Cold runs use a new temporary dependency cache; warm runs reuse that cache in a
new process. Browser JavaScript heap values come from \`Runtime.getHeapUsage\`;
they are not the total RAM used by Chrome. Server values are RSS from Node.

| Measurement | Before these changes | After |
| --- | ---: | ---: |
| Vite RSS, cold cache, home loaded | 831 MiB | 597 MiB |
| Vite RSS, cold cache, five languages loaded | 853 MiB | 632 MiB |
| Modules registered by Vite on home | 347 | 267 |
| Modules registered after a plain code fence | 589 | 267 |
| Browser JS heap added by a plain code fence | about 10 MiB | below 0.1 MiB |
| Engine requests caused by a plain code fence | 2 | 0 |

The cold-start reduction comes primarily from limiting Rolldown's Rayon worker
pool to two threads. The development daemon and \`npm run dev\` set this default
before loading the compiler. A nonempty \`RAYON_NUM_THREADS\` setting is preserved.
Production builds retain their normal parallelism.

Plain code fences and unknown file types no longer initialize Shiki or its
Oniguruma WASM engine. Real languages still initialize the engine when needed.
The editor keeps its default foreground color without allocating per-token
decorations for plain files. The embedded documentation is imported only when
the Docs section is opened.

Warm-cache RSS varied by tens of MiB between runs, including due to garbage
collection and retained native allocator memory. Do not infer a fixed percentage
reduction or an upper bound from one RSS sample. Loading real languages and
opening documentation will still consume additional memory.

Disabling development source maps or removing the inline WASM module from
prebundling did not produce a consistent overall saving in the trials and was
not retained. The backend remained around 70 MiB at rest; no forced garbage
collection or backend memory cap was introduced.

Relevant checks:

\`\`\`sh
go test ./test -run TestViteWorkerBudgetAndArgumentForwarding -count=1
cd gui
node --test e2e/syntaxMemory.test.mjs tests/settingsLocation.test.mjs
npm run build
SOLOMON_TEST_BINARY=/path/to/a/newly-built/solomon node --test e2e/mobile.test.mjs
\`\`\`

The syntax browser checks verify that plain text does not request an engine,
that LF/CRLF content and token offsets are preserved, that real grammars still
work, and that the embedded manual loads only after opening Docs.
`})))()}var y;function b(){return(b=e((()=>{y=`# Profiling the daemon

\`solomon debug profile\` captures [pprof](https://pkg.go.dev/runtime/pprof)
profiles of the running daemon and saves them as files. They show which code
uses CPU and memory, or waits on locks. For memory totals over time, see
[Memory diagnostics](memory-diagnostics.md).

## Quick start

\`\`\`bash
solomon debug profile
\`\`\`

This records the CPU for 30 seconds, takes a heap snapshot, and saves both in
the current directory. Reproduce the slow operation while the CPU capture runs.
Each saved file is printed with the command that opens it:

\`\`\`bash
go tool pprof -http=: solomon-cpu-20261223-150405.pprof
go tool pprof -top solomon-cpu-20261223-150405.pprof
\`\`\`

\`-http=:\` opens an interactive view in the browser; its graph needs Graphviz.
\`-top\` prints a table in the terminal. Capturing does not need Go installed;
reading a profile does.

## Which profile to use

| Symptom | Option | Shows |
|---|---|---|
| High CPU, slow responses under load | \`--cpu [duration]\` | Functions using CPU time |
| Slow only with concurrent work | \`--locks [duration]\` | Contended locks, from the mutex or block profile |
| Slow with an idle CPU | \`--block [duration]\` | Waits on channels and locks |
| Known lock contention | \`--mutex [duration]\` | Code holding contended locks |
| High memory | \`--heap\` | Live allocations, after a garbage collection |
| Frequent garbage collection | \`--allocs\` | Allocations since the daemon started |
| Stuck operation, growing goroutine count | \`--goroutine\` | Current stack of every goroutine |

Options can be combined and run in the given order. Durations go from \`1s\` to
\`5m\` and default to \`30s\`. \`--output <directory>\` changes the destination.

\`\`\`bash
solomon debug profile --cpu 10s --goroutine --output ./profiles
\`\`\`

\`--locks\` records the mutex and block profiles over the same interval and saves
one. It keeps mutex, which names the code holding the lock, unless that covers
less than 80% of the lock waiting seen by block. It then saves block, which
names the code waiting, and prints a command filtered to locks.

To find a leak, capture \`--heap\` twice and compare the files:

\`\`\`bash
go tool pprof -http=: -diff_base first.pprof second.pprof
\`\`\`

## HTTP endpoint

\`GET /__solomon/pprof/<kind>\` returns the same data, where \`<kind>\` is \`cpu\`,
\`locks\`, \`block\`, \`mutex\`, \`heap\`, \`allocs\` or \`goroutine\`. The first four accept
\`?seconds=N\`. For \`locks\`, the \`X-Solomon-Profile\` header names the chosen profile. \`go tool pprof\` can read it directly:

\`\`\`bash
go tool pprof -http=: "http://127.0.0.1:64000/__solomon/pprof/cpu?seconds=10"
\`\`\`

| Status | Meaning |
|---|---|
| 400 | Invalid duration, or \`seconds\` on a snapshot |
| 403 | Request not made from this computer |
| 404 | Unknown profile, or a daemon older than this feature |
| 409 | Another timed capture is running |

Only loopback connections to a loopback address or \`localhost\` are served.
Devices allowed on the network, reverse proxies using another host name and
other websites are refused. Any local user of the computer can use it.

## Behavior and limits

- Block and mutex collection is enabled only during its capture and disabled
  afterwards. The result covers that interval, not earlier captures. Block
  events are sampled at 10 µs; all mutex contention is recorded.
- A lock whose wait queue never empties during a mutex capture can be missing,
  because the Go runtime does not time waiters queued before collection began.
  \`--locks\` detects this and saves the block profile instead.
- Interrupting the command or stopping the daemon ends the capture. No partial
  file is saved.
- Only the daemon is profiled. Desktop, sandbox workers, sidecars and tool
  commands are separate processes.
- Go samples heap allocations, about one every 512 KiB, so small totals are
  estimates.

## Privacy

Profiles contain function names, source file paths of the build, the path of
the executable, counts, sizes and times. They do not contain memory contents,
chats or secrets. Files are readable only by the current user on Unix, and
\`solomon support\` never includes them: attach them to an issue yourself.

## Implementation

\`internal/profiling\` holds the capture handler and the client,
\`internal/server/profiling_api.go\` the access check, and \`cmd/solomon/debug\`
the command. Tests are in \`test/profiling_test.go\`.
`})))()}var x;function S(){return(S=e((()=>{x=`# Recent workspace and runtime improvements

This page summarizes the user-visible behavior introduced across the desktop GUI, server runtime, model management, integrations, and developer tooling.

## Chat and images

- The chat view is split into focused renderers for messages, tool activity, tool results, footers, subagent panels, and scrolling behavior.
- Composer image attachments are preserved when a message is sent and restored when a chat is reopened.
- Visible \`[img-N]\` references are rendered consistently in Markdown while code blocks, links, and malformed tags remain unchanged.
- The image lightbox supports drawing, shapes, text, erasing, moving, resizing, and cropping before an attachment is sent.
- Compact Go snippets returned by tools can be formatted by the server for display without changing invalid source.

## Active agents

The side panel includes an Active Agents view backed by the server's active-agent tree. Root chats and nested subagents are grouped by project, expose their current status, and can be opened from the tree. The view polls while open so completed and interrupted work is reflected without reloading the application.

## Integrated terminal

Terminal sessions are managed by the extracted integrated-shell component and persist per project. Selected terminal output can be captured as a clip and referenced from the composer. Clip references use the same safe Markdown decoration path as image references.

## Settings

Opening settings from the side panel navigates to \`/settings\`. Chat, Models, and Docs stay on that page. A direct visit or reload keeps the settings page open, and the browser back button returns toward home.

## Models and providers

- Model catalog loading is shared consistently across server and desktop clients.
- Providers can be connected from Settings and the catalog can be refreshed without replacing unrelated configuration changes.
- Current model and reasoning-effort updates use targeted configuration writes.
- Model visibility is stored independently in \`model-visibility.json\`; legacy \`hidden_models\` values are migrated on the first visibility update.
- Cursor flagship selection handles additional Grok version and reasoning-tier forms.

See [Configuration](../user-guide/configuration.md) for persistence details.

## ChatGPT Sub compatibility

Solomon resolves the stable \`@openai/codex\` client version from the npm registry, caches it under \`SOLOMON_HOME\`, and falls back safely when the registry is unavailable. Upstream Codex errors are decoded into actionable messages, including unsupported-model responses.

## Runtime reliability

- Stream completion preserves backend metadata and normalizes oversized inline reasoning whitespace.
- Automatic compaction can complete ephemerally without corrupting the turn loop.
- Recent chats use the last user-message time, keeping project ordering and statistics current.
- \`@\` expansion rejects binary files, and nested \`.gitignore\` matching handles path boundaries correctly.
- Server status reports the active GUI source in development mode and clears stale runtime state when the recorded process is unhealthy.

See [Server architecture](../architecture/server.md) and [Usage and commands](../user-guide/usage-and-commands.md) for operational details.

## Validation

Run the repository-wide suite with:

    make test
    make check-docs

The suite builds and tests the Cursor integration, runs all Go tests, and validates documentation links and package indexes.
`})))()}var C;function w(){return(w=e((()=>{C="# Testing\n\nHow Solomon tests are organized, which style to use, and shared helpers. Commands and CI: [Building and releases](building-and-releases.md).\n\n## Layout\n\n| Rule | Detail |\n|------|--------|\n| Location | Root-module Go tests under [`test/`](../../test/); main suite package `test`, native suites in `test/windows/` and `test/darwin/`. Separate TUI modules use their own `test/` folders |\n| Colocation | Do **not** add `*_test.go` next to `internal/` sources |\n| Enforcement | [`test/test_layout_test.go`](../../test/test_layout_test.go) checks Go's `go list -test ./...` metadata and fails when Go detects tests outside `test/` |\n| Init | [`test/init_test.go`](../../test/init_test.go) — `TestMain` sets logging for the suite |\n| CI | `go vet ./...`, documentation/package checks, and tests on Linux, Windows and macOS; Linux uses the race detector ([`release.yml`](../../.github/workflows/release.yml), see [CI parts](#ci-parts)) |\n\nRun everything:\n\n```bash\ngo test ./... -count=1\ngo run ./scripts/test_shards                             # the same tests in parallel processes\nCGO_ENABLED=1 go run ./scripts/test_shards -race         # Linux CI parity\n```\n\nOn Linux, `test_shards` keeps the temporary files of all tests in one `/tmp/st*` folder and removes it at the end, including what killed test processes leave behind. The name is short because Unix socket paths have a length limit.\n\nFocused:\n\n```bash\ngo test ./test -run TestSlashDispatch -count=1\ngo test ./test -run TestLegacy -count=1\ngo test ./test -run TestRepl -count=1\n```\n\n### CI parts\n\nOn each platform one `checks` job ([`checks`](../../.github/actions/checks/action.yml)) runs beside the test jobs ([`tests`](../../.github/actions/tests/action.yml)). A test job runs one part of the suite with [`scripts/test_shards`](../../scripts/test_shards/main.go):\n\n- It builds each test package once and divides `test/` into groups of whole files. `-part 2/3` takes every third group, so the parts never overlap and together hold every test that the binary lists. A listed test that did not run is an error.\n- `-workers` processes take the groups from one queue. The local default is the number of CPU cores; CI uses four workers on Linux and three on Windows and macOS. A test must therefore not depend on the state of the computer: use temporary folders and free ports, and wait for a condition instead of a fixed time.\n- `test/windows` and `test/darwin` change settings of the computer. Each runs whole, in one process of the first part.\n- The log ends with the slowest tests. To change the number of parts, edit the matrix in `release.yml`.\n\nRace instrumentation makes the WASM compiler's `wazevo/backend/...` packages and `wazevo/ssa` much slower, so `-race` builds those paths without it. They only compute; everything else, including Solomon and the rest of `wazero`, stays instrumented.\n\n## Test pyramid (Solomon)\n\n| Level | Use when | Typical setup |\n|-------|----------|---------------|\n| **Pure unit** | Parsers, labels, glob, legacy XML, atmention scoring | Call `internal/` directly; no disk/network |\n| **Component** | Slash handlers, editor keys, completion | [`testDeps`](../../test/helpers_test.go), [`*ForTest`](../../internal/agent/runtime/repl/editor/editorhistory.go) |\n| **HTTP stub** | LLM resilience, Anthropic/OpenAI streams, Codex request shape | [`httptest.Server`](../../test/api_resilience_anthropic_test.go), mock OpenAI client |\n| **Filesystem** | `editFile`, skills registry, chatstore paths | [`t.TempDir()`](../../test/edit_file_test.go), temp project root |\n| **Minimal runtime** | Turn resolution, legacy force, tool routing | `&agentruntime.Runtime{...}` with fields set — no full REPL ([`legacy_runtime_test.go`](../../test/legacy_runtime_test.go)) |\n\nThere is **no** project-wide mock framework. Prefer real temp dirs and small structs over heavy interfaces.\n\n## When to mock vs integrate\n\n### Prefer real / local\n\n- File tools (`readFile`, `editFile`, `find`) — real files under `t.TempDir()`\n- Slash dispatch — real handler funcs via `testDeps`, capture `bytes.Buffer` on `Out`\n- REPL editor — `NewMultilineEditorForTest` with real completion env where needed\n- Checkpoint staging — temp session dirs ([`checkpoint_staging_test.go`](../../test/checkpoint_staging_test.go))\n- Config load/save — temp `~/.solomon` home when tests override paths\n\n### Prefer stub / fake\n\n- **LLM HTTP** — `httptest` servers; never call live provider APIs in CI\n- **Provider client in slash tests** — dummy base URL in `testDeps` (`http://127.0.0.1:9`)\n- **`SaveCfg` / MCP connect** — no-op callbacks in `testDeps` unless the test targets persistence\n- **Cursor sidecar process** — test Go install paths and stream bridge without starting Node when possible ([`cursor_paths_test.go`](../../test/cursor_paths_test.go))\n\n### Avoid\n\n- Asserting exact ANSI escape sequences — test classification, substrings, or plain `termcolor` helpers\n- Network to GitHub/releases in unit tests (updater tests stub HTTP)\n- Full interactive REPL driving a real TTY\n\n## Shared helpers\n\n| Helper | File | Purpose |\n|--------|------|---------|\n| `testDeps(sess)` | [`helpers_test.go`](../../test/helpers_test.go) | Minimal [`commands.Deps`](../../internal/agent/commands/deps.go) for slash tests |\n| `NewMultilineEditorForTest` | [`editor/editorhistory.go`](../../internal/agent/runtime/repl/editor/editorhistory.go) | Editor buffer, keys, completion without a terminal |\n| `NewInputHistoryForTest` | same | Input/shell history |\n| `ReplCompleteResetGoCacheForTest` | [`replcomplete/go.go`](../../internal/agent/runtime/replcomplete/go.go) | Reset `go` subcommand cache between tests |\n| `testToolOutputService` | [`tooloutput_test.go`](../../test/tooloutput_test.go) | Tool spill limits |\n| `setSolomonHome(t, home)` | [`init_test.go`](../../test/init_test.go) | Override `SOLOMON_HOME` and release data/log database pools during cleanup |\n\nWhen REPL behavior needs new assertions, add **`ForTest` exports** in `editor/editorhistory.go` rather than exporting production APIs.\n\n## Conventions\n\n- **Naming:** `TestArea_behavior` or `TestFunction_scenario` — match the file you extend (`TestSlashDispatch_*`, `TestResolveTurnInvocations_*`)\n- **Regression:** bug fix should include a test that fails without the fix\n- **Table-driven:** use when the file already does; not mandatory everywhere\n- **Parallel:** rare; default sequential is fine\n- **Cursor bundle:** `make test` / CI run `cursor_bundler` before tests ([`Makefile`](../../Makefile))\n\n## Mobile browser checks\n\nAfter `make gui-deps`, run:\n\n```bash\nnpm --prefix gui test\nSOLOMON_TEST_BINARY=\"$(command -v solomon)\" npm --prefix gui run test:mobile\n```\n\nThe mobile suite uses `playwright-core` with an installed Chromium browser.\nSet `SOLOMON_TEST_BROWSER` to the browser executable when it is outside the\nusual Linux paths. It starts its own daemon and Vite instance with a temporary\nSolomon home, workspace and dependency cache; it does not restart the user's\nrunning daemon. Model catalog and chat replies are fixtures, so the suite does\nnot make paid inference requests. File saving and terminal PTYs use real APIs.\n\nBy default it serves the source frontend in development mode. To check a binary\ncontaining the compiled frontend, set `SOLOMON_TEST_MODE=normal` and point\n`SOLOMON_TEST_BINARY` at that binary after `make gui-build` and a Go build.\n\nThe suite covers phone portrait/landscape sizes, touch navigation, model menus,\nphoto attachments, IME confirmation, keyboard resizing without losing drafts,\nSSE replies, file saving, terminal WebSockets and desktop navigation. When a LAN\ninterface is available, it also verifies API/WebSocket access from that host and\nclipboard copying over HTTP. Device emulation does not replace testing Safari\nand Android browsers on physical phones.\n\n## Coverage map\n\n| Area | Test files | Architecture / debug |\n|------|------------|----------------------|\n| Slash | `slash_dispatch_test.go` | [Skills and slash](../architecture/skills-and-slash.md) |\n| Legacy XML | `legacy_tools_test.go`, `legacy_runtime_test.go` | [Agent turn pipeline](../architecture/agent-turn-pipeline.md) |\n| REPL / completion | `repl_editor_test.go`, `repl_complete_*.go`, `repl_highlight_test.go` | [Runtime — REPL](../architecture/runtime-repl.md) |\n| Checkpoints | `checkpoint_truncate_test.go`, `checkpoint_staging_test.go` | [Checkpoints](../architecture/checkpoints.md) |\n| LLM / stream | `stream_integrity_test.go`, `api_resilience_*.go`, `anthropic_*.go` | [LLM layer](../architecture/llm-layer.md) |\n| Tools | `edit_file_test.go`, `find_test.go`, `read_file_pagination_test.go` | [Native tools](../architecture/native-tools.md) |\n| Tool output | `tooloutput_test.go`, `tool_output_integration_test.go`, `tooloutput_compress_test.go`, `tooloutput_history_test.go`, `compression_items_test.go`, `compression_text_test.go` | [Supporting packages](../architecture/supporting-packages.md) |\n| Skills | `skills_test.go`, `skills_search_test.go` | [Skills and slash](../architecture/skills-and-slash.md) |\n| MCP | `mcp_config_test.go`, `mcp_adapter_test.go` | [MCP integration](../architecture/mcp-integration.md) |\n| Deep research / web surfaces | `web_surfaces_test.go`, `research_store_test.go` | [Deep research](../architecture/research.md) |\n| Auth / Codex | `provider_auth_test.go`, `codex_*_test.go` | [LLM layer — ChatGPT Sub](../architecture/llm-layer.md) |\n| CI events | `cievents_test.go` | [Runtime orchestration](../architecture/runtime-orchestration.md) |\n| Cursor | `cursor_paths_test.go`, `stream_cursor_tool_test.go`, `cursor_native_display_test.go` | [Cursor integration](../architecture/cursor-integration.md) |\n| Local server | `server_runtime_test.go`, `desktop_config_test.go` | [Local server](../architecture/server.md) |\n| Updater | `updater_test.go`, `commands_update_test.go` | [Supporting packages](../architecture/supporting-packages.md) |\n\n## Runtime-specific notes\n\nWhen testing turn/cancel behavior:\n\n- User stop uses `context.WithCancelCause` and `errUserStopGeneration` ([`turnloop/loop.go`](../../internal/agent/runtime/turnloop/loop.go), [`core.go`](../../internal/agent/runtime/core.go)) — assert on `errors.Is(context.Cause(ctx), ...)` if you add cancel tests\n- Stream integrity rejection must **not** persist partial assistant content ([`stream_integrity_test.go`](../../test/stream_integrity_test.go))\n- Session mutation should go through runtime helpers / `mutateSession`, not raw races on `Session` in production code\n- Research status may be polled while its background engine is running; `JobRecord` values must be updated and returned as independent snapshots. Keep the regression covered by `TestDeepResearchRuntimeUsesInternalWebAdapters` and run it under `-race`.\n\n## Node sidecar tests\n\nTypeScript unit tests live under [`integrations/cursor/test/`](../../integrations/cursor/test/). Run:\n\n```bash\nmake cursor-proxy-test\n```\n\nGo tests cover the bridge and install paths; full Cursor SDK runs are not required in CI for most Go changes.\n\n## See also\n\n- [Cookbook](cookbook.md) — what to test when adding features\n- [Building and releases](building-and-releases.md)\n- [Runtime hub — Debug playbook](../architecture/runtime.md#debug-playbook)\n"})))()}var T;function E(){return(E=e((()=>{T=`# Upgrade verification

Audit performed on 2026-10-24 with Go 1.27.3. All runtime tests use temporary
installations, isolated \`SOLOMON_HOME\` directories and fixture release servers.
The installed application and its active daemon were not updated or restarted.
The results and test counts below are historical, not a current suite inventory
or a verification of today's checkout. For current CI, nightly and helper checks,
see [Building and releases](building-and-releases.md).

## Entry points and recovery

- **App update:** \`test/update_api_test.go\` exercises release discovery,
  download, explicit restart, duplicate actions, checksum/download failures,
  coordinator failure, retries and origin validation. \`gui/e2e/updateButton.test.mjs\`
  exercises the real React hook and button in Chromium, including progress,
  panel remounts, double clicks, retries and daemon disconnection/reconnection.
- **CLI and TUI:** command tests cover \`solomon upgrade\`, \`/upgrade\`, \`/update\`
  and \`/autoupdate\`. \`test/tui_upgrade_integration_unix_test.go\` runs actual
  fixture binaries, a daemon and a PTY. It verifies that explicit upgrade and
  startup autoupdate preserve the terminal identity and active chat.
- **Older coordinator:** the PTY fixture also simulates the older CLI-only
  replacement path. The new CLI repairs a stale desktop before starting its
  daemon. This checks protocol compatibility with that handoff, rather than
  claiming that every historical published binary was executed.
- **Split release transaction:** CLI and desktop are downloaded and checksummed
  before shutdown. Both executables and the desktop version marker participate
  in rollback. Tests cover unavailable network, invalid CLI/desktop checksum,
  missing desktop asset, cancellation, registration failure and startup failure.
  A release update also passes with an empty \`PATH\`, demonstrating that it needs
  no Go toolchain.
- **Standalone:** tests cover release asset inference, explicit layout selection,
  registered process discovery and desktop restart arguments. A saved layout
  survives modern and legacy TOML configuration round trips. Layout changes
  dispatch the common coordinator rather than replacing live files directly.
- **Source/hot install:** tests cover preparation before shutdown, Windows dev
  dependency locks, concurrent update rejection, cancellation, client restart
  and rollback. Rollback includes the standalone companion executable. Built
  desktop installation restores its previous files if registration fails.
- **Install scripts:** Unix fixtures cover older/current/forced Go toolchains,
  installation failures, checksums, cleanup, profiles and dependency setup.
  PowerShell fixtures run in a temporary portable PowerShell installation and
  check parsing, environment restoration and installer failure handling. Local
  Go detection disables automatic toolchain selection only for the probe.

## Verification and limits

The complete Go run passes 1,072 top-level tests and 347 subtests, with 12
platform-dependent tests skipped. Final focused regression runs also pass,
including built-desktop registration rollback. All 123 GUI unit tests and both
Chromium update interaction tests pass. The portable PowerShell subset passes
33 tests/subtests, skipping three tests that require Windows itself.

CLI and native desktop builds, \`go vet\`, module verification, documentation
checks, \`actionlint\`, GUI production build and the GUI unit tests pass on Linux.
Windows amd64 and macOS arm64 test executables cross-compile. The app upgrade
browser tests are also registered as \`npm run test:update\` and run on the Linux
release CI job.

The complete Go suite is run excluding only
\`TestGoTestsLiveInTopLevelTestDirectory\`: an unrelated, uncommitted test under an
internal package violates that repository layout rule. That local file is
preserved. Platform-specific tests still skip when their required
native operating system is unavailable.

Windows file locking, COM shortcuts, WebView2 and macOS LaunchServices/native
window behavior require native runner execution. Cross-compilation and portable
PowerShell do not certify those OS integrations. Likewise, OS application-menu
behavior after a live split/standalone conversion needs native validation.
The existing release CI matrix runs Go tests on Linux, Windows and macOS; it has
not been triggered remotely as part of this local audit. No claim of zero
possible failures under all networks, disk conditions or historical releases is
made. \`govulncheck\` reports no vulnerabilities with Go 1.27.3.
`})))()}var D;function O(){return(O=e((()=>{D="# Documentation publishing: GitHub Wiki and Pages\n\nThe source of truth is `docs/`. The [Wiki workflow](../../.github/workflows/wiki.yml) validates pull requests and publishes changes on `main`. Generator, test and workflow changes also trigger it. Manual dispatch supports retries.\n\nThe [Pages workflow](../../.github/workflows/pages.yml) independently builds the website and a responsive, JavaScript-free Wiki from the same source. Neither workflow waits for or calls the other; Pages does not require `WIKI_TOKEN`.\n\n## GitHub Wiki initial setup\n\n1. Enable Wiki in repository settings and create its first page through GitHub. Enabling Wiki alone does not initialize its separate Git repository.\n2. Add an Actions repository secret named `WIKI_TOKEN`. Its owner must have repository write access; a classic PAT needs `public_repo` for a public repository or `repo` for a private one. Authorize organization SSO if required.\n3. Run **Actions → Wiki → Run workflow** on `main`.\n\nThe default Actions token is not used to push to the separate wiki repository. Never put tokens in source or clone URLs. PR validation does not use the publishing secret. Missing credentials or an uninitialized wiki produce explicit errors.\n\n## GitHub Wiki mapping and ownership\n\nEvery file under `docs/` is mirrored, including assets and supporting files. Article content is preserved except for navigation links required by GitHub Wiki.\n\n- `README.md` becomes `Home.md`.\n- Other Markdown paths are joined with `--`: `user-guide/installation.md` becomes `user-guide--installation.md`. Portal indexes remain distinct.\n- Non-Markdown files retain their relative paths and bytes.\n- Relative article links become wiki links; anchors are retained. Source links outside `docs/` point to the published source commit. Remote links and fenced examples stay unchanged.\n\nThis is a one-to-one content mirror, not a byte-identical folder layout. Deletions and renames remove obsolete pages. **Wiki-only files are removed during synchronization**; edit `docs/` rather than the published mirror. Git metadata and history are preserved; publication never force-pushes.\n\n## Pages rendering and CI\n\n`scripts/build_site/` invokes the local Go renderer in `scripts/site/`. It uses Goldmark with GitHub Flavored Markdown (GFM), an existing dependency pinned in `go.mod`; no new dependencies are needed.\n\n- At every directory level, `README.md` becomes `index.html`; other `.md` files become `.html`, preserving directories under `/wiki/`.\n- All non-Markdown assets and supporting files are copied with their relative paths and bytes unchanged.\n- Relative article and asset links are rewritten for the generated layout, preserving queries and anchors. Links outside `docs/` point to GitHub source at the supplied commit revision. Remote links and fenced examples remain unchanged.\n- Mermaid fences remain readable code only: no diagram JavaScript is loaded. Navigation and article layouts are responsive and work without JavaScript.\n\nPages validates pushes to `main` and pull requests touching `docs/**`, `site/**`, `scripts/build_site/**`, `scripts/site/**`, `test/site_test.go`, `go.mod`, `go.sum`, or its workflow; manual dispatch is also available. The build job has read-only repository permissions, uses checkout with `persist-credentials: false`, and needs no publishing secrets. Only the separate deploy job on `main` receives `pages: write` and `id-token: write`.\n\nCI uses `actions/setup-go` with `go-version-file: go.mod` and explicitly runs `go mod download github.com/yuin/goldmark golang.org/x/net` before testing or building, so a cold module cache works. This provisions the existing pinned renderer and test parser dependencies. The Go builder forces `GOPROXY=off GOTOOLCHAIN=local GOSUMDB=off` and invokes Go with `-mod=readonly`, preventing autonomous module or toolchain downloads during rendering.\n\n## Local checks\n\n```bash\ngo test -mod=readonly ./test/wiki_test.go\ngo run -mod=readonly ./scripts/wiki --output /tmp/solomon-wiki-preview --repository SAPPHIR3-ROS3/Solomon --revision main\ngo mod download github.com/yuin/goldmark golang.org/x/net\nGOPROXY=off GOTOOLCHAIN=local GOSUMDB=off go test -mod=readonly ./test/site_test.go\nGOPROXY=off GOTOOLCHAIN=local GOSUMDB=off go run -mod=readonly ./scripts/build_site --output /tmp/solomon-pages-preview\nmake check-docs\n```\n\nThe output directory is disposable. The GitHub Wiki generator removes existing files except `.git`; the Pages builder overwrites site files and replaces its `wiki/` subtree, but does not clear unrelated files at the output root. Never choose an unrelated directory. The generators reject overlapping source/output directories and colliding page names before their cleanup. The GitHub Wiki generator uses only the Go standard library; Pages additionally requires a compatible local Go toolchain and the pinned Goldmark dependency already cached. Pages regenerates its disposable `wiki/` output, removing stale pages and assets.\n\n## See also\n\n- [Contributing](contributing.md)\n- [Documentation index](../README.md)\n"})))()}export{a as C,t as D,i as E,n as O,c as S,r as T,d as _,w as a,u as b,x as c,v as d,_ as f,p as g,m as h,T as i,b as l,h as m,D as n,C as o,g as p,E as r,S as s,O as t,y as u,f as v,o as w,s as x,l as y};