# Diagnostic logging

Solomon writes operational diagnostics to the log database `~/.solomon/logs.db`
(table `log_event`); the daily files under `~/.solomon/logs/` are only a
fallback when the database cannot be opened. Entries use `[DIAGNOSTIC]` and include their severity in
`severity`, a precise timestamp, and the emitting `source_pid`. They respect the configured log level and do not create GUI
notifications. The existing seven-day retention remains in effect.

## Investigation fields

- HTTP failures include a generated `request_id`, method, registered route,
  operation, status, elapsed time, response size, and available error context.
  `X-Solomon-Request-ID` returns the same identifier to the client. Request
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
  stop, forced stop, start) and report delivery. `server start` failures and a
  daemon exiting with an error are recorded by the CLI.

## Diagnostic reports

The optional note is sent as written, so it can carry a contact; everything else
in the report is redacted. `solomon support` reads the log database read-only. Errors and warnings get
most of the 32 KiB log budget and info lines fill the rest, so a burst of info
cannot push out the cause of a failure. Lines that differ only in numbers or
identifiers are collapsed into the newest one with
`[repeated N times since <time>]`. The GUI adds up to 30 recent error and
warning notifications that it raised itself (they otherwise live only in the
WebView storage) as `[gui]` lines, followed by the daemon diagnostics.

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

Each GUI page load also posts `POST /__solomon/client-page-load` with the navigation type, the component that requested the reload (`daemon-restart`, `vite-reconnect`, `vite-update`, `startup-retry`, `error-boundary` or empty), the time since the page was last hidden, whether the browser session is new, whether the app runs standalone, and the client platform derived from the user agent. The daemon validates the fields, accepts twenty events per minute and logs them as `GUI page load`. Interpretation is described in [Phone and remote access](../user-guide/phone-and-remote-access.md#unexpected-reloads).

Logging storage failures have a rate-limited stderr fallback, without calling
the logger recursively. This covers directory creation, opening and writing
the notification journal, and writing or rotating daily logs.

## Repository audit

Run `go run ./scripts/logging` from the repository. It scans owned Go,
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
