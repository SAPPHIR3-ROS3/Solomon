import { useEffect, useId, useRef, useState } from "react";
import { fetchPermissionDefaults, fileAccessLevels, usageAccessLevels, webAccessLevels, type FileAccessLevel, type WebAccessLevel, type UsageAccessLevel } from "./permissionDefaults";
import "./permissions.css";

const fileLevels = [
  { label: "No access", description: "Only files attached to the chat.", icon: "M7 3h7l5 5v11a2 2 0 0 1-2 2H7a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2Zm7 0v5h5M2.5 2.5l19 19m0-19L2.5 21.5" },
  { label: "Workspace", description: "Only the project or selected worktree.", icon: "M3 7a2 2 0 0 1 2-2h5l2 2h7a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2Z" },
  { label: "User", description: "Includes your home directory.", icon: "M3 7a2 2 0 0 1 2-2h5l2 2h7a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2ZM8 16.6V12.2L12 9.2l4 3v4.4Z" },
  { label: "System", description: "Follows your account permissions.", icon: "M6 3.5h12a1.5 1.5 0 0 1 1.5 1.5v14a1.5 1.5 0 0 1-1.5 1.5H6a1.5 1.5 0 0 1-1.5-1.5V5A1.5 1.5 0 0 1 6 3.5M17 10.5a5 5 0 1 1-10 0 5 5 0 0 1 10 0M13.6 10.5a1.6 1.6 0 1 1-3.2 0 1.6 1.6 0 0 1 3.2 0M12.8 11.9 16.2 17.5" },
];

const webLevels = [
  { label: "No access", description: "Block web searches and site visits.", icon: "M3 12h18M12 3a9 9 0 1 0 0 18 9 9 0 0 0 0-18Zm0 0a16 16 0 0 1 0 18m0-18a16 16 0 0 0 0 18M2.5 2.5l19 19m0-19L2.5 21.5" },
  { label: "Ask first", description: "Ask before every new navigation.", icon: "M4 4h16v13H9l-5 4V4Zm5 5a3 3 0 0 1 6 0c0 2-3 2-3 4m0 2v.1" },
  { label: "Ask for new links", description: "Ask when no approved link or section covers the destination.", icon: "M12 22s8-4 8-11V5l-8-3-8 3v6c0 7 8 11 8 11Zm-4-10 3 3 5-6" },
  { label: "Open web", description: "Browse web normally. Explicit blocks still apply.", icon: "M3 12h18M12 3a9 9 0 1 0 0 18 9 9 0 0 0 0-18Zm0 0a16 16 0 0 1 0 18m0-18a16 16 0 0 0 0 18" },
];

const sandboxLevels = [
  { label: "Read only", description: "Block edits and shell commands.", icon: "M5 5l14 14m0-14L5 19" },
  { label: "Ask first", description: "Ask before editing files or running commands.", icon: "m12 3 8 4v10l-8 4-8-4V7Zm-8 4 8 4 8-4m-8 4v10" },
  { label: "Ask for execution", description: "Allow edits and commands in the sandbox. Ask before running on the host.", icon: "M12 22s8-4 8-11V5l-8-3-8 3v6c0 7 8 11 8 11Zm-3-12a3 3 0 1 1 5 2c-1 1-2 1-2 3m0 2v.1" },
  { label: "Full access", description: "Allow edits and commands without asking, within the Files and Web limits.", icon: "M3 4h18v13H3Zm5 17h8m-4-4v4" },
];

function PermissionLevels({ label, levels, selected, maximum, disabled, onSelect, onHover, onFocus }: {
  label: string;
  levels: typeof fileLevels;
  selected: number;
  maximum?: number;
  disabled?: boolean;
  onSelect?: (index: number) => void;
  onHover?: (index?: number) => void;
  onFocus?: (index?: number) => void;
}) {
  return (
    <dd className="composer-permission-levels" role="group" aria-label={label}
      aria-disabled={onSelect ? undefined : true}>
      {levels.map((level, index) => (
        <button key={level.label} type="button" aria-label={level.label}
          aria-pressed={selected === index} disabled={disabled || maximum === undefined || index > maximum}
          title={onSelect ? undefined : level.label}
          onPointerEnter={() => onHover?.(index)} onPointerLeave={() => onHover?.()}
          onFocus={() => onFocus?.(index)} onBlur={() => onFocus?.()}
          onClick={onSelect ? () => onSelect(index) : undefined}>
          <svg aria-hidden="true" viewBox="0 0 24 24"><path d={level.icon} /></svg>
        </button>
      ))}
    </dd>
  );
}

export function PermissionsControl({ open, onOpenChange, value, onChange, webValue, onWebChange, usageValue, onUsageChange, disabled }: {
  open: boolean;
  value?: FileAccessLevel;
  disabled?: boolean;
  onChange: (access: FileAccessLevel) => void;
  onOpenChange: (open: boolean) => void;
  usageValue?: UsageAccessLevel;
  onUsageChange: (access: UsageAccessLevel) => void;
  webValue?: WebAccessLevel;
  onWebChange: (access: WebAccessLevel) => void;
}) {
  const panelID = useId();
  const control = useRef<HTMLDivElement>(null);
  const trigger = useRef<HTMLButtonElement>(null);
  const [defaultLevel, setDefaultLevel] = useState(1);
  const [maxLevel, setMaxLevel] = useState<number>();
  const [hoveredFileLevel, setHoveredFileLevel] = useState<number>();
  const [focusedFileLevel, setFocusedFileLevel] = useState<number>();
  const selectedLevel = value === undefined ? defaultLevel : fileAccessLevels.indexOf(value);
  const fileLevel = maxLevel !== undefined && selectedLevel > maxLevel ? maxLevel : selectedLevel;
  const previewFileLevel = hoveredFileLevel ?? focusedFileLevel ?? fileLevel;
  const [defaultWeb, setDefaultWeb] = useState(1);
  const [maxWeb, setMaxWeb] = useState<number>();
  const [previewWeb, setPreviewWeb] = useState<number>();
  const requestedWeb = webValue === undefined ? defaultWeb : webAccessLevels.indexOf(webValue);
  const webLevel = maxWeb !== undefined && requestedWeb > maxWeb ? maxWeb : requestedWeb;
  const [defaultUsage, setSandboxLevel] = useState(2);
  const [maxUsage, setMaxUsage] = useState<number>();
  const [previewUsage, setPreviewUsage] = useState<number>();
  const requestedUsage = usageValue === undefined ? defaultUsage : usageAccessLevels.indexOf(usageValue);
  const sandboxLevel = maxUsage === undefined ? requestedUsage : Math.min(requestedUsage, maxUsage);

  useEffect(() => {
    const controller = new AbortController();
    void fetchPermissionDefaults(controller.signal).then((defaults) => {
      if (controller.signal.aborted) return;
      const files = fileAccessLevels.indexOf(defaults.files);
      const web = webAccessLevels.indexOf(defaults.web);
      const usage = usageAccessLevels.indexOf(defaults.usage);
      if (files >= 0) setDefaultLevel(files);
      const limit = fileAccessLevels.indexOf(defaults.maxFiles);
      if (limit >= 0) setMaxLevel(limit);
      if (web >= 0) setDefaultWeb(web);
      const webLimit = webAccessLevels.indexOf(defaults.maxWeb);
      if (webLimit >= 0) setMaxWeb(webLimit);
      if (usage >= 0) setSandboxLevel(usage);
      const usageLimit = usageAccessLevels.indexOf(defaults.maxUsage);
      if (usageLimit >= 0) setMaxUsage(usageLimit);
    }).catch(() => {});
    return () => controller.abort();
  }, [open]);

  useEffect(() => {
    if (!open) {
      setHoveredFileLevel(undefined);
      setFocusedFileLevel(undefined);
      setPreviewWeb(undefined);
      return;
    }
    function closeOutside(event: PointerEvent) {
      if (!control.current?.contains(event.target as Node)) onOpenChange(false);
    }
    function closeOnEscape(event: KeyboardEvent) {
      if (event.key !== "Escape") return;
      onOpenChange(false);
      trigger.current?.focus();
    }
    document.addEventListener("pointerdown", closeOutside);
    document.addEventListener("keydown", closeOnEscape);
    return () => {
      document.removeEventListener("pointerdown", closeOutside);
      document.removeEventListener("keydown", closeOnEscape);
    };
  }, [open, onOpenChange]);

  return (
    <div className="composer-permissions" ref={control}>
      <button aria-controls={open ? panelID : undefined} aria-expanded={open}
        aria-label={`Access. Files, ${fileLevels[fileLevel].label}. Web, ${webLevels[webLevel].label}. Usage, ${sandboxLevels[sandboxLevel].label}.`}
        className="welcome-reasoning-label composer-permissions-trigger" onClick={() => onOpenChange(!open)}
        ref={trigger} type="button">
        <svg aria-hidden="true" viewBox="0 0 24 24"><path d={fileLevels[fileLevel].icon} /></svg>
        <svg aria-hidden="true" viewBox="0 0 24 24"><path d={webLevels[webLevel].icon} /></svg>
        <svg aria-hidden="true" viewBox="0 0 24 24"><path d={sandboxLevels[sandboxLevel].icon} /></svg>
      </button>
      {open ? (
        <section aria-label="Agent permission" className="welcome-reasoning-popover composer-permissions-panel" id={panelID}>
          <header>Agent permission</header>
          <dl>
            <div className="composer-permission-heading">
              <dt>Files</dt>
              <strong>{fileLevels[previewFileLevel].label}</strong>
            </div>
            <PermissionLevels label="File access" levels={fileLevels} selected={fileLevel}
              maximum={maxLevel} disabled={disabled} onSelect={(index) => onChange(fileAccessLevels[index])}
              onHover={setHoveredFileLevel} onFocus={setFocusedFileLevel} />
            <dd className="composer-permission-descriptions">
              {fileLevels.map((level, index) => (
                <small key={level.label} aria-hidden={index !== previewFileLevel}>{level.description}</small>
              ))}
            </dd>
            <div className="composer-permission-heading">
              <dt>Web</dt>
              <strong>{webLevels[previewWeb ?? webLevel].label}</strong>
            </div>
            <PermissionLevels label="Web access" levels={webLevels} selected={webLevel} maximum={maxWeb} disabled={disabled}
              onSelect={(index) => onWebChange(webAccessLevels[index])}
              onHover={setPreviewWeb} onFocus={setPreviewWeb} />
            <dd className="composer-permission-descriptions">
              {webLevels.map((level, index) => (
                <small key={level.label} aria-hidden={index !== (previewWeb ?? webLevel)}>{level.description}</small>
              ))}
            </dd>
            <div className="composer-permission-heading">
              <dt>Usage</dt>
              <strong>{sandboxLevels[previewUsage ?? sandboxLevel].label}</strong>
            </div>
            <PermissionLevels label="Usage" levels={sandboxLevels} selected={sandboxLevel} maximum={maxUsage} disabled={disabled}
              onSelect={(index) => onUsageChange(usageAccessLevels[index])} onHover={setPreviewUsage} onFocus={setPreviewUsage} />
            <dd className="composer-permission-descriptions">
              {sandboxLevels.map((level, index) => (
                <small key={level.label} aria-hidden={index !== (previewUsage ?? sandboxLevel)}>{level.description}</small>
              ))}
            </dd>
          </dl>
        </section>
      ) : null}
    </div>
  );
}
