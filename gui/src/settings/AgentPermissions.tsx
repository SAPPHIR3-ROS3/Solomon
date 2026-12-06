import { useEffect, useState } from "react";
import { WebGrants } from "./WebGrants";
import { Select } from "../Select";
import { nativeBindings } from "../platform";
import { fetchPermissionDefaults, fileAccessLevels, type PermissionDefaults, webAccessLabels, webAccessLevels } from "../chat/permissionDefaults";

export function AgentPermissions() {
  const [defaults, setDefaults] = useState<PermissionDefaults>();
  const [error, setError] = useState("");
  const [saving, setSaving] = useState(false);
  const [helperAvailable, setHelperAvailable] = useState<boolean>();
  const bridge = nativeBindings()?.ServerBridge;
  const changeFile = bridge?.ChangeAgentFilePermission;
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

  async function change(category: "Files" | "Web", access: string, target: "default" | "maximum") {
    const changePermission = category === "Files" ? changeFile : changeWeb;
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
          {category === "Web" && defaults.web !== "open" && <WebGrants />}
        </div>
      ))}
      <div className="settings-model-row settings-chat-row">
        <div className="settings-model-row-copy"><strong>Usage</strong></div>
        <span>{defaults.usage} (not enforced)</span>
      </div>
      {saving && <p role="status">Waiting for system authorization…</p>}
      {error && <div className="settings-chat-error" role="alert"><p>{error}</p></div>}
      {helperAvailable === false && <p role="status">Agent Permissions changes are unavailable until solomonh is installed.</p>}
      {!changeFile && !changeWeb && <p>Use Solomon Desktop or the administrator terminal to change global Agent Permissions.</p>}
    </div>
  );
}
