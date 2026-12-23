# Profiling the daemon

`solomon debug profile` captures [pprof](https://pkg.go.dev/runtime/pprof)
profiles of the running daemon and saves them as files. They show which code
uses CPU and memory, or waits on locks. For memory totals over time, see
[Memory diagnostics](memory-diagnostics.md).

## Quick start

```bash
solomon debug profile
```

This records the CPU for 30 seconds, takes a heap snapshot, and saves both in
the current directory. Reproduce the slow operation while the CPU capture runs.
Each saved file is printed with the command that opens it:

```bash
go tool pprof -http=: solomon-cpu-20261223-150405.pprof
go tool pprof -top solomon-cpu-20261223-150405.pprof
```

`-http=:` opens an interactive view in the browser; its graph needs Graphviz.
`-top` prints a table in the terminal. Capturing does not need Go installed;
reading a profile does.

## Which profile to use

| Symptom | Option | Shows |
|---|---|---|
| High CPU, slow responses under load | `--cpu [duration]` | Functions using CPU time |
| Slow only with concurrent work | `--locks [duration]` | Contended locks, from the mutex or block profile |
| Slow with an idle CPU | `--block [duration]` | Waits on channels and locks |
| Known lock contention | `--mutex [duration]` | Code holding contended locks |
| High memory | `--heap` | Live allocations, after a garbage collection |
| Frequent garbage collection | `--allocs` | Allocations since the daemon started |
| Stuck operation, growing goroutine count | `--goroutine` | Current stack of every goroutine |

Options can be combined and run in the given order. Durations go from `1s` to
`5m` and default to `30s`. `--output <directory>` changes the destination.

```bash
solomon debug profile --cpu 10s --goroutine --output ./profiles
```

`--locks` records the mutex and block profiles over the same interval and saves
one. It keeps mutex, which names the code holding the lock, unless that covers
less than 80% of the lock waiting seen by block. It then saves block, which
names the code waiting, and prints a command filtered to locks.

To find a leak, capture `--heap` twice and compare the files:

```bash
go tool pprof -http=: -diff_base first.pprof second.pprof
```

## HTTP endpoint

`GET /__solomon/pprof/<kind>` returns the same data, where `<kind>` is `cpu`,
`locks`, `block`, `mutex`, `heap`, `allocs` or `goroutine`. The first four accept
`?seconds=N`. For `locks`, the `X-Solomon-Profile` header names the chosen profile. `go tool pprof` can read it directly:

```bash
go tool pprof -http=: "http://127.0.0.1:64000/__solomon/pprof/cpu?seconds=10"
```

| Status | Meaning |
|---|---|
| 400 | Invalid duration, or `seconds` on a snapshot |
| 403 | Request not made from this computer |
| 404 | Unknown profile, or a daemon older than this feature |
| 409 | Another timed capture is running |

Only loopback connections to a loopback address or `localhost` are served.
Devices allowed on the network, reverse proxies using another host name and
other websites are refused. Any local user of the computer can use it.

## Behavior and limits

- Block and mutex collection is enabled only during its capture and disabled
  afterwards. The result covers that interval, not earlier captures. Block
  events are sampled at 10 µs; all mutex contention is recorded.
- A lock whose wait queue never empties during a mutex capture can be missing,
  because the Go runtime does not time waiters queued before collection began.
  `--locks` detects this and saves the block profile instead.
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
`solomon support` never includes them: attach them to an issue yourself.

## Implementation

`internal/profiling` holds the capture handler and the client,
`internal/server/profiling_api.go` the access check, and `cmd/solomon/debug`
the command. Tests are in `test/profiling_test.go`.
