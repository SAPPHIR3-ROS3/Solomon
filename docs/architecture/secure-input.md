# Secure input

`internal/secureinput` reads a password, passphrase or key from the terminal without showing it and without passing it to the model. It has no dependency on the REPL, so any terminal frontend can call it after releasing the terminal.

## Reading

`Read(ctx, prompt, notes...)` returns a `Secret`, with each note on a line above the prompt; `ReadString` is for callers that need a plain string.

- The prompt and the keys go through `/dev/tty` (the console on Windows), never through stdin, stdout, the chat, the input history or a log.
- Echo is off and the terminal stays in canonical mode. Ghostty on macOS recognizes exactly this state and turns on Secure Input by itself; a raw-mode prompt would not trigger it.
- The REPL runs in a pseudo terminal of the daemon, so the user's own terminal has to follow. The daemon reads the mode of the pseudo terminal (`hidden_input` in `solomon-status`, sent before the output that follows a change) and the client applies it to the local terminal (`cmd/solomon/daemon_tui_input.go`). The keys then leave the local terminal only with Enter. This also covers programs that ask for a password themselves, such as `!sudo`.
- Pending input is discarded before and after reading: keys typed too early never become part of the secret, and half a secret never reaches the next prompt after a cancellation.
- Ctrl+C, Ctrl+D and a cancelled context end the read. Signals from the keyboard are off meanwhile, so the terminal mode is always restored.
- Control characters are removed from the prompt, because its text may come from the model or a remote host.
- `Keyboard` serializes the readers of the terminal. The `/btw` listener takes it for every key, so it cannot steal characters while a turn is running.

A `Secret` prints as `[secret]` with every `fmt` verb and in `slog`, and refuses to be serialized. `Clear` zeroes its memory.

## Requests from the agent

`sdk.RequestSecret(label, intent)` (tool `requestSecret`, reached through `orchestrate`) lets the agent ask for a password. `internal/secretrequest` holds the flow; `runtime/secret.go` chooses who asks.

| Surface | Who asks |
|---------|----------|
| GUI chats, their scripts and subagents | `Broker`: the daemon keeps the request pending and marks the chat as waiting. `SecretRequestCard` polls `GET /__solomon/secret-requests` and answers with `POST`, under the same origin checks as Web approvals. |
| `tui prototipe` | The same daemon route, read with the local approval token. A dialog offers to type or decline; `hidden/` turns echo off while the line is typed. |
| Terminal chat | `FromTerminal`, a hidden prompt during the turn. Scripts and subagents in the background print a 🔒 notice and wait: the hidden prompt opens only with `/password`, during the turn as well, so keys typed for something else never end up in it. |
| `solomon exec` in a terminal | The daemon sends the question over the console connection; the client reads it with `FromTerminal`. |
| `exec` with JSON output, ACP editors | Nobody: the call fails with an explanation. |

- The agent receives a reference (`secret-…`), never the value. Saved calls, events and logs contain only the reference.
- `Held`, the only place with the value, is in the memory of the process that runs the agent: the daemon for the GUI and `exec`, the REPL for terminal chats. An entry belongs to one chat, lasts one hour and is erased when the chat is deleted or the process ends.
- Solomon code that starts a program reads the value with `Held.Use(chat, reference, func([]byte) error)`. Only [`sdk.SSH`](ssh.md) does.
- Declining, an empty answer, Ctrl+C and Ctrl+D return an error that tells the agent not to ask again. The wait does not consume the time limit of the script.
- The card never takes the focus, so keys meant for the composer cannot end up in it. It warns when the page reaches the daemon over plain HTTP from another device.

## Rules for callers

- Never return a secret, or a file or command that yields it, to a tool result. A model with a shell can read any file or helper its commands can reach. Solomon must start the program that needs the secret and hand it over directly.
- Do not set an askpass helper in the environment of commands written by the model: they could call it themselves. `sdk.SSH` sets one only for the `ssh` process that Solomon starts.

## Users

Provider and Cursor API keys (`/connect`, first setup) and `solomon vault` passwords. Interfaces without a terminal keep their own input through `config.PromptIO.ReadLine`.

## Limits

- Hidden echo does not stop a keylogger. That protection belongs to the system: Secure Event Input on macOS, which the terminal application turns on; the compositor on Wayland. X11 and Windows let other programs of the same user watch the keyboard.
- Over SSH or inside a multiplexer the local terminal cannot see the state of the remote one, so Ghostty may not recognize the prompt.
- With `SOLOMON_SERVER_URL` pointing to another computer over `http`, the keys cross the network in clear, as everything typed in that terminal does.
- A program running as the same user can open the same terminal or imitate a prompt.
- Copies made by `ReadString`, by the JSON answer of the GUI or of `solomon exec`, or by the program that receives the secret, are not zeroed.
- The label and the reason come from the model: they can be misleading. The value still never reaches it.
- One line of at most 4095 bytes on Linux, 1023 on macOS.
