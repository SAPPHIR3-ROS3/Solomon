import { useEffect, useRef, useState } from "react";
import { NewProjectDialog } from "../projects/NewProjectDialog";
import { serverEndpoint } from "../platform";

export const sourceRebuildSearchText = "Advanced Rebuild from source compile build install restart make hot-install core daemon checkout";

type RebuildPhase = "idle" | "building" | "waiting" | "installing" | "succeeded" | "failed";

type RebuildStatus = {
  id?: string;
  phase: RebuildPhase;
  trigger?: string;
  commit?: string;
  branch?: string;
  uncommitted_changes?: number;
  from_version?: string;
  version?: string;
  root?: string;
  wait_idle?: boolean;
  started_at?: string;
  finished_at?: string;
  error?: string;
  detail?: string;
  log?: string;
  log_tail?: string[];
  history?: RebuildStatus[];
};

const phaseLabels: Record<RebuildPhase, string> = {
  idle: "Not run yet",
  building: "Building",
  waiting: "Waiting for chats",
  installing: "Restarting",
  succeeded: "Up to date",
  failed: "Failed",
};

export function rebuildActive(phase: RebuildPhase | undefined): boolean {
  return phase === "building" || phase === "waiting" || phase === "installing";
}

async function rebuildRequest(init: RequestInit = {}): Promise<RebuildStatus> {
  const controller = new AbortController();
  const timeout = window.setTimeout(() => controller.abort(), 10_000);
  try {
    const response = await fetch(await serverEndpoint("/__solomon/rebuild"), { ...init, cache: "no-store", signal: controller.signal });
    const payload = await response.json();
    if (response.status === 409) return payload as RebuildStatus;
    if (!response.ok) throw new Error(payload.error || "Unable to rebuild Solomon");
    return payload as RebuildStatus;
  } finally {
    window.clearTimeout(timeout);
  }
}

export function rebuildRevision(status: Pick<RebuildStatus, "commit" | "branch" | "uncommitted_changes">): string {
  return [
    status.commit?.slice(0, 8),
    status.branch,
    status.uncommitted_changes ? `+${status.uncommitted_changes} uncommitted` : "",
  ].filter(Boolean).join(" ");
}

function rebuildDuration(status: RebuildStatus): string {
  if (!status.started_at || !status.finished_at) return "";
  const seconds = Math.round((new Date(status.finished_at).getTime() - new Date(status.started_at).getTime()) / 1000);
  if (!Number.isFinite(seconds) || seconds < 0) return "";
  return seconds >= 60 ? `${Math.floor(seconds / 60)}m ${seconds % 60}s` : `${seconds}s`;
}

function formatTime(value?: string): string {
  if (!value) return "";
  const date = new Date(value);
  return Number.isNaN(date.getTime()) ? "" : date.toLocaleString();
}

export function SourceRebuildSetting() {
  const [status, setStatus] = useState<RebuildStatus | null>(null);
  const [directory, setDirectory] = useState("");
  const [waitIdle, setWaitIdle] = useState(true);
  const [pickerOpen, setPickerOpen] = useState(false);
  const [starting, setStarting] = useState(false);
  const [error, setError] = useState("");
  const edited = useRef(false);
  const active = rebuildActive(status?.phase);

  useEffect(() => {
    let stopped = false;
    let timer: number | undefined;
    const poll = async () => {
      try {
        const next = await rebuildRequest();
        if (stopped) return;
        setStatus(next);
        if (!edited.current && next.root) setDirectory(next.root);
      } catch {
        // The daemon is unreachable while the new build replaces it.
      } finally {
        if (!stopped && (active || starting)) timer = window.setTimeout(() => void poll(), 2000);
      }
    };
    void poll();
    return () => { stopped = true; window.clearTimeout(timer); };
  }, [active, starting]);

  async function start() {
    setStarting(true);
    setError("");
    try {
      const next = await rebuildRequest({
        method: "POST", headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ directory: directory.trim(), wait_idle: waitIdle, trigger: "settings" }),
      });
      setStatus(next);
      if (next.root) setDirectory(next.root);
      edited.current = false;
    } catch (reason) {
      setError(reason instanceof Error ? reason.message : "Unable to rebuild Solomon");
    } finally {
      setStarting(false);
    }
  }

  const phase = status?.phase ?? "idle";
  const finished = formatTime(status?.finished_at);
  const summary = active
    ? status?.detail || (phase === "building" ? "Compiling the CLI, interface and desktop client. Solomon keeps running until the build succeeds." : phaseLabels[phase])
    : phase === "succeeded" ? `Installed ${status?.version || "from source"}${finished ? ` on ${finished}` : ""}.`
    : phase === "failed" ? `${status?.error || "The rebuild failed."}${finished ? ` (${finished})` : ""}` : "";
  const logTail = status?.log_tail ?? [];
  const history = status?.history ?? [];

  return <div className="settings-dev-panel">
    <div className="settings-model-row settings-dev-header">
      <div className="settings-model-row-copy">
        <div className="settings-dev-heading">
          <strong id="source-rebuild-label">Rebuild from source</strong>
          <span className={`settings-dev-state${active ? " is-live" : ""}`}>{phaseLabels[phase]}</span>
        </div>
        <small id="source-rebuild-description">Compile a Solomon checkout with <code>make hot-install</code>, then restart the daemon and its windows. A failed build leaves the current version running. Also available as <code>/rebuild</code> and <code>solomon server rebuild</code>.</small>
      </div>
    </div>
    <div className="settings-dev-directory">
      <div className="settings-dev-directory-label">
        <label htmlFor="source-rebuild-directory"><strong>Source checkout</strong></label>
      </div>
      <div className="settings-dev-folder-controls">
        <div className="settings-dev-path">
          <FolderIcon />
          <input
            id="source-rebuild-directory"
            aria-describedby="source-rebuild-description"
            disabled={active || starting}
            value={directory}
            onChange={event => { edited.current = true; setDirectory(event.target.value); }}
            placeholder="Folder containing Solomon's go.mod"
          />
          <button aria-label="Browse for source checkout" className="settings-dev-browse" disabled={active || starting} onClick={() => setPickerOpen(true)} type="button">Browse…</button>
        </div>
        <button className="settings-dev-apply" aria-labelledby="source-rebuild-label" disabled={active || starting || !directory.trim()} onClick={() => void start()} type="button">
          {starting ? "Starting…" : active ? "Rebuilding…" : "Rebuild & restart"}
        </button>
      </div>
      <label className="settings-rebuild-option">
        <input type="checkbox" checked={waitIdle} disabled={active || starting} onChange={event => setWaitIdle(event.target.checked)} />
        <span>Wait for running chats to finish before restarting</span>
      </label>
      {summary ? <p className={phase === "failed" ? "settings-dev-error" : "settings-dev-hint"} role={phase === "failed" ? "alert" : undefined} aria-live="polite">{summary}</p> : null}
      {error ? <p className="settings-dev-error" role="alert">{error}</p> : null}
      {logTail.length ? <details className="settings-rebuild-log" open={phase === "failed" || undefined}>
        <summary>Build output{status?.log ? <span> · {status.log}</span> : null}</summary>
        <pre>{logTail.join("\n")}</pre>
      </details> : null}
      {history.length ? <details className="settings-rebuild-log">
        <summary>Recent rebuilds</summary>
        <ol className="settings-rebuild-history">
          {history.map(entry => <li key={entry.id} className={entry.phase === "failed" ? "is-failed" : undefined}>
            <span className="settings-rebuild-history-result">{entry.phase === "succeeded" ? "Succeeded" : entry.phase === "failed" ? "Failed" : phaseLabels[entry.phase]}</span>
            <span>{formatTime(entry.started_at)}</span>
            <code>{rebuildRevision(entry) || "unknown revision"}</code>
            {entry.version ? <code>{entry.version}</code> : null}
            <span>{[rebuildDuration(entry), entry.trigger].filter(Boolean).join(" · ")}</span>
            {entry.phase === "failed" && entry.error ? <small>{entry.error}</small> : null}
          </li>)}
        </ol>
      </details> : null}
    </div>
    <NewProjectDialog folderOnly initialPath={directory || "~"} title="Select Solomon source checkout" isOpen={pickerOpen} onClose={() => setPickerOpen(false)} onConfirmLocalFolder={selection => { edited.current = true; setDirectory(selection.path); setPickerOpen(false); }} />
  </div>;
}

function FolderIcon() {
  return <svg aria-hidden="true" viewBox="0 0 24 24"><path d="M3 7a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2Z" /></svg>;
}
