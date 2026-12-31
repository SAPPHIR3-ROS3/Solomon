import { useEffect, useState } from "react";
import { fetchModelCatalog } from "../projects/models";
import { Select } from "../Select";
import { setAdvancedSetting, useGUIChatPreferencesState } from "../settings/chatPreferences";
import { fetchStatus, readChatsNow, type Meaning, type Status } from "./api";

const POLL_MS = 5000;
const BATCH = 10;
const PACES = [1, 2, 4, 6, 10, 20, 30, 60];

export function Progress({ onSaved, onError }: { onSaved: () => void; onError: (error: unknown) => void }) {
  const preferences = useGUIChatPreferencesState();
  const [status, setStatus] = useState<Status | null>(null);
  const saved = status?.saved;
  const [models, setModels] = useState<string[]>([]);
  const model = String(preferences.advanced["memory.model"] || "chat");
  useEffect(() => {
    void fetchModelCatalog().then(({ providers }) => setModels(providers.flatMap(group =>
      group.models.filter(name => !group.disabled.includes(name)).map(name => group.provider + "/" + name)
    ))).catch(onError);
  }, [onError]);

  useEffect(() => {
    let cancelled = false;
    const load = () => fetchStatus().then(next => { if (!cancelled) setStatus(next); }, () => {});
    void load();
    const timer = window.setInterval(load, POLL_MS);
    return () => { cancelled = true; window.clearInterval(timer); };
  }, []);
  useEffect(() => { if (saved !== undefined) onSaved(); }, [onSaved, saved]);

  if (!status) return null;
  const total = status.read + status.remaining;
  const enabled = preferences.advanced["memory.capture"] === true;
  const pace = Number(preferences.advanced["memory.chats_per_hour"] ?? 2);
  const busy = !preferences.ready || preferences.saving;
  const change = (key: string, value: number | boolean | string) => void setAdvancedSetting(key, value).catch(onError);
  const readNow = (chats: number) => void readChatsNow(chats).then(setStatus, onError);
  return (
    <section aria-label="Reading progress" className="memory-progress">
      <div className="memory-progress-copy">
        <strong>{status.read} of {total} chats read</strong>
        <span>{describe(status, enabled)}</span>
        {!enabled && <span>Enable automatic memories to read completed chats. This uses the selected provider’s quota.</span>}
        {preferences.advanced["memory.search_by_meaning"] !== true && (!status.search_by_meaning || status.search_by_meaning.state === "off") &&
          <span>Search by meaning is off. Enable it in Settings → Chat to download the optional 310 MB model.</span>}
        {status.problem ? <span className="memory-error">{status.problem}</span> : null}
        {status.search_by_meaning ? <MeaningStatus meaning={status.search_by_meaning} /> : null}
      </div>
      <progress aria-label="Chats read" max={Math.max(total, 1)} value={status.read} />
      <div className="memory-progress-controls">
        <label className="settings-input memory-pace"><span>Chats per hour</span>
          <Select label="Chats per hour" disabled={busy} value={String(pace)} onChange={value => change("memory.chats_per_hour", Number(value))}
            options={[...new Set([...PACES, pace])].sort((a, b) => a - b).map(value => ({ value: String(value), label: String(value) }))} />
        </label>
        <label className="settings-input memory-pace memory-model"><span>Reading model</span>
          <Select label="Reading model" disabled={busy} value={model} onChange={value => change("memory.model", value)}
            options={[...new Set(["chat", ...models, model])].map(value => ({ value, label: value === "chat" ? "Each chat’s model" : value }))} />
        </label>
        <button className="customization-rule-save" disabled={busy} onClick={() => change("memory.capture", !enabled)} type="button">{enabled ? "Pause" : total ? "Resume" : "Enable"}</button>
        {status.urgent
          ? <button className="customization-rule-save" onClick={() => readNow(0)} type="button">Stop reading now ({status.urgent} left)</button>
          : <button className="customization-rule-save" disabled={!status.remaining} onClick={() => readNow(BATCH)} title="Ignores the pace and the quota limits" type="button">Read {Math.min(BATCH, status.remaining || BATCH)} now</button>}
      </div>
    </section>
  );
}

function MeaningStatus({ meaning }: { meaning: Meaning }) {
  if (meaning.state === "failed") return <span className="memory-error">Search by meaning is not available: {meaning.problem}</span>;
  if (meaning.state === "downloading") return <span>Search by meaning: downloading the model, {meaning.percent ?? 0}%</span>;
  if (meaning.state === "indexing") return <span>Search by meaning: {meaning.missing} memories to index</span>;
  return meaning.state === "ready" ? <span>Search by meaning is on</span> : null;
}

function describe(status: Status, enabled: boolean) {
  const parts = [];
  if (status.reading) parts.push(`Reading ${status.reading}`);
  else if (!enabled) parts.push("Paused");
  else if (!status.remaining) parts.push("Up to date");
  else if (status.next_at) parts.push(`Next chat at ${new Date(status.next_at).toLocaleTimeString([], { hour: "2-digit", minute: "2-digit" })}`);
  else if (status.waiting) parts.push(`Waiting: ${status.waiting}`);
  if (enabled && status.remaining) parts.push(`about ${status.hours_left} hours left`);
  if (status.failed) parts.push(`${status.failed} failed`);
  if (status.skipped) parts.push(`${status.skipped} too short`);
  return parts.join(" · ");
}
