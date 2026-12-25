import { useState } from "react";
import { confirmDialog } from "../shell/surfaces/store";
import { initialClient, nativeBindings } from "../platform";

export const restartServicesSearchText = "Advanced Restart services force daemon helper solomonh password administrator";

export function RestartServicesSetting() {
  const desktop = initialClient().surface === "desktop";
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [done, setDone] = useState(false);
  async function restart() {
    const bridge = nativeBindings()?.ServerBridge;
    if (!bridge?.RestartServices) { setError("Restarting services requires the updated desktop app."); return; }
    if (!await confirmDialog({ title: "Restart all services?", message: "Running agents and terminals are interrupted.", confirmLabel: "Restart", danger: true })) return;
    setBusy(true); setError(""); setDone(false);
    try {
      await bridge.RestartServices();
      setDone(true);
    } catch (reason) {
      setError(reason instanceof Error ? reason.message : String(reason || "Unable to restart services"));
    } finally { setBusy(false); }
  }
  return <div className="settings-model-row settings-dev-header">
    <div className="settings-model-row-copy">
      <strong>Restart services</strong>
      <small>{desktop ? "Force restart the daemon and the Agent Permissions helper service. Requires system authorization." : "Open the desktop app to restart services."}</small>
      {done ? <small aria-live="polite">Services restarted.</small> : null}
      {error ? <small className="settings-dev-error" role="alert">{error}</small> : null}
    </div>
    <button className="settings-dev-apply" disabled={!desktop || busy} onClick={() => void restart()} type="button">{busy ? "Restarting…" : "Restart"}</button>
  </div>;
}
