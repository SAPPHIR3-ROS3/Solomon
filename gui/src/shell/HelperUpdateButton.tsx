import { UpdateControl } from "./UpdateButton";
import { helperUpdateLabel, type HelperUpdate } from "./useHelperUpdate";

export function HelperUpdateButton({ update }: { update: HelperUpdate }) {
  const { status, error, busy, act } = update;
  if (!status || status.phase === "idle" || status.phase === "checking") return null;
  const release = helperUpdateLabel(status);
  const label = status.phase === "ready" ? "Install solomonh update"
    : status.phase === "downloading" ? "Downloading solomonh update…"
    : status.phase === "installing" ? "Waiting for system authorization…"
    : "Download solomonh update";
  const icon = <>
    <svg viewBox="0 0 24 24">
      <path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4M7 10l5 5 5-5M12 15V3" />
    </svg>
    <span className="solomon-update-shield">
      <svg viewBox="0 0 24 24"><path d="M12 2 4 5v6c0 5 3.4 9.4 8 11 4.6-1.6 8-6 8-11V5Z" /></svg>
    </span>
    {!busy && status.phase === "ready" ? <span className="solomon-update-dot" /> : null}
  </>;
  return <UpdateControl label={label} busy={busy} act={act} icon={icon} status={status}
    progressAria="Downloading solomonh update" message={error || status.error}
    title={`${label}${release ? ` (${release})` : ""}\nAgent Permissions helper. Installing requires administrator authorization.`} />;
}
