import type { ChatModel, ChatPermissions } from "./chatTypes";
import type { FileAccessLevel, WebAccessLevel, UsageAccessLevel } from "./permissionDefaults";
import { installWorkspaceDrop } from "./workspaceDrop";
import { fetchProjectAtMentionSuggestions } from "../projects/projects";
import { ReasoningControl } from "./ReasoningControl";
import { PermissionsControl } from "./PermissionsControl";
import { type ReasoningCapability } from "../projects/reasoning";
import { clearSentComposerDraft, composerDraftKey, readComposerDraft, useComposerCanSend, useComposerDraft, useComposerDraftActions } from "./composerDrafts";
import { isSlashCommand, licenseRequest } from "./slashCommands";
import { showLicenses } from "../settings/location";
import { sendProjectCommand } from "./chatClient";
import { notifyError } from "../notifications/store";
import { useEffect, useRef, useState, type ComponentProps, type Ref } from "react";
import { fetchProjectSidebarData, PROJECTS_CHANGED_EVENT, saveFastMode, saveReasoningEffort, normalizeReasoningEffort, type ReasoningEffort } from "../projects/projects";
import { AtMentionInput } from "../home/AtMentionInput";
import { onTerminalClip } from "../terminal-panel/clips";
import type { ComposerImageAttachment, ComposerTerminalClip } from "./composerTypes";
import { ADD_FILE_TO_CHAT_EVENT, type FileChatReference } from "./fileReferences";
import { ModelControl } from "../home/ModelControl";
import { isSelectionSaving, onSelectionChange } from "../projects/selection";

export type ChatComposerProps = {
  "aria-label": string;
  chatModel?: ChatModel;
  className?: string;
  formRef?: Ref<HTMLFormElement>;
  initialMode?: "agent" | "chat";
  initialReasoning?: ReasoningEffort;
  initialFastMode?: boolean;
  isSending?: boolean;
  isStreaming?: boolean;
  mode?: "agent" | "chat";
  modeSwitchPending?: boolean;
  openMenu?: ChatComposerMenu;
  onProviderChange?: (provider: string, model: string) => void;
  onModeChange?: (mode: "agent" | "chat") => void;
  onModelSelect?: (choice: ChatModel) => Promise<void>;
  onModelModeChange?: (change: Pick<ChatModel, "reasoningEffort" | "fastMode">) => Promise<void>;
  onOpenMenuChange?: (menu: ChatComposerMenu) => void;
  permissions?: ChatPermissions;
  onPermissionsChange?: (permissions: ChatPermissions) => Promise<void>;
  onSend?: (content: string, images: ComposerImageAttachment[], clips?: ComposerTerminalClip[], fileAccess?: FileAccessLevel, webAccess?: WebAccessLevel, usageAccess?: UsageAccessLevel) => void | Promise<void>;
  onStopStreaming?: () => void;
  onFastModeChange?: (enabled: boolean) => void;
  onReasoningChange?: (effort: ReasoningEffort) => void;
  projectID?: string;
  resetKey?: unknown;
  suggestion?: string;
  draftKey?: string;
};

export type ChatComposerMenu = "model" | "reasoning" | "permissions" | "notifications" | "quota" | null;

function ComposerDraftInput({ draftKey, ...props }: Pick<ComponentProps<typeof AtMentionInput>, "aria-label" | "onKeyDown" | "projectID" | "suggestion"> & { draftKey: string }) {
  const { text, images, clips } = useComposerDraft(draftKey);
  const { setDraft, setImages, setClips } = useComposerDraftActions(draftKey);
  return <AtMentionInput
    {...props}
    className="welcome-input"
    clips={clips}
    images={images}
    onChange={setDraft}
    onClipsChange={setClips}
    onImagesChange={setImages}
    placeholder="Ask Solomon anything..."
    value={text}
  />;
}

export function ChatComposer({
  "aria-label": ariaLabel,
  chatModel,
  className = "welcome-composer",
  formRef,
  initialFastMode = false,
  initialMode = "agent",
  initialReasoning = "none",
  isSending = false,
  isStreaming = false,
  mode: controlledMode,
  modeSwitchPending = false,
  openMenu: controlledOpenMenu,
  onFastModeChange,
  onModeChange,
  onModelSelect,
  onModelModeChange,
  onProviderChange,
  onOpenMenuChange,
  onReasoningChange,
  permissions,
  onPermissionsChange,
  onSend,
  onStopStreaming,
  projectID,
  resetKey,
  suggestion,
  draftKey,
}: ChatComposerProps) {
  const composerRef = useRef<HTMLFormElement>(null);
  const key = draftKey ?? composerDraftKey(projectID);
  const activeDraftKey = useRef(key);
  activeDraftKey.current = key;
  const { setDraft, setClips } = useComposerDraftActions(key);
  const canSend = useComposerCanSend(key, Boolean(onSend));
  const [draftPermissions, setDraftPermissions] = useState<ChatPermissions>({});
  const { fileAccess, webAccess, usageAccess } = permissions ?? draftPermissions;
  const [savingPermissions, setSavingPermissions] = useState(false);
  const permissionsRequest = useRef(false);
  const [capability, setCapability] = useState<ReasoningCapability>();
  const [defaultReasoning, setReasoning] = useState<ReasoningEffort>(initialReasoning);
  const [defaultFastOn, setFastOn] = useState(initialFastMode);
  const reasoning = chatModel?.reasoningEffort === undefined ? defaultReasoning : normalizeReasoningEffort(chatModel.reasoningEffort);
  const fastOn = chatModel?.fastMode ?? defaultFastOn;
  const [fastModeAvailable, setFastModeAvailable] = useState(false);
  const fastModeRequestRef = useRef(0);
 const reasoningRequestRef = useRef(0);
  const [internalMode, setInternalMode] = useState<"agent" | "chat">(initialMode);
  const [internalOpenMenu, setInternalOpenMenu] = useState<ChatComposerMenu>(null);
  const mode = controlledMode ?? internalMode;
  const openMenu = controlledOpenMenu === undefined ? internalOpenMenu : controlledOpenMenu;

  useEffect(() => {
    const target = composerRef.current;
    if (!target || !projectID) return;
    return installWorkspaceDrop(target, projectID, (reference) => {
      void fetchProjectAtMentionSuggestions(reference.projectID, reference.path).then((suggestions) => {
        if (activeDraftKey.current !== key) return;
        const suggestion = suggestions.find((item) => item.path.replace(/\/$/, "") === reference.path);
        if (!suggestion) throw new Error("This file cannot be added to chat.");
        setDraft((current) => `${current}${current && !/\s$/.test(current) ? " " : ""}${suggestion.tag} `);
        target.querySelector("textarea")?.focus();
      }).catch((error) => notifyError(error instanceof Error ? error.message : "Unable to add file to chat."));
    });
  }, [projectID, key, setDraft]);

  function setOpenMenu(menu: ChatComposerMenu) {
    if (controlledOpenMenu === undefined) setInternalOpenMenu(menu);
    onOpenMenuChange?.(menu);
  }

  useEffect(() => {
    setReasoning(initialReasoning);
  }, [initialReasoning]);

  useEffect(() => {
    setFastOn(initialFastMode);
  }, [initialFastMode]);

  useEffect(() => {
    setInternalMode(initialMode);
  }, [initialMode]);

  useEffect(() => {
    let cancelled = false;
    const loadSelection = () => void fetchProjectSidebarData()
      .then((data) => {
        if (cancelled || isSelectionSaving()) return;
        setReasoning(data.reasoningEffort);
        setFastOn(data.fastMode);
      })
      .catch(() => {
        // The composer remains usable when the daemon is not available yet.
      });
    loadSelection();
    window.addEventListener(PROJECTS_CHANGED_EVENT, loadSelection);
    return () => {
      cancelled = true;
      window.removeEventListener(PROJECTS_CHANGED_EVENT, loadSelection);
    };
  }, []);

  useEffect(() => onSelectionChange((selection) => {
    if (selection.reasoningEffort !== undefined) {
      setReasoning(selection.reasoningEffort);
      onReasoningChange?.(selection.reasoningEffort);
    }
    if (selection.fastMode !== undefined) {
      setFastOn(selection.fastMode);
      onFastModeChange?.(selection.fastMode);
    }
  }), [onReasoningChange, onFastModeChange]);

  useEffect(() => {
    setOpenMenu(null);
  }, [resetKey, key]);

  useEffect(() => {
    return onTerminalClip((clip) => {
      if (!composerRef.current || composerRef.current.closest('[aria-hidden="true"]')) return;
      setClips((current) => current.some((item) => item.tag === clip.tag) ? current.map((item) => item.tag === clip.tag ? clip : item) : [...current, clip]);
      setDraft((current) => {
        if (current.includes(clip.tag)) return current;
        const prefix = current && !/\s$/.test(current) ? " " : "";
        return `${current}${prefix}${clip.tag} `;
      });
    });
  }, [key]);

  useEffect(() => {
    const addReference = (event: Event) => {
      const reference = (event as CustomEvent<FileChatReference>).detail;
      if (reference.projectID !== projectID) return;
      setDraft((current) => `${current}${current && !/\s$/.test(current) ? " " : ""}${reference.tag} `);
      requestAnimationFrame(() => composerRef.current?.querySelector("textarea")?.focus());
    };
    window.addEventListener(ADD_FILE_TO_CHAT_EVENT, addReference);
    return () => window.removeEventListener(ADD_FILE_TO_CHAT_EVENT, addReference);
  }, [projectID, key]);

  function setMode(nextMode: "agent" | "chat") {
    setInternalMode(nextMode);
    onModeChange?.(nextMode);
  }

  function updateFastMode(nextFastOn: boolean) {
    if (onModelModeChange) {
      void onModelModeChange({ fastMode: nextFastOn });
      return;
    }
    const previous = fastOn;
    const requestID = fastModeRequestRef.current + 1;
    fastModeRequestRef.current = requestID;
    setFastOn(nextFastOn);
    onFastModeChange?.(nextFastOn);
    void saveFastMode(nextFastOn)
      .catch(() => {
        if (requestID !== fastModeRequestRef.current) return;
        setFastOn(previous);
        onFastModeChange?.(previous);
      });
  }

  function updateReasoning(nextReasoning: ReasoningEffort) {
    if (onModelModeChange) {
      void onModelModeChange({ reasoningEffort: nextReasoning });
      return;
    }
    const previous = reasoning;
 const requestID = ++reasoningRequestRef.current;
    setReasoning(nextReasoning);
    onReasoningChange?.(nextReasoning);
    void saveReasoningEffort(nextReasoning)
      .catch(() => {
 if (requestID !== reasoningRequestRef.current) return;
        setReasoning(previous);
        onReasoningChange?.(previous);
      });
  }

  async function changePermissions(change: ChatPermissions) {
    if (!onPermissionsChange) {
      setDraftPermissions((current) => ({ ...current, ...change }));
      return;
    }
    if (permissionsRequest.current) return;
    permissionsRequest.current = true;
    setSavingPermissions(true);
    try {
      await onPermissionsChange(change);
    } catch (reason) {
      notifyError(reason instanceof Error ? reason.message : "Unable to save chat permissions");
    } finally {
      permissionsRequest.current = false;
      setSavingPermissions(false);
    }
  }

  async function submit() {
    const sent = readComposerDraft(key);
    const { text, images, clips } = sent;
    const content = text.trim();
    const isCommand = isSlashCommand(content);
    if (isSending || permissionsRequest.current || modeSwitchPending || (!content && images.length === 0) || (!onSend && !isCommand)) return;
    const license = licenseRequest(content);
    if (license !== null && !images.length && !clips.length) {
      clearSentComposerDraft(key, sent);
      showLicenses(license);
      return;
    }
    if ((content === "/agent" || content === "/chat") && !images.length && !clips.length) {
      setMode(content === "/agent" ? "agent" : "chat");
    }
    try {
      if (onSend) await onSend(content, images, clips, isCommand || onPermissionsChange ? undefined : fileAccess, isCommand || onPermissionsChange ? undefined : webAccess, isCommand || onPermissionsChange ? undefined : usageAccess);
      else {
        if (images.length || clips.length) throw new Error("Send attachments separately from slash commands");
        await sendProjectCommand(projectID ?? "", content);
      }
    } catch (reason) {
      notifyError(reason instanceof Error ? reason.message : "Unable to run command");
      return;
    }
    if (!isCommand && !onPermissionsChange) setDraftPermissions({});
    clearSentComposerDraft(key, sent);
  }

  return (
    <form
      aria-label={ariaLabel}
      className={`${className} has-attachments`}
      onSubmit={(event) => {
        event.preventDefault();
        const mobile = window.matchMedia("(max-width: 720px), (pointer: coarse) and (max-width: 1024px)").matches;
        if (mobile && event.nativeEvent.submitter?.classList.contains("welcome-send") !== true) return;
        void submit();
      }}
      ref={(node) => {
        composerRef.current = node;
        if (typeof formRef === "function") return formRef(node);
        if (formRef) formRef.current = node;
      }}
    >
      <ComposerDraftInput
        key={key}
        draftKey={key}
        aria-label={ariaLabel}
        onKeyDown={(event) => {
          if (event.key !== "Enter" || event.shiftKey || event.nativeEvent.isComposing) return;
          if (window.matchMedia("(max-width: 720px), (pointer: coarse) and (max-width: 1024px)").matches) return;
          event.preventDefault();
          void submit();
        }}
        projectID={projectID}
        suggestion={suggestion}
      />
      <div className="welcome-toolbar">
        <div className="welcome-toolbar-left">
          <ModelControl
            choice={chatModel}
            onSelect={onModelSelect}
            onReasoningCapabilityChange={setCapability}
            onFastModeAvailableChange={(available) => {
              setFastModeAvailable(available);
            }}
            onModelChange={(choice) => onProviderChange?.(choice.provider, choice.model)}
            onOpenChange={(open) => setOpenMenu(open ? "model" : null)}
            open={openMenu === "model"}
          />
          <span aria-hidden="true" className="welcome-toolbar-sep" />
          <div className="welcome-toolbar-modes">
            <ReasoningControl
              capability={capability}
              fastAvailable={fastModeAvailable}
              fastOn={fastOn}
              onChange={updateReasoning}
              onFastChange={updateFastMode}
              onOpenChange={(open) => setOpenMenu(open ? "reasoning" : null)}
              open={openMenu === "reasoning"}
              value={reasoning}
            />
            <PermissionsControl
              value={fileAccess}
              usageValue={usageAccess} onUsageChange={(usageAccess) => void changePermissions({ usageAccess })}
              webValue={webAccess}
              disabled={savingPermissions}
              onWebChange={(webAccess) => void changePermissions({ webAccess })}
              onChange={(fileAccess) => void changePermissions({ fileAccess })}
              open={openMenu === "permissions"}
              onOpenChange={(open) => setOpenMenu(open ? "permissions" : null)}
            />
          </div>
        </div>
        <button
          aria-pressed={mode === "agent"}
          className={`welcome-mode ${mode === "agent" ? "is-agent" : "is-chat"}`}
          disabled={modeSwitchPending}
          onClick={() => setMode(mode === "agent" ? "chat" : "agent")}
          type="button"
        >
          <span aria-hidden="true" className="welcome-mode-icon">
            {mode === "agent" ? <ComposerCrownIcon /> : <ComposerChatIcon />}
          </span>
          <span>{mode === "agent" ? "Agent" : "Chat"}</span>
        </button>
        {isStreaming && !canSend ? (
          <button aria-label="Stop streaming" className="welcome-send chat-stop" onClick={onStopStreaming} title="Stop streaming" type="button">
            <ComposerStopIcon />
          </button>
        ) : (
          <button aria-label="Send" className="welcome-send" disabled={isSending || savingPermissions || modeSwitchPending || !canSend} type="submit">
            <ComposerSendIcon />
          </button>
        )}
      </div>
    </form>
  );
}

export function ComposerChevronIcon({ className }: { className?: string }) {
  return <svg aria-hidden="true" className={`welcome-chevron${className ? ` ${className}` : ""}`} viewBox="0 0 24 24"><path d="m7 10 5 5 5-5" /></svg>;
}

export function ComposerCrownIcon() {
  return <svg aria-hidden="true" viewBox="0 0 24 24"><path d="M12 1.8v16.2M9.4 4.4h5.2M4.4 15.8V12c0-1.6 1.2-2.5 2.6-2.5 1.4 0 2.4 1.1 2.6 2.5.3-2 1-3.6 2.4-3.6 1.4 0 2.1 1.6 2.4 3.6.2-1.4 1.2-2.5 2.6-2.5 1.4 0 2.6.9 2.6 2.5v3.8" /><path d="M4 16.2h16l-.6 3.8H4.6z" /></svg>;
}

export function ComposerChatIcon() {
  return <svg aria-hidden="true" viewBox="0 0 24 24"><path d="M5 6.5A2.5 2.5 0 0 1 7.5 4h11A2.5 2.5 0 0 1 21 6.5v7A2.5 2.5 0 0 1 18.5 16H12l-4 3v-3H7.5A2.5 2.5 0 0 1 5 13.5V6.5Z" /></svg>;
}

export function ComposerBoltIcon() {
  return <svg aria-hidden="true" viewBox="0 0 24 24"><path d="m13 2-8 12h6l-1 8 8-12h-6z" /></svg>;
}

export function ComposerSendIcon() {
  return <svg aria-hidden="true" viewBox="0 0 24 24"><path d="m5 12 14-7-4 14-3-6-7-1Z" /><path d="m12 13 3-3" /></svg>;
}

export function ComposerStopIcon() {
  return <svg aria-hidden="true" viewBox="0 0 24 24"><rect height="9" rx="1.5" width="9" x="7.5" y="7.5" /></svg>;
}
