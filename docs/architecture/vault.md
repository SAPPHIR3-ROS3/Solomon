# Vault

Status: implemented on Windows, Linux and macOS: vault, daemon launch through `solomonh`, secrets moved out of `config.toml` and `mcp.json`. The persistent proxy CA exists only on Windows, the only system that needs it. Every helper release is tried on the three systems before publication (`scripts/release/helper/smoke`).

## Phase 1 implementation notes

- The vault runs inside the existing `SolomonWFP` service process on `\\.\pipe\solomon-vault`; no second service to install. The client checks that the pipe server is that service.
- `solomon server start` asks `solomonh` to launch the daemon (`launch` request, impersonation level). If the helper refuses or is missing (development builds, helper not installed), the daemon starts directly and uses a [keeper](#vault-keeper); the reason goes to the daemon log.
- The launched daemon gets `SOLOMON_BINARY` set to the user's installed binary, so updates and restarts keep targeting it rather than the protected copy.
- An unreadable vault is renamed `secrets.vault.unreadable-<time>` (with its key file) before a new one is created, so damage never silently deletes data. Set-aside files older than 30 days are removed the next time the service loads that vault. A key rotation stages `key.next` first.
- `solomonh` records the daemons it started in `daemon\.daemons.json` (admin-only writable: PID, creation time, user, copy). After a restart or reinstall it takes back those still running, if PID, creation time, program path and user all match; a release helper ignores daemons started by the unsigned test helper.
- The vault directory is always `<profile>\.solomon\vault`; registering a custom `SOLOMON_HOME` with `solomonh` is not implemented.
- The protected local test helper accepts unsigned daemon binaries and skips process hardening, for development and debugging.

## Phase 2 implementation notes (proxy CA)

- `internal/vault/proxyca` builds the root and intermediates and manages `LocalMachine\Root`; `cmd/solomonh/vaultsvc/proxyca.go` serves `proxy_ca` requests.
- `proxy_ca.cert`, `proxy_ca.key` and `proxy_ca.previous` are reserved vault entries: never returned, set, deleted, listed, exported or imported. A daemon that could set them would choose a root trusted machine-wide.
- On every `proxy_ca` request `solomonh` checks the root (regenerated if missing, damaged or 30 days old), reinstalls it if someone removed it from the store, removes the previous root after the 7-day overlap and any other root of that user, and signs a new intermediate.
- The daemon (`internal/webbridge/persistent_ca.go`) caches the intermediate and asks again 2 days before it expires. Leaves are signed by the intermediate; the environment variable bundles hold the root. Other processes (terminal REPL, tests, CI, other platforms) get `ErrDenied` or no service and keep the ephemeral one-day CA.
- `solomonh proxy-ca remove` (elevated) removes every proxy root, for uninstall; the uninstall script does not remove `solomonh` itself.
- `make windows-smoke` with `SOLOMON_SMOKE_STRICT=1` installs a test root the same way (the test process cannot ask the vault) and runs the .NET HTTPS checks.

## Phase 3 implementation notes (secrets)

- Vault keys: `provider.<name>.api_key`, `provider.<name>.oauth_access`, `provider.<name>.oauth_refresh`, `provider.<name>.oauth_account`, `web_search.api_key`. Characters a key cannot hold become `_` plus a short hash of the real name (`provider.Cursor_API-<hash>.api_key`).
- `config.Load` fills the secret fields from the backend (`internal/config/secrets.go`). The vault wins; a value only in `config.toml` is copied to the vault, then `config.toml` is rewritten without it and old `config.toml.*.bak` backups lose their secret lines. Both steps happen under the config lock and only if the file is still the one that was read (`internal/config/plaintext.go`): a busy lock leaves the secret for the next load, a changed file is read again. `config.Save` sends changed and removed secrets to the backend and writes `config.toml` without them. `config.toml` never receives a new secret: while the backend is unavailable `config.Save` refuses it, OAuth tokens are not renewed, and connecting a provider first tries to repair the vault (`config.EnsureVault`). Secrets an earlier version left in `config.toml` stay until the vault takes them. `pending_vault_secrets` lists the keys the vault must still learn (a removed provider, a value left by an earlier version): for those `config.toml` wins once; for every other key the vault wins, so a stale root never overwrites it.
- Every secret is bound to the address it was entered for (`internal/config/secret_address.go`), stored as `<key>.address`: `scheme://host:port`, `local` for a stdio MCP server, `default` for web search without a URL. The address in `config.toml` or `mcp.json` is only a copy.
  - When it no longer matches, the secret is withheld: not loaded, not relayed, not given to a program. `solomon vault status`, the GUI and the provider error say why. Restoring the address makes it work again.
  - Entering the secret again (`/connect`, a new login, the value written in the file) stores the new address. The other secrets saved for the old address of that provider are deleted.
  - The daemon refuses to change or delete an address without its secret. A renamed MCP server or variable keeps the address.
  - A secret stored before addresses existed gets the address in use at the first load by the daemon.
- The daemon launched by `solomonh` uses the vault directly (`vault.Store`, cached; invalidated by unlock, lock, delete and import).
- Every other Solomon process (terminal REPL, GUI terminal, one-shot commands) sees placeholders: `solomon-vault-<hex key>-end`, keeping a public prefix such as `sk-ant-oat` or `crsr_` so credential type checks still work. An HTTP request that carries a placeholder in its URL or headers goes through `POST /__solomon/vault/relay` (`networkhttp.SecretRelay`): the daemon puts the value in and forwards it, streaming both ways.
- The relay checks each secret against its destination: the saved address, plus HTTPS hosts under the provider family's domains (`openai.com`/`chatgpt.com`, `anthropic.com`/`claude.ai`/`claude.com`, `cursor.sh`/`cursor.com`); web search keys go only to the known search APIs or the configured base URL. Refresh tokens are never relayed. OAuth access placeholders are resolved by the daemon, which refreshes tokens itself; other processes never refresh.
- New secrets entered in another process (`/connect`) are stored through `POST /__solomon/vault/secrets`; `GET` lists key names. Both routes, and the relay, refuse requests with an `Origin` header (browsers).
- The Cursor API sidecar needs the key in its environment: other processes ask the daemon to start it (`POST /__solomon/vault/cursor-sidecar`).
- MCP (`internal/mcp/secrets.go`): every literal value of `env`, `headers` and `oauth.clientSecret` in `~/.solomon/mcp.json` moves to `mcp.<server>.<name>` and the file keeps `${vault:mcp.<server>.<name>}`; the rest of the file is left as written. Here the file wins over the vault: a plaintext value written over a reference is a new secret. Values with `$NAME` come from the environment and stay. Only MCP keys can be referenced, so editing `mcp.json` cannot expose provider secrets. References are resolved when a server connects.
- MCP HTTP requests from other processes use the relay, limited to the address saved with the key. A stdio server is a child of the process that uses it and needs real values: `POST /__solomon/vault/mcp-stdio` returns the values that server references in the file, which the daemon reads itself. It is the only route that returns secret values.
- The configuration file decides which keys exist (`internal/mcp/secrets_sync.go`). Only the daemon aligns them, since copying a key needs its value; other processes ask it (`POST /__solomon/vault/mcp-align`) before reading the file. It happens at daemon start, on every configuration load and on vault status:
  - keys no longer referenced (server or variable removed, file deleted) are deleted; disabled servers keep theirs;
  - when a server or variable is renamed, its key and reference are renamed. A reference to the key of another server that still exists is shared on purpose and stays;
  - a malformed file, or one whose folder cannot be reached, keeps its keys;
  - `solomon vault` and the GUI refuse to delete a key that is still used.
- A file chosen with `SOLOMON_MCP_CONFIG` is aligned the same way with keys of its own, `mcp-<file name>-<id>.<server>.<name>` (the id comes from the path). `mcp-<file name>-<id>.file` holds its path, so the daemon still follows the file when no session uses it. Moving the file moves its keys. The references written in it are valid only on that machine.
- When restoring a backup, restore the configuration files before importing the vault.
- The vault belongs to the standard home. It is the only case where `config.toml` still holds secrets: a daemon with a custom `SOLOMON_HOME` keeps its secrets in its own files.
- `POST /__solomon/vault/repair` (Settings > Advanced > Vault > Repair) installs or starts the service, with administrator consent, and starts the keeper again.
- Without a running daemon, other processes have no access to vault secrets. The commands that need it start it (`daemon.Ensure`). `solomon exec` and `solomon acp` run inside the daemon, so they read secrets directly.

## Phase 4 implementation notes (Linux, macOS)

- `solomonh` runs as a root service of its own: the systemd unit `solomonh.service`, the OpenRC script `/etc/init.d/solomonh` (Alpine, Gentoo), the launchd daemon `org.solomon.solomonh` (`cmd/solomonh/service`). Installing the helper installs it. `solomonh uninstall`, run as root, removes the service, the helper, the daemon copies and the Agent Permissions; vaults stay in the Solomon homes.
- Linux with neither systemd nor OpenRC running (runit, SysV, containers, WSL without systemd) starts nothing at boot. `solomon server start` and the terminal then ask an administrator, with `sudo` or `doas`, to start the service, once per boot (`cmd/solomon/server/vault_service_linux.go`). Without a terminal they print the command and the daemon runs without the vault. To avoid the question the system runs `/usr/local/libexec/solomon/start-vault` as root at boot; on WSL that is `command=` in the `[boot]` section of `/etc/wsl.conf`. A crashed service is started again the same way.
- A helper older than the service (up to `v2026.1215.0 r6`) has no vault: secrets stay in the configuration files.
- The socket is `/run/solomon/vault.sock` (Linux) or `/private/var/db/solomon/vault.sock` (macOS). Clients talk to it only if root serves it; the service identifies clients by the credentials of the connection (`internal/peercred`).
- A launch request carries the binary and the log as open files, so the root service opens no path a user names. `solomonh daemon-exec` then gives up its privileges and becomes the daemon, with the user's groups, umask, directory and environment.
- Daemon copies live in `/usr/local/libexec/solomon/daemon` (Linux) and `/Library/PrivilegedHelperTools/org.solomon.daemon` (macOS).
- The vault directory is `~/.solomon/vault`, owned by root with mode 0700. The service keeps it open and reaches its files through that handle (`/proc/self/fd`, `/.vol`), so moving or replacing it in the user's home leads nowhere else.
- Linux: the daemon starts in the client's cgroup, so it belongs to the user's session. A client in another user or network namespace, as a sandboxed command is, may not start one.
- macOS: the daemon starts in the user's launchd domain (`launchctl asuser`). The sandbox profile closes the vault socket even when direct network access is approved.
- Changing the master password from a terminal asks for the administrator password with `sudo` or `doas`; from the GUI, with the system dialog (polkit, macOS authorization).

## Vault keeper

`solomonh` hands values only to signed releases, so a daemon it refuses, such as a development build, never gets them. That daemon asks `solomonh` to start the newest signed release as a keeper (`solomon server keeper`, `internal/vault/keeper`), without administrator consent.

- The keeper serves the vault and secret routes on loopback. The daemon works like every other Solomon process: placeholders, requests through the relay, new secrets sent to the keeper. It forwards its own `/__solomon/vault` routes there.
- The keeper renews OAuth tokens. It never writes `config.toml` and ignores the secrets there, because it can be a different version from the daemon.
- `make install` and the daemon download the signed binary to `~/.solomon/vault-keeper/<tag>`: the current release, or the newest nightly when that release cannot be a keeper. `solomonh` checks it again at every launch. Without a network the last download is used.
- The keeper reports its address to the daemon over a request that stays open: when either process ends, the other knows. A keeper that ends is started again.
- A process of the same user can send requests through the keeper, as it can through the daemon, but cannot read secrets. MCP stdio servers still receive their own values.

## Goals

- Every user secret (provider API keys, OAuth tokens, web search keys, MCP credentials, Solomon settings that need protection, Windows proxy CA private key) lives in one encrypted vault, never in `config.toml`.
- The vault is a dictionary of short keys. `solomonh` owns it and hands values only to a verified Solomon executable.
- Only the installed Solomon executable can talk to the vault. The sandbox and other processes of the same user cannot.
- Same vault format on every platform. Native code only where required: privileged helper, caller verification, OS certificate store.
- A missing or corrupt vault is recreated empty. Lost secrets mean a new login or key entry; the proxy CA is regenerated and reinstalled.

## Management

`solomon vault` (CLI) and Settings > Advanced > Vault (GUI) manage the vault through daemon routes under `/__solomon/vault` (`internal/server/vault_api.go`); only the daemon may talk to `solomonh`. These routes never return a secret value.

- The routes accept only loopback requests from a process of the user running the daemon: the daemon looks up the peer in the TCP table of the system and compares its user. Other OS users and remote devices can reach the daemon port, and any program can forge `Origin`, so the usual UI checks are not enough. Browser requests must also come from the Solomon UI origin.
- `status`, key list, `lock`, `unlock` and `delete` have no further check.
- `export` and `import` need the master password, checked by `solomonh`. Without a master password they are refused: any process of the user could otherwise ask the daemon for a backup with a password of its choice.
- Setting, changing or removing the master password needs administrator consent: the installed `solomonh vault authorize <SID or UID>` runs elevated (UAC, `sudo`, polkit or the macOS dialog) and lets that user change the password once within two minutes. A change also needs the current master password. A same-user process cannot give that consent silently.

## CI mode

No vault in CI mode: secrets come from the pipeline (environment variables, CI secrets), `solomonh` is not required, and the proxy CA stays ephemeral and is trusted through environment variables as today.

## Components

| Part | Where | Role |
|------|-------|------|
| `solomonh` vault service | `cmd/solomonh` | Owns the vault file and its key; serves values to verified callers. Runs as LocalSystem (Windows), root (Linux), launchd daemon (macOS). Always installed with Solomon; no fallback. |
| `internal/vault` | Solomon | Client over the helper channel. Values kept in memory only, never written to disk. |
| Vault format | shared | Platform independent file, see below. |
| CA store install | `solomonh` | Windows only: public proxy CA certificate in `LocalMachine\Root`. |

## Keys

Flat, short, readable names:

- `provider.<name>.api_key`, `provider.<name>.oauth_access`, `provider.<name>.oauth_refresh`, `provider.<name>.oauth_account` (name = provider name in `config.toml`)
- `web_search.api_key`
- `mcp.<server>.<name>`
- `<key>.address`: the only address the value of `<key>` is sent to
- `proxy_ca.cert`, `proxy_ca.key`, `proxy_ca.previous` (reserved for `solomonh`)

## Operations

Channel protocol: length-prefixed JSON messages: `get`, `set`, `delete`, `list`, `unlock`, `lock`, `set_password`, `export`, `import`, `status`, `launch`, `authorize`, `proxy_ca`.

After caller verification, Solomon may `get`, `set`, `delete`, `list` keys. Solomon uses the values itself: provider requests, OAuth refresh (new tokens written back with `set`), web search, MCP servers (passed as environment variables or headers, as today).

Exception: `proxy_ca.key` is never served. `solomonh` signs the short-lived intermediate and returns it with its key (see Proxy CA).

## File format

- One vault per OS user, selected by the caller's identity (Windows SID, Unix UID).
- Location: `<Solomon home>/vault/secrets.vault` plus the key file, in a directory created and owned by the service account (Windows: owner SYSTEM, protected DACL with no inherited entries; Unix: root, 0700). The user can delete or rename it (same as a missing vault), not read it.
- The service derives the path from the caller's profile (Windows: SID → profile path from the registry; Unix: passwd entry), never from a path the caller sends, and does not follow reparse points or symlinks: a privileged service writing in a user-owned tree must not be steerable to other files. Consequence: a custom `SOLOMON_HOME` has no vault.
- Sensitive locations are refused outright, at registration and on every access, after resolving the real path: Windows directory, `Program Files` (both), `ProgramData`, drive roots, other users' profiles; on Unix `/`, `/etc`, `/usr`, `/bin`, `/sbin`, `/lib*`, `/boot`, `/root`, `/var` (except the service's own state), other users' homes. A refused path behaves like a missing vault, with a clear error.
- `secrets.vault`: JSON with a readable header (version, KDF parameters, salt, wrapped DEK) and base64 ciphertext.
- Envelope encryption:
  - KEK: 32 random bytes in a key file next to the vault, same ACL. Optional master password mode: KEK = Argon2id(password, salt) (`golang.org/x/crypto/argon2`).
  - DEK: fresh random 32 bytes on every write, wrapped with the KEK (AES-256-GCM).
  - Payload: AES-256-GCM with the DEK; header (version, KDF params, salt, wrapped DEK) bound as additional data.
- Atomic write: temp file, fsync, rename.
- Symmetric only, so quantum resistance rests on AES-256.

## Backup and uninstall

- Backup: `export` writes a file encrypted with a password chosen at export time (Argon2id + AES-256-GCM), independent of the vault key and master password. `import` merges it into the vault.
- Uninstall: the vault is deleted together with the rest of the Solomon home.

## Master password

- Optional. Off by default: KEK from the key file.
- Solomon asks for it and sends it to `solomonh` (`unlock`); the service has no UI. The vault stays unlocked until the service restarts or Solomon sends `lock`.
- Wrong password: error, no retry logic or lockout.
- Forgotten password: the only option is to destroy and recreate the vault.

## Caller verification

The service accepts a request only from the installed Solomon executable. No paid signing (no Authenticode certificate, no Apple Developer ID). Identity reuses the release signature already in place: the Ed25519-signed checksum manifest (`internal/updater/signed_release.go`) that `solomonh` already checks for itself (`cmd/solomonh/install/release.go`).

- `solomonh` launches the daemon itself (no path trust): it hashes the user's `solomon.exe`, requires that hash in the Ed25519-signed manifest of the release the binary declares, copies it to `C:\Program Files\Solomon\daemon\<sha256>\solomon.exe` (admin-only, shared by all users and versions), starts it in the caller's session with the caller's non-elevated token, and keeps a process handle. The vault serves only processes it launched this way; the open handle prevents PID reuse. A `daemon\<sha256>` folder is removed when no daemon of any user runs from it.
- No version pinning: any signed release is accepted, older or newer than `solomonh`. The signed manifests of the last five releases used are kept in `daemon\.manifests` (admin-only), so a known release starts offline; the signature is checked on every read, and a binary the kept manifest does not list is looked up online again. Compatibility between Solomon and `solomonh` rests on a protocol version in every pipe message, not on matching releases.
- `solomonh` can update itself as a service (download, verify the signed manifest, replace, restart) so updates need no UAC after the first install; updating stays optional.
- Development builds: served through a [keeper](#vault-keeper). They get values directly only through the local test helper path (`cmd/solomonh/install/local_test_helper.go`), never in release builds.
- Process path per platform:
  - Windows: named pipe, `GetNamedPipeClientProcessId` → `QueryFullProcessImageName`.
  - Linux: Unix socket, `SO_PEERCRED` → `/proc/<pid>/exe`.
  - macOS: Unix socket, `LOCAL_PEERPID` and `LOCAL_PEERCRED` → process path.
- Windows: pipe DACL limited to the interactive user, AppContainer SIDs denied. Linux and macOS: every user may connect, and the service decides by process and user.

## Ephemeral keys

At-rest data cannot have forward secrecy; ephemeral keys apply to channels:

- Solomon ↔ sandbox proxy relay: per-session random credentials (already the case).
- Proxy intermediate CA: short lived, key in memory only (see below).

## Proxy CA

- Root CA: valid 45 days, rotated silently by `solomonh`; private key stored in the vault; `pathlen=1`, EKU Server Auth, subject `OU=<install-id>` to find and remove it.
- Intermediate: `pathlen=0`, about 7 days, signed by the service on request; its key is generated by `solomonh`, handed to Solomon, kept in memory only.
- Leaf certificates per host, as today (`internal/webbridge/proxy.go`).
- Public root certificate installed by `solomonh` in `LocalMachine\Root` with the Server Auth enhanced key usage property. Rotation after 30 of the 45 days installs the new root; the old one is removed 7 days later. Uninstall removes every certificate with the install id.
- One root per OS user (key in that user's vault, `OU=<install-id>/<SID>`); all of them live in `LocalMachine\Root`, so each is trusted machine-wide.
- AppContainer sandbox processes trust `LocalMachine\Root` (machine store, readable by app packages); the strict smoke test checks it.
- Environment variable bundles (`SSL_CERT_FILE`, `CURL_HOME`, ...) stay, holding only public certificates.
- Windows PowerShell 5.1 (.NET Framework) ignores `HTTPS_PROXY`, so managed 5.1 commands start with a line that sets `[Net.WebRequest]::DefaultWebProxy` from it (`internal/isolation/backend.go`).
- `make windows-smoke` with `SOLOMON_SMOKE_STRICT=1` checks this from an elevated terminal.

## Hardening

Only the daemon (the process that holds secrets) is hardened. GUI clients, WebKit helpers, sandbox workers and other child processes are left as they are.

- Windows: `solomonh` starts the daemon in the user session, suspended; sets its process DACL (no `PROCESS_VM_READ`/`PROCESS_VM_WRITE`/`PROCESS_CREATE_THREAD`/debug for the user, restrictive `OWNER RIGHTS` ACE, `PROCESS_QUERY_LIMITED_INFORMATION` kept); then resumes it. The vault serves only daemon processes started this way.
  - The daemon token has integrity level "medium plus" (`0x2100`), above the user's ordinary processes. Windows labels every thread with it, so they cannot open the threads the daemon creates later either; a label on the token itself also stops them from copying it. Launch requests from below medium integrity are refused.
  - Child processes stay at the user's ordinary level: `solomonh` passes the daemon an ordinary token as an inherited handle, and `internal/childproc` starts every child with it. Code the daemon can reach must not use `exec.Command` directly (`test/childproc_usage_test.go`).
  - A restricted default DACL on the token was tried instead and rejected: it also closes the daemon's own pipes, consoles and token to the daemon itself.
- Linux: the daemon runs from a copy that only root can read (mode 0711), so the kernel closes its memory, descriptors and environment from the first instruction. On every request the vault also checks that no debugger traces the caller and that its `/proc` entries belong to root; otherwise refused.
  - Its children run the readable copy next to it (`childproc.Executable`) and stay ordinary processes.
  - Such a parent cannot map the identity of a new user namespace, so `web-browser-child` maps its own.
  - `solomon-standalone` is linked to the C library, which would load what `LD_PRELOAD` and similar variables name: `solomonh` removes them from its environment. The static `solomon` ignores them.
  - The memory monitor reads the daemon's own usage without the `/proc/<pid>` owner check (`internal/memoryprofile/processes_linux.go`), which fails once the daemon is not dumpable.
- macOS: `solomonh` signs the daemon copy ad hoc with the hardened runtime (`cmd/solomonh/vaultsvc/machosign`; `codesign` would need the developer tools). macOS then refuses debuggers and injected libraries, and shows Apple's own inspection tools only read-only memory. The vault checks on every request that the runtime is still enforced.
- Development builds are exempt so debuggers keep working.
- Vault and key file paths added to the sandbox protected list (`internal/isolation/attachments.go`).
- `config/export.go` never writes secrets. A backup copies `config.toml` as it is (`config/backup.go`), so it holds only secrets that were still waiting for the vault.

## Limits

- A process running as the same user can drive Solomon through its GUI or local API, but cannot read the daemon's memory. Administrator or root access defeats everything.
- If `solomonh` is not running, secrets are unavailable and new ones are refused until it runs again.
- The address of a stdio MCP server is `local`: a same-user process that edits its command in `mcp.json` can still have its keys given to another program.
- Values passed to MCP servers and other child processes live in those processes, outside the vault's protection.
- Master password mode asks for the password at every service start.
- A key entered while the vault is locked is refused until it is unlocked.
- Do not synchronize `config.toml` and `mcp.json` between computers: their secrets are in the vault of one of them. Use an encrypted export instead.

## Migration

The vault is authoritative. For each secret in `config.toml`:

- key missing in the vault, or listed in `pending_vault_secrets`: copy the value into the vault
- in every case: remove it from `config.toml` and from plaintext backups

## Phases

1. Vault format and `internal/vault` client; Windows service, named pipe; daemon launched by `solomonh` from the protected copy (caller check).
2. Proxy CA in the vault and Windows root store; strict smoke test.
3. Secrets read from the vault (providers, OAuth, web search, MCP); migration from `config.toml`; backup and export cleanup.
4. Linux and macOS services (done).
