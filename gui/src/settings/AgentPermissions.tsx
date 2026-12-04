import { useEffect, useState } from "react";
import { Select } from "../Select";
import { nativeBindings } from "../platform";
import { fetchPermissionDefaults, fileAccessLevels, type FileAccessLevel, type PermissionDefaults } from "../chat/permissionDefaults";

export function AgentPermissions() {
  const [defaults, setDefaults] = useState<PermissionDefaults>();
  const [error, setError] = useState("");
  const [saving, setSaving] = useState(false);
  const [helperAvailable, setHelperAvailable] = useState<boolean>();
  const bridge = nativeBindings()?.ServerBridge;
  const changePermission = bridge?.ChangeAgentFilePermission;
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

  async function change(access: FileAccessLevel, target: "default" | "maximum") {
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
  const disabled = !changePermission || (checkHelper !== undefined && helperAvailable !== true) || saving;
  return (
    <div aria-busy={saving}>
      <div className="settings-model-row settings-chat-row settings-agent-permissions-files">
        {(["default", "maximum"] as const).map((target) => {
          const label = target === "default" ? "Files default" : "Files maximum";
          const id = `agent-files-${target}`;
          return (
            <div className="settings-agent-permissions-column" key={target}>
              <div className="settings-model-row-copy"><label htmlFor={id}><strong>{label}</strong></label></div>
              <div className="settings-input settings-agent-permissions-select">
                <Select id={id} label={label} disabled={disabled}
                  value={target === "default" ? defaults.files : defaults.maxFiles}
                  options={target === "default" ? options.slice(0, fileAccessLevels.indexOf(defaults.maxFiles) + 1) : options}
                  onChange={(value) => void change(value as FileAccessLevel, target)} />
              </div>
            </div>
          );
        })}
      </div>
      <div className="settings-model-row settings-chat-row">
        <div className="settings-model-row-copy"><strong>Web</strong></div>
        <span>{defaults.web} (not enforced)</span>
      </div>
      <div className="settings-model-row settings-chat-row">
        <div className="settings-model-row-copy"><strong>Usage</strong></div>
        <span>{defaults.usage} (not enforced)</span>
      </div>
      {saving && <p role="status">Waiting for system authorization…</p>}
      {error && <div className="settings-chat-error" role="alert"><p>{error}</p></div>}
      {helperAvailable === false && <p role="status">Files permissions are unavailable until solomonh is installed.</p>}
      {!changePermission && <p>Use Solomon Desktop or the administrator terminal to change Files permissions.</p>}
    </div>
  );
}
