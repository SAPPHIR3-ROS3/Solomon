import { useEffect, useState } from "react";
import { nativeBindings } from "../platform";
import { fetchPermissionDefaults, fileAccessLevels, type FileAccessLevel, type PermissionDefaults } from "../chat/permissionDefaults";

export function AgentPermissions() {
  const [defaults, setDefaults] = useState<PermissionDefaults>();
  const [error, setError] = useState("");
  const [saving, setSaving] = useState(false);
  const changePermission = nativeBindings()?.ServerBridge?.ChangeAgentFilePermission;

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

  return (
    <>
      <dl>
        <dt>Files default</dt>
        <dd>
          <select aria-label="Files default" value={defaults.files} disabled={!changePermission || saving}
            onChange={(event) => void change(event.currentTarget.value as FileAccessLevel, "default")}>
            {fileAccessLevels.map((level, index) => (
              <option key={level} value={level} disabled={index > fileAccessLevels.indexOf(defaults.maxFiles)}>{level}</option>
            ))}
          </select>
        </dd>
        <dt>Files maximum</dt>
        <dd>
          <select aria-label="Files maximum" value={defaults.maxFiles} disabled={!changePermission || saving}
            onChange={(event) => void change(event.currentTarget.value as FileAccessLevel, "maximum")}>
            {fileAccessLevels.map((level) => <option key={level} value={level}>{level}</option>)}
          </select>
        </dd>
        <dt>Web</dt>
        <dd>{defaults.web} (not enforced)</dd>
        <dt>Usage</dt>
        <dd>{defaults.usage} (not enforced)</dd>
      </dl>
      {saving && <p role="status">Waiting for system authorization…</p>}
      {error && <p role="alert">{error}</p>}
      {!changePermission && <p>Use Solomon Desktop or the administrator terminal to change Files permissions.</p>}
    </>
  );
}
