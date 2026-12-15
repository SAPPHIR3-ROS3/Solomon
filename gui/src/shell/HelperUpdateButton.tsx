import { helperUpdateLabel, type HelperUpdate } from "./useHelperUpdate";
import "./update-button.css";

export function HelperUpdateButton({ update }: { update: HelperUpdate }) {
  const { status, error, busy, act } = update;
  if (!status || status.phase === "idle" || status.phase === "checking") return null;
  const release = helperUpdateLabel(status);
  const label = status.phase === "ready" ? "Install solomonh update"
    : status.phase === "downloading" ? "Downloading solomonh update…"
    : status.phase === "installing" ? "Waiting for system authorization…"
    : "Download solomonh update";
  const message = error || status.error;
  const percent = status.total && status.total > 0
    ? Math.min(100, Math.max(0, (status.downloaded || 0) / status.total * 100)) : undefined;
  const progressLabel = percent === undefined
    ? `${((status.downloaded || 0) / 1048576).toFixed(1)} MB` : `${Math.floor(percent)}%`;

  return (
    <div className="solomon-update-control">
      <button className={`solomon-update-button${busy ? " is-busy" : ""}`} type="button"
        aria-label={label} disabled={busy} onClick={() => void act()}
        title={`${label}${release ? ` (${release})` : ""}\nAgent Permissions helper. Installing requires administrator authorization.`}>
        <span className="solomon-update-icon" aria-hidden="true">
          <svg viewBox="0 0 24 24">
            <path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4M7 10l5 5 5-5M12 15V3" />
          </svg>
          <span className="solomon-update-shield">
            <svg viewBox="0 0 24 24"><path d="M12 2 4 5v6c0 5 3.4 9.4 8 11 4.6-1.6 8-6 8-11V5Z" /></svg>
          </span>
          {!busy && status.phase === "ready" ? <span className="solomon-update-dot" /> : null}
        </span>
      </button>
      {status.phase === "downloading" ? <div className="solomon-update-progress" role="progressbar"
        aria-label="Downloading solomonh update" aria-valuemin={0} aria-valuemax={100}
        aria-valuenow={percent} aria-valuetext={progressLabel}>
        <span>{progressLabel}</span>
        <div className="solomon-update-progress-track"><span style={{ width: `${percent ?? 0}%` }} /></div>
      </div> : null}
      {message ? <div className="solomon-update-error" role="alert">{message}</div> : null}
    </div>
  );
}
