import { useState } from "react";
import { AutoSaveSetting } from "./AutoSaveSetting";
import { setAdvancedSetting, useGUIChatPreferencesState } from "./chatPreferences";

const channel = {
  id: "update-channel",
  label: "Update channel",
  description: "stable follows the regular releases. nightly follows the first build of each day and switches to it as soon as no chat or terminal is active. Going back to stable keeps the installed build until a newer stable release.",
};
const toggles = [
  { id: "auto-update", key: "autoupdate", label: "Auto update", description: "Download new versions of the selected channel in the background. Local development builds are never replaced automatically." },
  { id: "auto-upgrade", key: "autoupgrade", label: "Auto upgrade", description: "Install the downloaded version and restart when no chat or terminal is active. Requires Auto update." },
];

const matches = (query: string, label: string, description: string) => `General Updates ${label} ${description}`.toLowerCase().includes(query.trim().toLowerCase());

export function updateSettingsMatch(query: string) {
  return [channel, ...toggles].some(({ label, description }) => matches(query, label, description));
}

const saveChannel = (value: string) => setAdvancedSetting("update_channel", value);

export function UpdateSettings({ query }: { query: string }) {
  const preferences = useGUIChatPreferencesState();
  const [saving, setSaving] = useState(false);
  const autoUpdate = preferences.advanced.autoupdate === true;
  const change = (key: string, enabled: boolean) => {
    setSaving(true);
    void setAdvancedSetting(key, enabled).catch(() => {}).finally(() => setSaving(false));
  };
  return <>
    {matches(query, channel.label, channel.description) ? <AutoSaveSetting {...channel} options={["stable", "nightly"]}
      saved={String(preferences.advanced.update_channel ?? "stable")} save={saveChannel} /> : null}
    {toggles.filter(({ label, description }) => matches(query, label, description)).map(({ id, key, label, description }) => {
      const available = key === "autoupdate" || autoUpdate;
      const enabled = available && preferences.advanced[key] === true;
      return <div className="settings-model-row" key={id}>
        <div className="settings-model-row-copy">
          <strong id={`${id}-label`}>{label}</strong>
          <small id={`${id}-description`}>{description}</small>
        </div>
        <button aria-checked={enabled} aria-describedby={`${id}-description`} aria-labelledby={`${id}-label`}
          className={`settings-model-toggle${enabled ? " is-enabled" : ""}`} disabled={!preferences.ready || saving || !available}
          onClick={() => change(key, !enabled)} role="switch" type="button"><span /></button>
      </div>;
    })}
  </>;
}
