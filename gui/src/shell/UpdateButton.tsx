import type { ReactNode } from "react";
import type { AppUpdate } from "./useAppUpdate";
import "./update-button.css";

type UpdateControlProps = {
  label: string;
  title: string;
  busy: boolean;
  act: () => Promise<void>;
  icon: ReactNode;
  progressAria: string;
  status: { phase: string; downloaded?: number; total?: number };
  message?: string;
};

export function UpdateControl({ label, title, busy, act, icon, progressAria, status, message }: UpdateControlProps) {
  const percent = status.total && status.total > 0
    ? Math.min(100, Math.max(0, (status.downloaded || 0) / status.total * 100)) : undefined;
  const progressLabel = percent === undefined
    ? `${((status.downloaded || 0) / 1048576).toFixed(1)} MB` : `${Math.floor(percent)}%`;
  return (
    <div className="solomon-update-control">
      <button className={`solomon-update-button${busy ? " is-busy" : ""}`} type="button"
        aria-label={label} disabled={busy} onClick={() => void act()} title={title}>
        <span className="solomon-update-icon" aria-hidden="true">{icon}</span>
      </button>
      {status.phase === "downloading" ? <div className="solomon-update-progress" role="progressbar"
        aria-label={progressAria} aria-valuemin={0} aria-valuemax={100}
        aria-valuenow={percent} aria-valuetext={progressLabel}>
        <span>{progressLabel}</span>
        <div className="solomon-update-progress-track"><span style={{ width: `${percent ?? 0}%` }} /></div>
      </div> : null}
      {message ? <div className="solomon-update-error" role="alert">{message}</div> : null}
    </div>
  );
}

export function UpdateButton({ update }: { update: AppUpdate }) {
  const { status, error, busy, act } = update;
  if (!status || status.phase === "idle" || status.phase === "checking") return null;
  const label = status.phase === "ready" ? "Restart to update"
    : status.phase === "downloading" ? "Downloading update…"
    : status.phase === "installing" ? "Waiting for system authorization…"
    : status.phase === "restarting" ? "Restarting to update…"
    : "Download update";
  const icon = status.phase === "ready" || status.phase === "installing" || status.phase === "restarting" ? <>
    <svg viewBox="0 0 24 24">
      <path d="M3 11a9 9 0 1 1 2.6 6.4M3 4v7h7" />
    </svg>
    {!busy ? <span className="solomon-update-check">
      <svg viewBox="0 0 24 24"><path d="m5 12 4 4L19 6" /></svg>
    </span> : null}
  </> : <>
    <svg viewBox="0 0 24 24">
      <path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4M7 10l5 5 5-5M12 15V3" />
    </svg>
    {!busy ? <span className="solomon-update-dot" /> : null}
  </>;
  return <UpdateControl label={label} busy={busy} act={act} icon={icon} status={status}
    progressAria="Downloading update" message={error || status.error}
    title={`${label}${status.latest ? ` (${status.latest})` : ""}${status.notice ? `\n${status.notice}` : ""}${status.helper ? `\nIncludes solomonh ${status.helper}, which requires administrator authorization.` : ""}`} />;
}
