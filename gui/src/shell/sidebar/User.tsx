import { type FormEvent, useEffect, useRef, useState } from "react";
import { cacheUserName, saveUserName } from "../../projects/projects";
import { HelperUpdateButton } from "../HelperUpdateButton";
import { UpdateButton } from "../UpdateButton";
import type { AppUpdate } from "../useAppUpdate";
import { useHelperUpdate } from "../useHelperUpdate";
import { CloseIcon, SettingsIcon } from "./elements";

type UserProps = {
  appUpdate: AppUpdate;
  name: string;
  onName: (name: string) => void;
  onOpenSettings: () => void;
};

export function User({ appUpdate, name, onName, onOpenSettings }: UserProps) {
  const helperUpdate = useHelperUpdate();
  const [draft, setDraft] = useState("");
  const [isEditing, setIsEditing] = useState(false);
  const [isSaving, setIsSaving] = useState(false);
  const [error, setError] = useState("");
  const inputRef = useRef<HTMLInputElement>(null);

  useEffect(() => {
    if (!isEditing) return;
    inputRef.current?.focus();
    inputRef.current?.select();
  }, [isEditing]);

  function beginEdit() {
    setDraft(name);
    setError("");
    setIsEditing(true);
  }

  function cancelEdit() {
    if (isSaving) return;
    setIsEditing(false);
    setDraft(name);
    setError("");
  }

  async function submitEdit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setIsSaving(true);
    setError("");
    try {
      const saved = (await saveUserName(draft.trim())).trim();
      cacheUserName(saved);
      onName(saved);
      setIsEditing(false);
    } catch {
      setError("Could not save the name. Try again.");
    } finally {
      setIsSaving(false);
    }
  }

  return (
    <div className={`side-panel-user${isEditing ? " is-editing" : ""}`}>
      {isEditing ? (
        <form className="side-panel-user-edit" onSubmit={submitEdit}>
          <input
            aria-label="User name"
            autoComplete="name"
            className="side-panel-user-name-input"
            disabled={isSaving}
            onChange={(event) => setDraft(event.target.value)}
            onKeyDown={(event) => {
              if (event.key === "Escape") cancelEdit();
            }}
            ref={inputRef}
            value={draft}
          />
          <button
            aria-label="Cancel editing user name"
            className="side-panel-user-cancel"
            disabled={isSaving}
            onClick={cancelEdit}
            title="Cancel"
            type="button"
          >
            <CloseIcon />
          </button>
        </form>
      ) : (
        <>
          <button className="side-panel-user-name" onDoubleClick={beginEdit} title="Double-click to edit" type="button">
            {name || "User"}
          </button>
          <UpdateButton update={appUpdate} />
          {/* An app update installs the helper too. */}
          {!appUpdate.status || appUpdate.status.phase === "idle" ? <HelperUpdateButton update={helperUpdate} /> : null}
          <button aria-label="User settings" className="side-panel-user-settings" onClick={onOpenSettings} title="User settings" type="button">
            <SettingsIcon />
          </button>
        </>
      )}
      {error ? <span className="side-panel-user-error" role="status">{error}</span> : null}
    </div>
  );
}
