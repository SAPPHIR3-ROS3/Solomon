# Usage permissions and execution backends

The daemon applies Usage before executing a tool, including deferred SDK calls inside `orchestrate`. Files and Web remain separate policies. Changing protected defaults, maximums or the selected backend requires the installed administrator helper. The resulting preferences are also saved in `config.toml` under `agent_permissions`. Effective authorization comes from the protected revisioned state, rather than trusting editable preferences.

| Usage | File modifications | Shell commands | Host execution |
| --- | --- | --- | --- |
| Read only | Blocked | Blocked | Blocked |
| Ask first | Approval for each action | Approval, sandbox only | Blocked |
| Ask for execution | Allowed within Files | Allowed in the sandbox | Approval for the exact command |
| Full access | Allowed within Files | Uses the execution target permitted by Web | No additional Usage approval |

Unknown external tools are treated as potentially mutating. Read-only inspection tools remain available. Skill installation is a host operation and requires host authorization outside Full access. User-issued slash commands are distinct from agent tool execution.

## Shell and orchestration

The shell JSON schema accepts an optional boolean `trueshell`, defaulting to false. The SDK exposes it as an optional final argument, for example `sdk.Shell(command, intent, true)`. The timeout and structured-result variants accept the same argument.

On Unix, model shell commands use Bash from `/bin/bash` or `/usr/bin/bash`, with `/bin/sh` as a fallback. This applies to both sandboxed commands and explicit host execution. The model prompt reports the selected shell. Commands entered directly in the terminal interface continue using the user's shell.

Approvals contain the exact tool name, arguments, execution target and parent `orchestrate` call ID. Approval of one command does not approve later commands from the script. Decisions are single use, bound to the chat, canceled with the originating request and checked against the current protected maximum before execution.

Native file tools continue checking Files boundaries. On Windows, restrictive managed Web permissions keep ordinary shell commands in the selected sandbox even with Full access. Explicit host execution under those Web permissions requires the `SolomonWFP` service and is refused without it, because an unrestricted process can ignore proxy settings. When allowed, explicit host execution leaves the filesystem sandbox and uses the host account's permissions. Protected-configuration argument checks and managed Web handling remain active.

Git identity is resolved on the host. Before a sandboxed command starts, the daemon reads `user.name` and `user.email` for the command's directory (repository, then global configuration) and passes them as `GIT_AUTHOR_*` and `GIT_COMMITTER_*`, because the sandbox does not expose the user's global Git configuration. Sandboxed and host commands also receive `user.useConfigOnly=true` through `GIT_CONFIG_*`, appended after any proxy settings, so Git fails instead of deriving a name from the operating-system account.

Use `sdk.HTTPRequest` for local and remote HTTP APIs. It applies the same Web approvals as browser tools and returns the endpoint's status and body even for HTTP errors. Windows AppContainer also makes `solomon web-request` available for shell scripts. Local privileged services such as the Docker engine pipe remain outside the AppContainer boundary.

## Backends

- Internal uses Bubblewrap on Linux, Seatbelt on macOS and an AppContainer token plus a kill-on-close Job Object on Windows.
- Docker and Podman use the same OCI command construction, a read-only container root, scoped writable mounts, separate process and network namespaces, dropped capabilities and no privilege escalation. Linux runtime directories are mounted read only so host development commands remain available.
- The current OCI implementation targets a local Linux engine and a locally generated empty `solomon-sandbox:local` image. It imports the empty filesystem through the selected engine and never pulls a third-party image. Host runtime mounts provide the executables and libraries. Native host binaries and the Unix Web gateway are mounted into the container. Non-Linux OCI hosts still require a packaged Linux gateway and filesystem mapping before they can provide equivalent execution.
- An unavailable backend produces an error. There is no automatic switch to host execution or another backend.

Every sandboxed command receives the files attached to the chat, images and documents alike, at their absolute paths, at any Files level including `none`. They are mounted one by one, so the rest of Solomon's private state stays hidden. Subagents inherit the attachments of their parent chat. The account's home directory, and with it user configuration such as Git, GitHub CLI and SSH settings, is exposed only when Files is `user` or `system`. Only then does `HOME` (`USERPROFILE` on Windows) point to it; at `none` and `workspace` it is an empty temporary directory. Native file tools apply the same boundary. When a path is refused, the error names the current Files level and suggests attaching the file or raising Files.

Linux sandboxes expose the selected Files roots and individually approved attachments. Solomon's private state is masked; attachments are mounted individually without revealing neighboring private files. Runtime files under standard system directories are readable, and temporary files use isolated storage. Direct IP networking is disabled; `solomon web-request` uses the daemon gateway and its existing Web approvals.

On Linux, GitHub CLI can read its home configuration with Files set to User or System. This file access, including attachment of `hosts.yml`, does not expose the host's system keyring. If the credential lives in the keyring, `gh` can see the account but receive HTTP 401 in the sandbox. Keep the complete output and exit status of `gh auth status`. A token-invalid summary can also accompany a DNS, proxy or Web permission error. To use an existing host keyring credential, request `trueshell=true` with Usage set to Ask for execution and approve the host command and any Web request to `api.github.com`.

Windows AppContainer preparation grants its unique SID scoped filesystem access, denies private state, launches suspended, assigns the child to its Job Object and resumes it. Token creation uses the system-exported `CreateAppContainerToken` API to initialize the AppContainer object namespace; this export is undocumented and backend availability is checked before use. SSH service desktops receive temporary permissions for the unique sandbox SID, without changing the active interactive window station. Cleanup terminates the job and revokes temporary SID entries. The Windows native path was exercised on Beast, including a medium-integrity token with administrator membership disabled. PowerShell `-Command` starts in a `Solomon:` filesystem drive rooted at the allowed working directory, avoiding enumeration of denied ancestor directories. Exact attachment reads are supported; commands such as `cmd.exe type` that enumerate a private parent directory can still fail. The native macOS implementation was exercised in a Sonoma recovery VM on an AMD host, both as root and under UID 501, then verified again under UID 501 on the fully installed Sonoma 14.8.9 desktop (23J631).

The native Linux, macOS and Windows backends expose the daemon's authenticated SOCKS5 proxy on a per-command Unix socket. Linux-hosted Docker and Podman use the same proxy. HTTP and HTTPS clients with Unix socket proxy support, including compatible builds of curl and Git, use it through the command environment. The daemon checks each HTTP request against the chat's Web policy and uses a temporary CA for client-side TLS. Requests needing approval appear in the same Web access card as requests made by Solomon's Web tools. Other clients can use `solomon web-request` for HTTP requests. On Windows, the proxy socket is on the command's starting drive because Windows resolves its URL path relative to the client's current drive.

### Non-HTTP protocols

Every managed command, sandboxed or host, also receives a SOCKS5 tunnel in `ALL_PROXY` and `SOLOMON_SOCKS5_PROXY`. It supports `CONNECT` for TCP and `UDP ASSOCIATE` for UDP. Each new destination is checked as `tcp://host:port` or `udp://host:port` against the chat's Web policy and the blocked domains. Name resolution happens on the host, so tailnet and LAN names work. Inside a Linux network namespace or a Windows AppContainer, `web-proxy-child` exposes the tunnel on loopback and relays it to a per-command Unix socket, with UDP datagrams framed over the stream. On macOS and for Windows host commands the tunnel listens on loopback; Seatbelt allows only its ports.

Solomon puts `ssh`, `scp` and `sftp` wrappers first in `PATH` and sets `RSYNC_RSH` and `GIT_SSH_COMMAND`. The wrappers add `ProxyCommand=solomon web-connect %h %p`, so SSH uses the tunnel. When system SSH files are not owned by root inside a user namespace, they load only the user configuration. Linux host commands keep the real user ID, and `CAP_NET_ADMIN` is ambient only while the namespace loopback is brought up.

Tools that cannot use a proxy, such as `ping`, `dig`, `nc`, `psql` or `Test-NetConnection`, require a `direct://tool/target` approval. An approved command runs without network isolation: Bubblewrap shares the host network, Seatbelt allows network access, the AppContainer receives the Internet and private network capabilities, OCI uses the bridge network and Windows host commands skip the filter. An `open` Web policy approves them automatically.

The `SolomonWFP` service, installed with the Agent Permissions helper (or by running the installed `solomonh wfp-install` as administrator), enforces Windows host commands. Solomon starts each command with a restricted token that adds a unique `S-1-9-…` restricting SID, inherited by child processes. In its own sublayer the service adds a low-weight block for non-loopback traffic on the IPv4 and IPv6 connect and accept layers. A high-weight permit applies to every token except the active command SIDs, so other processes are unaffected. The filters belong to a dynamic WFP session and disappear when the service stops. The client pipe admits authenticated local users only, and Solomon refuses a pipe that is not served by the running service.

When a Windows Files scope includes Solomon's own state directory, AppContainer setup protects that directory from inherited ACL changes. Solomon initializes a persistent deny entry for its AppContainers there. Routine commands reuse the exclusion and continue to use a unique SID for temporary filesystem grants. The remaining authorized directories still use NTFS ACL inheritance. Shell diagnostics report slow preparation and cleanup separately from the child process runtime.

Windows AppContainer shell calls start with workspace access when permitted by Files. For additional access, declare existing files or directories with `filePaths` or `sdk.ShellWithPaths(command, intent, paths)`. Solomon resolves each path, checks the Files policy and grants approved paths for the command without a separate approval. For a new file, declare its existing parent directory. Protected paths remain excluded. Declaring a large directory can still incur ACL propagation. Usage and Web approvals remain separate.

An `orchestrate` invocation prepares one Windows AppContainer and one workspace grant for its shell calls. Each call still has its own process job, timeout, temporary directory, Web gateway and additional file grants. Solomon releases the workspace grant when the orchestration ends.

## Surfaces and persistence

Access → Permissions contains Files, Web and Usage default/maximum controls. The backend selector belongs to Usage and lists available runtimes. The composer stores per-chat Usage choices in the daemon database, bounded by the protected maximum. Rate-limit resumption retains the interrupted Usage choice and applies a subsequently lowered chat limit.

The terminal command is `/agent-permissions`:

```text
files default|maximum [none|workspace|user|system]
web default|maximum [none|ask|ask-new-links|open]
web approved list
web approved search <text>
web approved revoke <link-or-section>
usage default|maximum [read-only|ask|ask-execution|full]
usage backend [internal|docker|podman]
```

Without a value, a command reports its current setting. Protected changes use the same system elevation path as Desktop. The daemon approval API is shared by the GUI and Mission terminal, and the interactive REPL also supports exact-action confirmation. No remote execution-environment selector is introduced.

## Verification

The `test/usage_*_test.go` and Windows-only `test/windows/` suites cover policy ordering, protected revision chaining, per-chat persistence, schema upgrades, cancellation, single-use approvals, SDK orchestration, Files scopes, attachments and Web gateway behavior. Linux integration exercises real Bubblewrap and Docker when available. Podman runtime tests skip when it is absent. GUI browser tests cover Usage approval and the default/maximum/backend controls.

Validation of this checkout passed the complete root Go suite, focused Usage race tests, `go vet`, the GUI production build, all 308 GUI tests, four browser permission tests, TUI library tests and the Mission daemon/approval client tests. Real Linux runs covered Bubblewrap and Docker, all four Files scopes, explicit environment forwarding, attachments, direct-network rejection, broker approvals and container removal after timeout. Windows native tests ran on Beast and covered cmd.exe workspace writes, Windows PowerShell and PowerShell 7 writes in paths containing spaces and apostrophes, Files none, exact attachment reads without access to neighboring files, external-file denial, direct-network denial, Web approval and child-process termination. They also ran under a restricted medium-integrity token. Native macOS tests passed in the Sonoma recovery VM under root and UID 501, covering all four Files scopes, private-state masking across symlinks, attachments, direct-network denial, Web approval, external-signal denial and process-group cancellation. The `test/darwin/` suite preserves these checks. The same suite and CLI startup also passed on the fully installed Sonoma 14.8.9 desktop. Apple Silicon runtime validation remains outstanding.

The legacy Mission presentation suite is not green: it still expects removed prototype executables such as `paper` and historical layouts. Those failures are separate from the passing daemon/approval client tests. Podman was not installed on the test machine. Non-Linux OCI execution remains unfinished as described above; a packaged gateway and platform runtime tests are required before claiming equivalent support. macOS cancellation terminates the command process group and bounds output-pipe waiting; descendants that deliberately create independent sessions require additional lifecycle handling.
