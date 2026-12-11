import { useEffect, useState } from "react";
import { WebGrants } from "./WebGrants";
import { Select } from "../Select";
import { nativeBindings, serverEndpoint } from "../platform";
import { fetchPermissionDefaults, fileAccessLevels, type PermissionDefaults, webAccessLabels, webAccessLevels, usageAccessLevels, usageAccessLabels } from "../chat/permissionDefaults";

export function AgentPermissions() {
  const [defaults, setDefaults] = useState<PermissionDefaults>();
  const [error, setError] = useState("");
  const [saving, setSaving] = useState(false);
  const [helperAvailable, setHelperAvailable] = useState<boolean>();
  const bridge = nativeBindings()?.ServerBridge;
  const changeFile = bridge?.ChangeAgentFilePermission;
  const changeUsage = bridge?.ChangeAgentUsagePermission;
  const changeBackend = bridge?.ChangeIsolationBackend;
  const [backends, setBackends] = useState<{name: string; available: boolean}[]>([]);
  useEffect(() => { void serverEndpoint("/__solomon/agent-permissions/backends").then((url) => fetch(url)).then((r) => r.json()).then(setBackends).catch(() => {}); }, []);
  const changeWeb = bridge?.ChangeAgentWebPermission;
  const checkHelper = bridge?.AgentPermissionHelperAvailable;

  useEffect(() => {
    if (!checkHelper) return;
    let active = true;
    function refreshHelper() {
      void checkHelper?.().then((available) => {
        if (active) setHelperAvailable(available);
      }).catch(() => {
        if (active) setHelperAvailable(false);
      });
    }
    refreshHelper();
    window.addEventListener("focus", refreshHelper);
    return () => {
      active = false;
      window.removeEventListener("focus", refreshHelper);
    };
  }, [checkHelper]);

  useEffect(() => {
    const controller = new AbortController();
    void fetchPermissionDefaults(controller.signal).then((data) => {
      if (!controller.signal.aborted) setDefaults(data);
    }).catch(() => {
      if (!controller.signal.aborted) setError("Could not load permission defaults.");
    });
    return () => controller.abort();
  }, []);

  async function change(category: "Files" | "Web" | "Usage", access: string, target: "default" | "maximum") {
    const changePermission = category === "Files" ? changeFile : category === "Web" ? changeWeb : changeUsage;
    if (!changePermission || saving) return;
    setSaving(true);
    setError("");
    try {
      await changePermission(access, target);
      setDefaults(await fetchPermissionDefaults(AbortSignal.timeout(10000)));
    } catch (reason) {
      setError(reason instanceof Error ? reason.message : String(reason));
    } finally {
      setSaving(false);
    }
  }

  if (!defaults) return error ? <p role="alert">{error}</p> : <p role="status">Loading permission defaults…</p>;

  const options = fileAccessLevels.map((value) => ({
    value,
    label: { none: "No access", workspace: "Workspace", user: "User", system: "System" }[value],
  }));
  const disabled = (checkHelper !== undefined && helperAvailable !== true) || saving;
  const groups = [
    { category: "Files", options, value: defaults.files, maximum: defaults.maxFiles, available: Boolean(changeFile) },
    { category: "Web", options: webAccessLevels.map((value) => ({ value, label: webAccessLabels[value] })),
      value: defaults.web, maximum: defaults.maxWeb, available: Boolean(changeWeb) },
    { category: "Usage", options: usageAccessLevels.map((value) => ({ value, label: usageAccessLabels[value] })), value: defaults.usage, maximum: defaults.maxUsage, available: Boolean(changeUsage) },
  ] as const;
  return (
    <div aria-busy={saving}>
      {groups.map(({ category, options, value, maximum, available }) => (
        <div className="settings-model-row settings-chat-row settings-agent-permissions-files" key={category}>
          {(["default", "maximum"] as const).map((target) => {
            const label = `${category} ${target}`;
            const id = `agent-${category.toLowerCase()}-${target}`;
            const limit = options.findIndex((option) => option.value === maximum);
            return (
              <div className="settings-agent-permissions-column" key={target}>
                <div className="settings-model-row-copy"><label htmlFor={id}><strong>{label}</strong></label></div>
                <div className="settings-input settings-agent-permissions-select">
                  <Select id={id} label={label} disabled={disabled || !available}
                    value={target === "default" ? value : maximum}
                    options={target === "default" ? options.slice(0, limit + 1) : [...options]}
                    onChange={(next) => void change(category, next, target)} />
                </div>
              </div>
            );
          })}
          {category === "Usage" && <div className="settings-agent-permissions-column">
            <div className="settings-model-row-copy"><label htmlFor="isolation-backend"><strong>Usage backend</strong></label></div>
            <div className="settings-input settings-agent-permissions-select">
              <Select id="isolation-backend" label="Usage backend" value={defaults.backend} disabled={disabled || !changeBackend}
                options={backends.filter((item) => item.available || item.name === defaults.backend).map((item) => ({value: item.name, label: item.name === "internal" ? "Internal" : item.name === "docker" ? "Docker" : "Podman", disabled: !item.available}))}
                onChange={(backend) => { if (!changeBackend) return; setSaving(true); setError(""); void changeBackend(backend).then(() => fetchPermissionDefaults(AbortSignal.timeout(10000))).then(setDefaults).catch((reason) => setError(String(reason))).finally(() => setSaving(false)); }} />
            </div>
          </div>}
          {category === "Web" && defaults.web !== "open" && <WebGrants />}
        </div>
      ))}
      {saving && <p role="status">Waiting for system authorization…</p>}
      {error && <div className="settings-chat-error" role="alert"><p>{error}</p></div>}
      {helperAvailable === false && <p role="status">Agent Permissions changes are unavailable until solomonh is installed.</p>}
      {!changeFile && !changeWeb && <p>Use Solomon Desktop or the administrator terminal to change global Agent Permissions.</p>}
    </div>
  );
}
