# Background runs

## Purpose

An agent can leave an `orchestrate` script or a shell process running while it does something else. Both are **runs**: they have an ID, an identity for file locks, a log and one place that lists them.

## Packages and files

| Path | Role |
|------|------|
| [`internal/agent/runs/`](../../internal/agent/runs/) | Registry, logs, saved records, delivery inbox |
| [`internal/agent/tools/script_run.go`](../../internal/agent/tools/script_run.go) | Runs of `orchestrate`, promotion to the background |
| [`internal/agent/tools/shell_background.go`](../../internal/agent/tools/shell_background.go) | Runs of `sdk.StartShell` |
| [`internal/agent/tools/active_runs.go`](../../internal/agent/tools/active_runs.go) | The native tools `activeRuns` and `runLogs` |
| [`internal/portrelay/`](../../internal/portrelay/) | Ports of a sandboxed process on `localhost` |
| [`internal/agent/runtime/completions.go`](../../internal/agent/runtime/completions.go) | Delivery of results to the agent |
| [`internal/agent/runtime/posted_messages.go`](../../internal/agent/runtime/posted_messages.go) | Messages of the user during a run, with its progress |

## Scripts

`orchestrate` accepts `run_in_background` and `timeout_minutes` (default 30, at most 120). The script is compiled first, so a script that does not compile fails at once. The tool then returns a `runId`, and the turn stays open until the script ends: the result reaches the model as a hidden message, and the GUI shows it in the original tool call.

A script started without `run_in_background` moves to the background by itself after one minute, not counting the time spent waiting for approvals. The model receives the `runId`, the output so far and the calls in progress. If the script does not stop 30 seconds after its limit, its worker is closed.

A script that asks for a permission is paused until the user answers, in the background as well as before it moves there, however long the user is away from the chat. Its time limit, the minute before it moves and the elapsed time shown to the agent do not advance. `activeRuns` reports `awaitingApproval`, and its `wait` does not count this time either when every run it watches is paused. With `sdk.Parallel`, the branches that need no permission continue.

A script has 1 GB of memory. The sandbox runs the Go collector with `gcstoptheworld=1`: WebAssembly has one thread and no preemption, so a concurrent collection would not finish in a busy script and its garbage would fill the memory.

A chat has at most four scripts and four shell processes in the background. A script that should move while four are already there keeps blocking its tool call until a place is free.

Scripts end with their turn: stopping the chat, an error or the tool limit stops them too, and so do `/goto` and `/rewind`. A subagent waits for its own scripts.

### In the GUI

A script has one card. The card shows the tag `ASYNC` before `CODE` and stays in the running state until the script ends; its result then replaces the output so far. `activeRuns` and `runLogs` have no card.

### Messages while a script runs

A text message written while a background script runs reaches the open turn at its next step: the GUI sends it to `POST …/chats/{id}/posted-messages`, and `DELETE …/posted-messages/{requestId}` takes it back until it is delivered. Before the message the model receives a hidden `[run-progress]` block with the running scripts, the time they have taken, their calls and the end of their output, so it can answer without calling a tool. Waiting in `activeRuns` ends early for such a message.

Messages with attachments, slash commands, `!` commands and messages with other permissions than those of the turn stay in the queue until the turn ends.

### Sending a queued message now

The arrow beside the `×` of a queued message moves it to the front and sends it without waiting for the model to finish. While a background script or a subagent runs, a text message reaches the open turn as above and the work continues. Otherwise the GUI calls `PUT …/posted-messages/{requestId}`: the turn ends well as soon as the current tool call returns, and the message starts the next turn. Calls that the model started together all finish; those that wait in a sequence are not executed. Ending the turn also ends its background scripts, for example when the message has attachments. Removing the message takes the request back. A message that was handed to a turn that ends before it could answer stays in the queue.

The next queued message starts by itself when a turn ends or is stopped. After an error the queue waits, except for a message that was sent with the arrow. When the server refuses a message because another window started a turn in the same chat, the message returns to the front of the queue and the window follows that turn.

### File locks

Each script has its own identity for [file locks](native-tools.md#file-locks-between-agents). When a script that blocked its call ends well, its locks pass to the agent. The locks of a background, failed or stopped script are released. `sdk.UnlockFiles` in a script also frees the locks of the agent that started it.

## Shell processes

`sdk.StartShell(command, ports, intent, trueshell...)` starts a dev server, a watcher or another process without a time limit. It returns when every declared port answers, or after 20 seconds. The process belongs to the chat: it stays alive between turns and ends with `activeRuns`, when the chat is deleted, or when Solomon closes. The agent is told at its next step that a process ended. The process of a subagent passes to the agent that started the subagent.

### Ports

Ports are declared at the start, and the approval shows them. A port in use on the computer is an error before the process starts. A sandboxed process has no network of its own, so Solomon carries the connections:

1. Solomon listens on `localhost` only, never on the LAN.
2. A helper in the sandbox connects outwards to Solomon through a Unix socket and hands each connection to the process.
3. Other sandboxed commands of the same chat find the same port on their own `localhost`. Requests through the managed Web proxy to a declared port need no Web approval.

| System | How the port is opened |
|--------|------------------------|
| Linux, also with Docker and Podman | Solomon listens on both loopback addresses |
| macOS | The sandbox shares the loopback of the computer; the profile allows only the declared ports. The profile cannot tell `0.0.0.0` from `localhost`, so Solomon occupies the declared ports on all other addresses of the computer, without listening, and follows network changes |
| Windows | The process occupies one loopback address, Solomon the other, and the commands of the chat share the AppContainer of the process. Outside the sandbox use `localhost`, not `127.0.0.1` |

On Windows a sandboxed command that connects to `localhost` without the Web proxy and tries one address after the other, such as a Python socket, waits about 20 seconds before the address of the process answers. Such a command should use the address the process listens on. A sandboxed command cannot connect directly to a process that runs on the host and listens on every address.

Docker and Podman on macOS and Windows cannot open ports. A process that runs on the host opens its ports itself, so it must listen on `localhost`.

### Stopping

Stopping a process also ends its children, including those in a session of their own. A process that detached itself completely (its parent already ended) can survive on the host and in the macOS sandbox: the result then says which declared ports are still open, and on macOS they stay closed to the network until it ends.

### File changes

Files that a process changes while a turn is running appear among the changes of that turn, with the probable process. `/goto` and `/rewind` do not undo them.

## Tools

`activeRuns` lists runs, waits for one or stops it. `runLogs` returns the last lines, only the new ones, or those with a given text, also after the run ended. Logs are kept with the temporary files of the chat, up to 10 MB each; older output is dropped. An agent sees its own runs and those of its subagents, and the main agent sees all runs of the chat.

## Related tests

- [`test/background_scripts_test.go`](../../test/background_scripts_test.go)
- [`test/background_approval_test.go`](../../test/background_approval_test.go)
- [`test/sandbox_memory_test.go`](../../test/sandbox_memory_test.go)
- [`test/background_shells_test.go`](../../test/background_shells_test.go)
- [`test/posted_messages_test.go`](../../test/posted_messages_test.go)
- [`test/server_posted_messages_test.go`](../../test/server_posted_messages_test.go)

## See also

- [Native tools](native-tools.md)
- [Plan vs build](plan-vs-build.md)
- [Usage and isolation](usage.md)
