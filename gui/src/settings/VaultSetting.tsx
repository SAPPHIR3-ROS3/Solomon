import { useCallback, useEffect, useState } from "react";
import { confirmDialog } from "../shell/surfaces/store";
import { serverEndpoint } from "../platform";

export const vaultSearchText = "Advanced Vault secrets master password lock unlock export import backup keys solomonh";

type VaultStatus = { available: boolean; error?: string; locked: boolean; password: boolean; keys: string[]; addresses?: Record<string, string>; problems?: Record<string, string> };
type Form = "" | "unlock" | "password" | "remove" | "export" | "import";

async function vaultRequest<T>(path: string, method = "GET", body?: unknown): Promise<T> {
  const response = await fetch(await serverEndpoint(`/__solomon/vault${path}`), {
    method, headers: body === undefined ? undefined : { "Content-Type": "application/json" },
    body: body === undefined ? undefined : JSON.stringify(body),
  });
  const payload = await response.json().catch(() => ({}));
  if (!response.ok) throw new Error(payload.error || `Vault request failed (${response.status})`);
  return payload as T;
}

function bytesToBase64(bytes: Uint8Array): string {
  let binary = "";
  bytes.forEach(byte => { binary += String.fromCharCode(byte); });
  return btoa(binary);
}

/** Manages the solomonh secrets vault. Secret values are never shown. */
export function VaultSetting() {
  const [status, setStatus] = useState<VaultStatus | null>(null);
  const [form, setForm] = useState<Form>("");
  const [fields, setFields] = useState<Record<string, string>>({});
  const [file, setFile] = useState<File | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const [failure, setFailure] = useState("");
  const refresh = useCallback(() => vaultRequest<VaultStatus>("").then(next => { setStatus(next); setFailure(""); }).catch(reason => { setStatus(null); setFailure(reason instanceof Error ? reason.message : String(reason)); }), []);
  useEffect(() => { void refresh(); }, [refresh]);

  function open(next: Form) { setForm(next); setFields({}); setFile(null); setError(""); setNotice(""); }
  async function run(action: () => Promise<string>) {
    setBusy(true); setError(""); setNotice("");
    try { setNotice(await action()); setForm(""); setFields({}); setFile(null); await refresh(); }
    catch (reason) { setError(reason instanceof Error ? reason.message : String(reason)); }
    finally { setBusy(false); }
  }
  async function deleteKey(key: string) {
    if (!await confirmDialog({ title: "Delete this secret?", message: `This permanently removes ${key} from the vault.`, confirmLabel: "Delete", danger: true })) return;
    await run(async () => { await vaultRequest(`/keys?key=${encodeURIComponent(key)}`, "DELETE"); return `Deleted ${key}.`; });
  }
  const field = (name: string, label: string) => <label className="settings-vault-field">
    <span>{label}</span>
    <input autoComplete="off" disabled={busy} onChange={event => setFields(current => ({ ...current, [name]: event.target.value }))} type="password" value={fields[name] ?? ""} />
  </label>;
  const repeatMatches = (name: string) => (fields[name] ?? "") !== "" && fields[name] === fields[`${name}Repeat`];

  async function submit() {
    switch (form) {
      case "unlock":
        return run(async () => { await vaultRequest("/unlock", "POST", { password: fields.password ?? "" }); return "Vault unlocked."; });
      case "password":
      case "remove":
        return run(async () => {
          await vaultRequest("/password", "POST", { current: fields.current ?? "", next: form === "remove" ? "" : fields.next ?? "" });
          return form === "remove" ? "Master password removed." : "Master password set.";
        });
      case "export":
        return run(async () => {
          const result = await vaultRequest<{ data: string }>("/export", "POST", { master: fields.master ?? "", backup: fields.backup ?? "" });
          const link = document.createElement("a");
          link.href = `data:application/json;base64,${result.data}`;
          link.download = "solomon-vault-backup.vault";
          link.click();
          return "Encrypted backup downloaded.";
        });
      case "import":
        return run(async () => {
          if (!file) throw new Error("Choose a backup file.");
          const data = bytesToBase64(new Uint8Array(await file.arrayBuffer()));
          await vaultRequest("/import", "POST", { master: fields.master ?? "", backup: fields.backup ?? "", data });
          return "Backup imported.";
        });
    }
  }

  const ready = status?.available === true;
  const valid = form === "unlock" ? !!fields.password
    : form === "password" ? (!status?.password || !!fields.current) && repeatMatches("next")
      : form === "remove" ? !!fields.current
        : form === "export" ? !!fields.master && repeatMatches("backup")
          : form === "import" ? !!fields.master && !!fields.backup && !!file : false;
  const problem = failure || (status && !ready ? status.error || "The vault service does not answer." : "");
  const state = !status && !failure ? "Loading…" : !ready ? "Unavailable" : status.locked ? "Locked" : status.password ? "Unlocked · master password" : "Unlocked · no master password";

  return <div className="settings-vault">
    <div className="settings-model-row settings-dev-header">
      <div className="settings-model-row-copy">
        <div className="settings-dev-heading"><strong>Vault</strong><span className={`settings-dev-state${ready && !status?.locked ? " is-live" : ""}`}>{state}</span></div>
        <small>{problem ? "New keys and sign-ins need the vault: Solomon never writes them to its settings file." : "Secrets kept by solomonh, encrypted and readable only by the Solomon daemon. Values are never shown here."}</small>
        {problem ? <small className="settings-dev-error">{problem}</small> : null}
        {notice ? <small aria-live="polite">{notice}</small> : null}
        {error ? <small className="settings-dev-error" role="alert">{error}</small> : null}
      </div>
    </div>
    {status && !ready ? <div className="settings-vault-actions">
      <button className="settings-dev-apply" disabled={busy} onClick={() => void run(async () => { await vaultRequest("/repair", "POST"); return "Vault available."; })} type="button">{busy ? "Repairing…" : "Repair vault"}</button>
    </div> : null}
    {ready ? <div className="settings-vault-actions">
      {status.locked
        ? <button className="settings-dev-apply" disabled={busy} onClick={() => open("unlock")} type="button">Unlock</button>
        : status.password ? <button className="settings-dev-apply" disabled={busy} onClick={() => void run(async () => { await vaultRequest("/lock", "POST"); return "Vault locked."; })} type="button">Lock</button> : null}
      <button className="settings-dev-apply" disabled={busy || status.locked} onClick={() => open("password")} type="button">{status.password ? "Change master password" : "Set master password"}</button>
      {status.password ? <button className="settings-dev-apply" disabled={busy || status.locked} onClick={() => open("remove")} type="button">Remove master password</button> : null}
      <button className="settings-dev-apply" disabled={busy || status.locked || !status.password} onClick={() => open("export")} title={status.password ? undefined : "Export needs a master password"} type="button">Export backup</button>
      <button className="settings-dev-apply" disabled={busy || status.locked || !status.password} onClick={() => open("import")} title={status.password ? undefined : "Import needs a master password"} type="button">Import backup</button>
    </div> : null}
    {form ? <form className="settings-vault-form" onSubmit={event => { event.preventDefault(); if (valid) void submit(); }}>
      {form === "unlock" ? field("password", "Master password") : null}
      {form === "password" ? <>
        {status?.password ? field("current", "Current master password") : null}
        {field("next", "New master password")}
        {field("nextRepeat", "Repeat new master password")}
        <small>The system asks for administrator consent before the change.</small>
      </> : null}
      {form === "remove" ? <>{field("current", "Current master password")}<small>The system asks for administrator consent before the change.</small></> : null}
      {form === "export" ? <>{field("master", "Master password")}{field("backup", "Backup password")}{field("backupRepeat", "Repeat backup password")}</> : null}
      {form === "import" ? <>
        <label className="settings-vault-field"><span>Backup file</span><input disabled={busy} onChange={event => setFile(event.target.files?.[0] ?? null)} type="file" /></label>
        {field("master", "Master password")}{field("backup", "Backup password")}
      </> : null}
      <div className="settings-vault-actions">
        <button className="settings-dev-apply" disabled={busy || !valid} type="submit">{busy ? "Working…" : "Confirm"}</button>
        <button className="settings-dev-browse" disabled={busy} onClick={() => open("")} type="button">Cancel</button>
      </div>
    </form> : null}
    {ready ? Object.entries(status.problems ?? {}).map(([name, reason]) => <small key={name} role="alert">{name}: {reason}</small>) : null}
    {ready && !status.locked ? <ul className="settings-vault-keys" aria-label="Stored secrets">
      {status.keys.length === 0 ? <li><small>No stored secrets.</small></li> : status.keys.map(key => <li key={key}>
        <span><code>{key}</code>{status.addresses?.[key] ? <small> → {status.addresses[key]}</small> : null}</span>
        <button aria-label={`Delete ${key}`} className="settings-dev-browse" disabled={busy} onClick={() => void deleteKey(key)} type="button">Delete</button>
      </li>)}
    </ul> : null}
  </div>;
}
