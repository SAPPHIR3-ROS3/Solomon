# SSH

`sdk.SSH(sdk.SSHRequest{Host: "root@server", Script: "..."}, intent)` (tool `ssh`, reached through `orchestrate`) runs a script on another computer. It exists so that the user can read what they approve and so that passwords never reach the model. [`internal/sshclient/`](../../internal/sshclient/) holds the client; [`tools/ssh.go`](../../internal/agent/tools/ssh.go) the approvals.

## Flow

1. The request is validated, and secret references are checked before anyone is asked.
2. Usage approval, as host execution: the host, its real address, the options and the whole script in clear text.
3. `ssh -G` resolves the destination. The final host and every `ProxyJump` need a Web approval for `tcp://host:port`.
4. Solomon starts the system `ssh`, so `~/.ssh/config`, keys, the agent and `known_hosts` keep working.

The result has `Exit`, `Output` and `Error`. A script that fails is not a tool error. `Error` explains a failed connection or a timeout.

## Script delivery

| `Shell` | How the script travels |
|---------|------------------------|
| `sh` (default), `bash` | One quoted argument of `sh -c`, valid for POSIX login shells and fish. Input is empty. |
| `powershell`, `pwsh` | A fixed `-Command` loader reads the approved script from stdin. With cmd.exe the final `exit $LASTEXITCODE` belongs to the loader; with PowerShell it forwards the child status from the outer shell. |

A script must fit in one command: about 120 KB, 30 KB when Solomon runs on Windows.

## Passwords

`Password`, `Passphrase` and `SudoPassword` take references of [`sdk.RequestSecret`](secure-input.md#requests-from-the-agent).

- For the login, `ssh` starts the Solomon executable as its askpass program. It reaches Solomon over a private socket that exists only during the call. Solomon answers only the prompt of the exact account, or of a private key, and only once: a wrong password costs one attempt.
- Prompts of jump hosts and questions about host keys get no answer. Jump hosts need a key.
- Hosts behind a `ProxyCommand` cannot use `Password` or `Passphrase`, because that program would inherit the socket.
- `SudoPassword` goes through the encrypted channel to `sudo -S`. What is left of the input is discarded before the script starts, so a host with `NOPASSWD` does not show it to the script.
- Nothing appears in arguments, results, logs or saved calls.

## Host keys

`StrictHostKeyChecking ask` of the configuration becomes `yes`, since nobody can answer. `AcceptNewHostKey` trusts an unknown key and is written in the approval. A changed key is always refused.

## Background

Scripts in the background, subagents and `sdk.Parallel` can use it: approvals do not consume their time limits, and `TimeoutSeconds` starts after them. In terminal chats a background script that asks for a password waits for [`/password`](secure-input.md#requests-from-the-agent).

A timeout stops the local client. The remote script may continue.

## Encoded commands

[`internal/readable/`](../../internal/readable/) replaces the payload of PowerShell `-EncodedCommand` with its text in approvals and in the checks on protected files. `sdk.Shell` refuses payloads that cannot be decoded, such as a variable. Saved approvals compare the decoded text, so those saved for an encoded command no longer apply. Characters that a terminal or browser would hide are shown as `\u{...}`.

## Limits

- Whoever can change `~/.ssh/config` decides where a host name leads. The approval shows the resolved address when it is known.
- A script run as root can read whatever root can, including a later `sudo` password on that host.
- Encodings other than `-EncodedCommand`, such as `base64 -d | sh`, are not decoded.

`Output` contains stdout. `Error` contains stderr plus any SSH diagnostics. Check `Exit` for success, not whether `Error` is empty.
