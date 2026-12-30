# Local server

The `solomon server` process is a user-scoped, detached local service. It can be started manually or on demand by terminal, desktop and ACP clients; it is not tied to a workspace, a shell, or the current working directory.

## Responsibilities

- Serve the local web surface.
- Provide a localhost API boundary for the GUI and machine interactions.
- Own the GUI-facing project, chat, image and streaming endpoints.
- Supervise child processes required by the active mode, including daemon-owned
  PTY sessions.

In addition to `GET /health`, the server exposes the project, chat, customization,
model and terminal APIs below. A chat run constructs the same
`internal/agent/runtime.Runtime` used by `solomon exec --json`, which also runs in the daemon; the GUI receives
its machine events over an SSE stream and reads the persisted session for the
final snapshot. The run belongs to the daemon, not to an individual HTTP
connection: a browser reload only closes its SSE subscription, and a later
`/events` subscription replays the buffered events. Only the explicit stop
endpoint or daemon shutdown cancels the run. Distinct chats can run concurrently
across projects.

## GUI chat API

| Route | Purpose |
|---|---|
| `GET /__solomon/projects` | List registered projects, chat summaries and project stats. |
| `POST /__solomon/projects` | Register a local folder as a project. |
| `POST /__solomon/projects/<project>/chats` | Create an empty persisted chat. |
| `GET /__solomon/projects/<project>/chats/<chat>` | Open a persisted chat and map its transcript for the GUI. The payload carries a `version`; with `?known=<version>` an unchanged chat answers `204` without a body. |
| `POST /__solomon/projects/<project>/chats/<chat>/messages` | Run a prompt and stream runtime events as SSE. |
| `GET /__solomon/projects/<project>/chats/<chat>/events?starting_after=N` | Attach to an active run and replay events after sequence `N`; returns the persisted snapshot when no run is active. |
| `DELETE /__solomon/projects/<project>/chats/<chat>/messages/<message>` | Delete a user turn and its following assistant/tool records. |
| `POST /__solomon/projects/<project>/chats/<chat>/stop` | Interrupt the active chat run. |
| `POST /__solomon/projects/<project>/chats/<chat>/posted-messages` | Hand a message to the active run while a background script is running, see [Background runs](background-runs.md#messages-while-a-script-runs). |
| `PUT /__solomon/projects/<project>/chats/<chat>/posted-messages/<request>` | End the active run after its current tool call, so that this queued message can start the next turn. |
| `DELETE /__solomon/projects/<project>/chats/<chat>/posted-messages/<request>` | Take back a message that was not delivered yet, or its request to end the run. |
| `GET /__solomon/projects/<project>/chats/<chat>/suggestion` | Wait for the predicted next message of an idle chat. The text is empty when there is none. |
| `GET /__solomon/projects/<project>/chats/<chat>/history` | Load earlier messages, including pre-compaction history. |
| `PATCH /__solomon/projects/<project>/chats/<chat>/permissions` | Save per-chat Files, Web and Usage choices within the protected maximums. |
| `POST /__solomon/projects/<project>/{chat-pins,chat-completion}` | Change pinned or completed chats; project listings return their saved state. |
| `GET /__solomon/projects/<project>/chats/<chat>/images/<seq>` | Serve a validated persisted chat image. |
| `GET/POST /__solomon/projects/<project>/subchats/<subchat>` | Read or control a persisted subagent chat. |
| `GET /__solomon/projects/<project>/files?path=...` | List one directory level inside a registered project. |
| `GET /__solomon/projects/<project>/{branches,history,status,worktrees}` | Read project Git state. |
| `POST /__solomon/projects/<project>/checkout` | Checkout an existing project branch. |
| `GET /__solomon/projects/<project>/research` | List persisted research jobs. |
| `GET /__solomon/projects/<project>/research/<id>/report` | Return the persisted HTML report for a research job. |
| `GET /__solomon/home-directories?path=...` | List one directory level under the user home. |
| `GET /__solomon/filesystem-directories?path=...` | Browse the local filesystem for the new-project folder picker. |
| `GET /__solomon/widget-frame` | Return the empty page, closed to the network, that receives an HTML widget. |
| `GET /__solomon/licenses` | Return the embedded license catalog of the direct dependencies. |
| `GET /__solomon/notifications?before=<cursor>` | Return up to 50 notifications, newest first, as `{entries, weekCount, next}`. `weekCount` covers the last seven days; `next` is the cursor of the older page, empty at the end. |

Customization, model and terminal routes are also daemon-owned:

| Route | Purpose |
|---|---|
| `/__solomon/rules`, `/__solomon/skills`, `/__solomon/mcps`, `/__solomon/subagents` | Read global customization catalogs. |
| `/__solomon/rules/*`, `/__solomon/subagents/*`, `/__solomon/roles-table`, `/__solomon/promptTemplate*` | Mutate customization and prompt-template state. |
| `GET /__solomon/models` | Read configured providers, models and visibility. |
| `PUT /__solomon/current-model`, `PUT /__solomon/model-visibility`, `POST /__solomon/connect-provider` | Change model/provider configuration. |
| `GET /__solomon/terminal?path=...` (WebSocket upgrade) | Attach to a daemon-owned shell PTY with replay and resize. Add `mode=tui` for the Solomon REPL. |
| `POST /__solomon/language-query` | Query a language server for a Solomon process outside the daemon. Served only to local processes of the same user; see [Language server](native-tools.md#language-server). |
| `POST /__solomon/language?project=<id>` | Run one `languageServer` operation (definition, references, rename and the others) for the GUI editor or a terminal client; see [Editor and terminal access](native-tools.md#editor-and-terminal-access). |
| `GET /__solomon/console` (WebSocket upgrade) | Run `exec`, `add` or `remove` for a terminal client: events, output and questions go to the terminal, answers and Ctrl+C come back. Served only to local processes of the same user. |
| `GET /__solomon/acp` (WebSocket upgrade) | ACP server (`internal/server/editor`) behind `solomon acp`. Served only to local processes of the same user. |
| `GET/POST /__solomon/update`, `GET/POST /__solomon/helper-update` | Update state and actions for the GUI, `solomon upgrade` and the terminal interface. Only the daemon looks for releases. |
| `GET /__solomon/pprof/<kind>` | Capture a pprof profile. Served only to the local host; see [Profiling](../development/profiling.md). |
| `GET/PATCH /__solomon/background` | Read or change the daemon-owned keep-awake setting. |

The browser and Wails GUI use these same daemon routes. The daemon owns every
`/__solomon/*` path and answers unknown ones with 404; a standalone Vite server
only proxies them to the running daemon. The Wails bridge exposes a private loopback gateway that forwards API requests,
SSE streams and WebSockets to the current daemon. The gateway follows daemon
state after a restart and adapts native `wails://wails` origins for older daemons.
Closing the desktop window closes this gateway, while daemon-owned work continues.
When the daemon is unreachable the gateway runs the same start as desktop launch
(45 seconds, longer than the CLI's 30-second readiness wait), shares one attempt
between concurrent requests and retries body-less requests once. Its own error
responses keep the CORS headers, so the WebView shows the cause instead of a
generic network failure. Turning the daemon off in Settings disables this restart.

## Lifecycle

| Command | Behavior |
|---|---|
| `solomon server start` | Reuse the running daemon, or start it in the saved frontend mode (normal by default). |
| `solomon server start dev <gui-directory>` | Start or switch to development mode. Reuse existing GUI sources, or initialize a base inside an empty/new chosen folder. |
| `solomon server customize [gui-directory]` | Prepare GUI sources and dependencies, then switch the running daemon to hot reload without interrupting chats or terminals. Omit the directory to export sources from the installed binary. |
| `solomon server start normal` | Start with the bundled frontend, or restore it on the running daemon without a restart. |
| `solomon server status` | Print the PID, local and network URLs, mode, version, Vite status, development GUI source directory when in dev/HMR mode, and start time. |
| `solomon server stop` | Discover and verify the daemon, POST `/_solomon/stop`, then wait up to 20 seconds for shutdown. An unresponsive daemon is reported as stopped; a shutdown timeout is an error, not an automatic force-stop. |
| `solomon server restart` | Preserve the prior mode and development directory, then restart. |
| `solomon server rebuild [directory] [--now] [--follow]` | Ask the daemon to run `make hot-install` from a source checkout in a detached coordinator, so it can be started from a Solomon terminal. `status`, `logs [interactive]` and `history [count]` report progress and past rebuilds. See [Rebuild from inside Solomon](../development/building-and-releases.md#rebuild-from-inside-solomon). |
| `solomon server logs` | Print the recent server log. |
| `solomon server logs interactive` | Continue streaming the server log until interrupted. |
| `solomon vault status\|lock\|unlock\|delete <key>\|password [--remove]\|export <file>\|import <file>` | Manage the solomonh secrets vault through `/__solomon/vault` routes; see [Vault](vault.md#management). |
| `solomon support [--note <text> \| --request-stdin] [--print]` | Send a diagnostic report without the daemon: the note as written, redacted logs from the log database (errors and warnings first, repeats collapsed), recent GUI error notifications, daemon state, health probes of the recorded and configured ports, and the `server.log` tail. `--request-stdin` reads `{"note", "clientErrors"}` JSON. `--print` shows the payload without sending it. The GUI "Send report" button runs this process through the desktop bridge, or through the daemon in a browser. See [Report delivery](#report-delivery). |
| `solomon debug profile [options]` | Capture CPU, block, mutex, heap, allocation and goroutine profiles of the running daemon; see [Profiling](../development/profiling.md). |

`make install`, `make hot-install` and `make desktop-install` prepare the CLI, frontend and native client in the caller's terminal before the coordinated runtime handoff, which runs detached and streams its output back so it survives being started from a Solomon terminal. Deployment stops the daemon and clients, replaces the installation, then restarts the prior mode and reopens clients; preparation failures leave the existing runtime running.

Settings > Advanced > Restart services asks for system authorization like Agent Permissions changes. It runs the installed `solomonh services restart`, which restarts the service of the helper: `SolomonWFP` on Windows, `solomonh.service` on Linux, `org.solomon.solomonh` on macOS. The desktop then stops the daemon, force-stops it when it still holds its lock (a hung daemon fails health checks, so `server stop` alone sees it as stopped), and starts it again.

While an update of Solomon is offered, its download and installation (`/__solomon/update`) include an outdated helper: `helper` names it and the `installing` phase waits for the system authorization. `GET /__solomon/helper-update` reports the installed and newest signed `solomonh` revision (`phase`, `tag`, `current_revision`, `latest_revision`, `downloaded`, `total`, `automatic`, `auto_install`, `error`) and checks again every 30 minutes. `POST` with `{"action": "download"}` or `{"action": "install"}` downloads and verifies the revision, then installs it through system elevation (pkexec, the macOS authorization dialog or UAC). With `helper_update = "automatic"` the download starts by itself and the GUI requests the install once per revision (`"automatic": true`).

The daemon also updates on its own, with or without a GUI open. With `autoupdate` it checks every 30 minutes and downloads; with `autoupgrade` it installs once no chat run, console/ACP work or terminal session is active. The tag is recorded in `run/auto-upgrade-attempt` first, so a failing release is not retried in a loop. Selecting the nightly channel downloads and installs the newest nightly the same way. Development builds only get the offer.

`GET /__solomon/rebuild` returns the latest source rebuild (`id`, `phase`, `root`, `commit`, `branch`, `from_version`, `version`, `error`, `log`, `log_tail`) and the ten most recent in `history`; `POST /__solomon/rebuild` with `{"directory", "wait_idle", "trigger"}` starts one. The daemon launches the coordinator in its own session because terminal sessions are killed with their process group when the daemon stops. `GET /health` reports `active_runs`, the number of daemon chat runs in progress, which the rebuild waits on before stopping the daemon.

Discovery verifies the saved PID, start time and Solomon home against `/health`. If runtime state is missing or stale, it probes the configured loopback port and restores `state.json` only for a matching daemon. `solomon server status` reports `stopped` if neither check succeeds. A new daemon refuses to start while another process holds that home's daemon lock; recorded Vite children are reclaimed only when their process identity still matches.

### Report delivery

A damaged configuration, database or log file never stops a report: the unreadable part is replaced by a note. [`internal/support/delivery/`](../../internal/support/delivery/) saves the anonymized report in `reports/` of the Solomon home (or in the user cache folder if the home is not writable) before sending it, and deletes it once the service accepts it. A failed attempt is followed by a network repair and one more attempt. A report that still cannot be sent stays saved, and the daemon tries again at startup and every five minutes; the next successful `solomon support` sends it too. At most 20 reports are kept, for 30 days.

If the `solomon` executable cannot run, for example because an update replaced it, the daemon and the desktop app send the report themselves. If the daemon does not answer, the browser sends the errors it has shown directly to the report service, and if that fails keeps them in its local storage until the daemon answers again. When the interface restrictions in `network.json` cannot be read, only reports are sent without them. A configured proxy, a hosts file entry or a blocked name is never bypassed.

## Networking and health

The server listens on the TCP port in `server_port` in `~/.solomon/config.toml`. An explicit `SOLOMON_SERVER_PORT` environment value takes precedence and is persisted back to that field; `.env` is loaded by both `server start` and `server run`. A missing value starts at the deterministic default `64000`. If binding fails because the port is occupied or denied, the server tries successive ports through `65535`; it records the actual port in runtime state, not as the configured port. It never requests an ephemeral port. It listens on all IPv4 interfaces by default; `SOLOMON_SERVER_HOST` (an IPv4 address such as `127.0.0.1`) restricts it to one address. The `test` package sets it to `127.0.0.1`, because a wildcard listener in a freshly built test executable makes Windows Firewall ask for administrator approval on every run. `solomon server start` and `solomon server status` print the loopback URLs plus discovered non-loopback IPv4 addresses (excluding container bridges, link-local and multicast addresses), and available Tailscale MagicDNS URLs. Addresses in the local network, or on another active IPv4 interface, are labelled `local`; Tailscale addresses in `100.64.0.0/10` are labelled `tailscale`. The same list is stored in `state.json` and returned by `GET /health`.

The server has no user-login authentication layer. Requests are checked against
the enabled network interfaces and approved device IPs; loopback-to-loopback
requests are allowed, except those of [virtual machines and containers](#connections-from-virtual-machines-and-containers). Use these controls, the host firewall and Tailscale ACLs
to limit access to trusted clients. Writes and terminal upgrades reject unrelated and `null` origins ([`request_guard.go`](../../internal/server/request_guard.go)).
Every request must also name a known host, which stops DNS rebinding: an IP address, a name without dots, the machine
hostname, `*.localhost`, `*.ts.net`, or a name allowed with `solomon access host <name> on` (`allowed_hosts` in
`~/.solomon/network.json`). These checks limit what other web pages can do,
but this is not a substitute for authentication on an untrusted network.

### Connections from virtual machines and containers

The user-mode network of QEMU, VirtualBox NAT, slirp4netns, pasta and Docker Desktop forward the connections of a guest from a process of the host, so they arrive from loopback like those of a program of the user. A guest could otherwise approve its own requests or open a terminal on the host. [`internal/server/guest/`](../../internal/server/guest/) looks up the process on the client end of each local connection and refuses, with status 403, the programs that carry guest traffic. The answer is kept for the life of the connection. The lookup runs only while one of these programs is running; if it then cannot identify the client, the connection is refused.

On Linux a container can also use the network of the host (`--network host`, `network_mode: host`, `docker build --network host`), and then connects to loopback itself. The daemon asks the kernel for the cgroup that opened the connection, which is visible also for processes of other users, and refuses the cgroups of containers other than the one the daemon runs in. This needs cgroup v2. On macOS and Windows these containers run in the virtual machine of Docker Desktop, which the first check covers.

A guest can also go through a proxy of this computer. When `X-Forwarded-For` names an address of this computer, as Tailscale Serve does, the daemon applies the same checks to the programs connected from that address to this computer. The loopback gateway of the desktop app refuses guests itself.

These checks recognize programs and cgroups by name and cover only connections to the daemon. They do not recognize a container started without its own cgroup (`podman --cgroups=disabled`), and do not contain one that controls the host in other ways, such as `--privileged` or a mounted Docker socket. A guest can still reach other services of the host, including a proxy that forwards to the daemon without naming its client: restrict such a proxy to trusted clients.

For HTTPS access through a reverse proxy or Tailscale Serve, see [Phone and remote access](../user-guide/phone-and-remote-access.md). A proxy must be allowed as a device with `solomon access <interface> <ip> on`. Docker bridge interfaces are hidden from the network policy, so a containerized proxy should reach the daemon through an address on an enabled interface.

`GET /health` returns JSON with `ok`, server PID/version/mode/URLs, the discovered `addresses` list, start time, Go runtime details, Vite status, Vite process-group leader PID and development directory when present, plus the existing API, GUI and worker readiness fields. It is the readiness check used by the CLI. In `dev` mode the daemon answers before Vite does: `gui` is `starting` until then, page requests wait for Vite, and `solomon server start dev` returns once the frontend is available.

## Production frontend

`make gui-build` stages the Vite output for embedding in the CLI and native
desktop client. In normal mode the server serves those assets and the React
entry point for client-side routes. `/settings` opens the settings page.
Chat, models, and docs stay on that page. Missing static assets return 404. Health
reports API and workers as `ready`, and GUI as `ready` when a compiled bundle
or development frontend is available.

## Development frontend

When asked to personalize Solomon's interface in chat, the agent uses the native
`customizeUI` tool with `action=dev`. It exports the installed version's frontend,
shared welcome logo and documentation under `SOLOMON_HOME/customization`, installs
dependencies with `npm ci --include=dev` (or `npm install --include=dev` when no
lockfile exists), and starts Vite before replacing the frontend handler. Node.js
and npm must be installed; a preparation failure leaves the working interface
and saved startup preferences intact. Existing customization files are reused
without overwriting them. The tool returns the source directory for subsequent
file edits and HMR.

`GET /__solomon/development` reports the live frontend. `POST` accepts
`{"mode":"dev","directory":"optional GUI path"}` or `{"mode":"normal"}`.
Advanced settings provide a folder browser and a **Use folder** action. An empty
or new selected folder receives a complete base from the installed interface,
with `gui/`, shared logo inputs and documentation inside that folder. Existing
GUI projects are reused; unrelated nonempty folders are rejected without writes.
`POST {"mode":"prepare","directory":"chosen folder"}` prepares this base and
returns its GUI directory without changing the active frontend. Enabling the
dev switch prepares dependencies and activates that directory immediately.
Transitions are serialized and preserve the daemon PID, URL, active chat runs,
and PTYs. The client lifecycle watcher reloads the frontend when the active GUI
changes; chats reconnect to the existing run. Successful transitions save the
mode and source directory for future startups. `customizeUI(action=normal)`
restores the bundled frontend and retains the editable source files. Agents
must not stop or restart their own daemon to personalize its frontend.

Explicit `server start dev <directory>` and `server start normal` also switch
the frontend of an already-running daemon. Plain `server start` keeps reusing
the active daemon.

In `dev` mode the server uses the configured Solomon port, then starts the local Vite entrypoint through Node in the supplied GUI directory. If the local dependency is unavailable, it falls back to `npm run dev -- --host 127.0.0.1 --port <free-port>` while dependencies are being prepared. The Vite process stays private on its own random loopback port; the Solomon server reverse-proxies it at the stable URL advertised in runtime state, including WebSocket traffic required by hot reload. `SOLOMON_VITE_MANAGED` tells this Vite not to forward `/__solomon` back to the daemon, as a standalone dev server does, because the daemon could not tell who makes those requests. The Vite process-group leader PID is persisted so a later lifecycle command can reclaim the complete frontend tree after an interrupted or forced shutdown.

Vite only answers requests whose `Host` header it knows. When the daemon starts Vite it sets `SOLOMON_VITE_ALLOWED_HOSTS` to the machine hostname and, when Tailscale MagicDNS is active, the machine's MagicDNS name. `gui/vite.config.ts` adds the hostnames listed in the git-ignored `gui/allowed-hosts.local`, so machine-specific names never enter the repository. It also sets `SOLOMON_GUI_STRICT_MODE=off`, because React StrictMode renders every component twice; start the daemon with `SOLOMON_GUI_STRICT_MODE=on` to get its checks back. The Vite client is patched so that a hot-reload connection lost while the page was hidden (for example a phone app sent to the background) keeps the page instead of reloading it. Every remaining reload records its cause for the `GUI page load` diagnostic.

The desktop development launcher reads the running server state, verifies its health endpoint, and passes its current local URL to Wails. Both a browser and the desktop WebView therefore consume the same GUI project, the same Vite process and the same daemon APIs even if the server port changes. When the server exits it terminates the complete Vite process group, avoiding an orphaned frontend process.

The terminal panel deliberately closes only its WebSocket subscription when a
tab becomes hidden or the GUI reloads. The daemon keeps the shell or TUI process
alive, retains a bounded output buffer, and accepts a later connection with the
session id and `after` cursor. A daemon restart invalidates those in-memory
sessions; the client then starts a fresh session instead of retrying a dead id.

## Runtime files

| Path | Content |
|---|---|
| `~/.solomon/run/server/state.json` | Runtime state used by lifecycle commands and readiness checks, including the dev-mode Vite process-group leader PID. |
| `~/.solomon/logs/server/server.log` | Detached server stdout and stderr. |

## Code map and tests

- [`cmd/solomon/server/`](../../cmd/solomon/server/) owns command parsing, detaching, logs, and lifecycle requests (including daemon discovery before `stop`).
- [`internal/server/service.go`](../../internal/server/service.go) coordinates listening, state, health, frontend startup and shutdown; [`vite_supervisor.go`](../../internal/server/vite_supervisor.go) owns Vite process supervision.
- [`internal/server/chat_api.go`](../../internal/server/chat_api.go) owns daemon chat runs; [`events.go`](../../internal/server/events.go) handles SSE replay and [`chat_snapshot.go`](../../internal/server/chat_snapshot.go) serves versioned persisted snapshots.
- [`internal/server/project_api.go`](../../internal/server/project_api.go), [`customization/api.go`](../../internal/server/customization/api.go) and [`model_api.go`](../../internal/server/model_api.go) own the non-chat GUI surfaces.
- [`internal/server/terminal/manager.go`](../../internal/server/terminal/manager.go) and [`terminal/api.go`](../../internal/server/terminal/api.go) own PTY sessions, output replay, resize and WebSocket attachment.
- [`internal/server/process_windows.go`](../../internal/server/process_windows.go) / [`process_unix.go`](../../internal/server/process_unix.go) own child-process teardown and server/Vite force-stop cleanup.
- [`scripts/desktop_dev.go`](../../scripts/desktop_dev.go) reads the server state and starts Wails with its current local server URL.
- [`test/server_runtime_test.go`](../../test/server_runtime_test.go) starts real local server processes with a fake Vite command to verify health, proxying, stop, and child cleanup.

## See also

- [Startup and CLI](startup-and-cli.md)
- [Usage and commands](../user-guide/usage-and-commands.md#local-server)
- [Data layout](../user-guide/data-layout.md#local-server-runtime)
