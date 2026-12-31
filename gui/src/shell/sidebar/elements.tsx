import { composerDraftKey, useComposerHasText } from "../../chat/composerDrafts";
import { CHAT_REFERENCE } from "../../chat/references";
import { useRef, type KeyboardEvent, type MouseEvent, type PointerEvent } from "react";

const PREPARE_DELAY_MS = 40;

export function formatRelativeTime(dateTime: string) {
  const timestamp = Date.parse(dateTime);
  if (Number.isNaN(timestamp)) return "";

  const minutes = Math.max(0, Math.floor((Date.now() - timestamp) / 60_000));
  if (minutes < 1) return "now";
  if (minutes < 60) return `${minutes}m`;
  const hours = Math.floor(minutes / 60);
  if (hours < 24) return `${hours}h`;
  const days = Math.floor(hours / 24);
  return `${days}d`;
}

type ChatListButtonProps = {
  chatID: string;
  detail?: string;
  projectID?: string;
  dateTime?: string;
  isFocused?: boolean;
  isAwaitingInput?: boolean;
  isWorking?: boolean;
  isUnreadCompleted?: boolean;
  onClick: () => void;
  onContextMenu: (event: MouseEvent<HTMLButtonElement>) => void;
  onContextMenuKey: (event: KeyboardEvent<HTMLButtonElement>) => void;
  onLongPress?: (x: number, y: number) => void;
  onPrepare?: () => void;
  onSwipeDelete?: () => void;
  timeLabel: string;
  timeTitle?: string;
  title: string;
};

export function ChatListButton({ chatID, dateTime, detail, isFocused = false, isAwaitingInput = false, isWorking = false, isUnreadCompleted = false, onClick, onContextMenu, onContextMenuKey, onLongPress, onPrepare, onSwipeDelete, projectID, timeLabel, timeTitle, title }: ChatListButtonProps) {
  const suppressClick = useRef(false);
  const hoverTimer = useRef<number | undefined>(undefined);
  const hold = useRef<{ timer: number; x: number; y: number; startX: number; startY: number; fired: boolean; moved: boolean; swiped: boolean } | null>(null);
  const showUnreadCompleted = isUnreadCompleted && !isWorking;
  const hasDraftText = useComposerHasText(composerDraftKey(projectID, chatID));
  const showDraft = hasDraftText && !isFocused;
  const status = isAwaitingInput ? "input required" : showUnreadCompleted ? "completed, unread" : "";
  const statusLabel = status || showDraft ? [title, status, showDraft ? "unsent draft" : ""].filter(Boolean).join(", ") : undefined;

  function finishHold(kind: "up" | "cancel") {
    const gesture = hold.current;
    if (!gesture) return;
    window.clearTimeout(gesture.timer);
    hold.current = null;
    if (kind === "cancel") {
      if (gesture.moved || gesture.fired) suppressClick.current = true;
      return;
    }
    if (gesture.swiped) {
      suppressClick.current = true;
      onSwipeDelete?.();
      return;
    }
    if (gesture.fired) {
      suppressClick.current = true;
      onLongPress?.(gesture.x, gesture.y);
      return;
    }
    if (gesture.moved) suppressClick.current = true;
  }

  function onPointerDown(event: PointerEvent<HTMLButtonElement>) {
    if (event.pointerType !== "mouse") onPrepare?.();
    if (event.pointerType === "mouse" || (!onLongPress && !onSwipeDelete)) return;
    const rect = event.currentTarget.getBoundingClientRect();
    const pointerId = event.pointerId;
    const timer = window.setTimeout(() => {
      const gesture = hold.current;
      if (!gesture || gesture.swiped) return;
      gesture.fired = true;
      suppressClick.current = true;
      onLongPress?.(gesture.x, gesture.y);
    }, 500);
    hold.current = { timer, x: rect.left + 12, y: rect.bottom + 4, startX: event.clientX, startY: event.clientY, fired: false, moved: false, swiped: false };
    const track = (native: globalThis.PointerEvent) => {
      const gesture = hold.current;
      if (!gesture || native.pointerId !== pointerId) return;
      const dx = native.clientX - gesture.startX;
      const dy = native.clientY - gesture.startY;
      if (Math.abs(dx) > 12 || Math.abs(dy) > 12) {
        gesture.moved = true;
        if (!gesture.fired) window.clearTimeout(gesture.timer);
      }
      if (!gesture.fired && Math.abs(dx) > 56 && Math.abs(dx) > Math.abs(dy)) {
        gesture.swiped = true;
        window.clearTimeout(gesture.timer);
      }
    };
    const end = (native: globalThis.PointerEvent) => {
      if (native.pointerId !== pointerId) return;
      window.removeEventListener("pointermove", track);
      window.removeEventListener("pointerup", end);
      window.removeEventListener("pointercancel", end);
      finishHold(native.type === "pointercancel" ? "cancel" : "up");
    };
    window.addEventListener("pointermove", track);
    window.addEventListener("pointerup", end);
    window.addEventListener("pointercancel", end);
  }

  return (
    <button aria-busy={isWorking || undefined} aria-current={isFocused ? "page" : undefined} aria-label={statusLabel} className={`side-panel-chat${isWorking ? " is-working" : showUnreadCompleted ? " is-unread-completed" : ""}${isAwaitingInput ? " is-awaiting-input" : ""}${showDraft ? " has-draft" : ""}`} key={chatID}
      draggable={Boolean(projectID)}
      onDragStart={(event) => {
        if (!projectID) return;
        event.dataTransfer.effectAllowed = "copy";
        event.dataTransfer.setData(CHAT_REFERENCE, JSON.stringify({ projectID, chatID, title }));
      }}
      onClick={() => { if (suppressClick.current) { suppressClick.current = false; return; } onClick(); }} onContextMenu={onContextMenu} onKeyDown={onContextMenuKey} onPointerDown={onPointerDown} title={title} type="button"
      onPointerEnter={(event) => {
        window.clearTimeout(hoverTimer.current);
        if (event.pointerType === "mouse" && onPrepare) hoverTimer.current = window.setTimeout(onPrepare, PREPARE_DELAY_MS);
      }}
      onPointerLeave={() => window.clearTimeout(hoverTimer.current)}>
      {isWorking || showUnreadCompleted ? <span aria-hidden="true" className={`side-panel-chat-working-dot${showUnreadCompleted ? " is-completed" : ""}`} /> : null}
      <span>
        {showDraft ? (
          <svg aria-hidden="true" className="side-panel-chat-draft-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinejoin="round">
            <path d="m16 4 4 4L9 19l-5 1 1-5L16 4Z" />
            <path d="m13 7 4 4" />
          </svg>
        ) : null}
        {title}
      </span>
      {detail ? <small>{detail}</small> : null}
      <time dateTime={dateTime} title={timeTitle}>{timeLabel}</time>
    </button>
  );
}

export function formatFileSize(bytes: number) {
  if (bytes < 0) return "Size unavailable";
  if (bytes < 1024) return `${bytes} B`;
  const units = ["KB", "MB", "GB", "TB"];
  const index = Math.min(Math.floor(Math.log(bytes) / Math.log(1024)) - 1, units.length - 1);
  return `${(bytes / (1024 ** (index + 1))).toFixed(bytes >= 1024 ** (index + 2) ? 1 : 0)} ${units[index]}`;
}

export function FolderIcon({ isOpen }: { isOpen: boolean }) {
  return (
    <svg aria-hidden="true" viewBox="0 0 24 24">
      <path d={isOpen
        ? "m6 14 1.5-2.9A2 2 0 0 1 9.24 10H20a2 2 0 0 1 1.94 2.5l-1.54 6a2 2 0 0 1-1.95 1.5H4a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h3.9a2 2 0 0 1 1.69.9l.81 1.2a2 2 0 0 0 1.67.9H18a2 2 0 0 1 2 2v2"
        : "M20 20a2 2 0 0 0 2-2V8a2 2 0 0 0-2-2h-7.9a2 2 0 0 1-1.69-.9L9.6 3.9A2 2 0 0 0 7.93 3H4a2 2 0 0 0-2 2v13a2 2 0 0 0 2 2Z"}
      />
    </svg>
  );
}

export function PlusIcon() {
  return (
    <svg aria-hidden="true" viewBox="0 0 24 24">
      <path d="M12 5v14M5 12h14" />
    </svg>
  );
}

export function ProjectTerminalIcon() {
  return (
    <svg aria-hidden="true" viewBox="0 0 24 24">
      <path d="m7 11 2-2-2-2" />
      <path d="M11 13h4" />
      <rect height="18" rx="2" ry="2" width="18" x="3" y="3" />
    </svg>
  );
}

export function SettingsIcon() {
  return (
    <svg aria-hidden="true" viewBox="0 0 24 24">
      <circle cx="12" cy="12" r="3" />
      <path d="M12.22 2h-.44a2 2 0 0 0-2 2v.18a2 2 0 0 1-1 1.73l-.43.25a2 2 0 0 1-2 0l-.15-.08a2 2 0 0 0-2.73.73l-.22.38a2 2 0 0 0 .73 2.73l.15.1a2 2 0 0 1 1 1.72v.51a2 2 0 0 1-1 1.74l-.15.09a2 2 0 0 0-.73 2.73l.22.38a2 2 0 0 0 2.73.73l.15-.08a2 2 0 0 1 2 0l.43.25a2 2 0 0 1 1 1.73V20a2 2 0 0 0 2 2h.44a2 2 0 0 0 2-2v-.18a2 2 0 0 1 1-1.73l.43-.25a2 2 0 0 1 2 0l.15.08a2 2 0 0 0 2.73-.73l.22-.39a2 2 0 0 0-.73-2.73l-.15-.08a2 2 0 0 1-1-1.74v-.5a2 2 0 0 1 1-1.74l.15-.09a2 2 0 0 0 .73-2.73l-.22-.38a2 2 0 0 0-2.73-.73l-.15.08a2 2 0 0 1-2 0l-.43-.25a2 2 0 0 1-1-1.73V4a2 2 0 0 0-2-2z" />
    </svg>
  );
}

export function CloseIcon() {
  return (
    <svg aria-hidden="true" viewBox="0 0 24 24">
      <path d="m6 6 12 12M18 6 6 18" />
    </svg>
  );
}

export function ActiveAgentsIcon() {
  return (
    <svg viewBox="0 0 24 24">
      <circle cx="12" cy="5" r="2.2" />
      <circle cx="6.5" cy="18" r="2.2" />
      <circle cx="17.5" cy="18" r="2.2" />
      <path d="M12 7.3v3.2M12 10.5 7.6 16.2M12 10.5l4.4 5.7" />
    </svg>
  );
}

export function SearchIcon() {
  return (
    <svg viewBox="0 0 24 24">
      <circle cx="11" cy="11" r="6.5" />
      <path d="m16 16 4 4" />
    </svg>
  );
}

export function MemoryIcon() {
  return (
    <svg viewBox="3 3 18 18">
      <path d="M4 20V10L12 4L20 10V20M4 20H20M9 20V14H15V20" />
    </svg>
  );
}

export function CustomizationIcon() {
  return (
    <svg viewBox="4 7 15 17">
      <path d="M5 22H16V19A2.5 2.5 0 0 1 16 14V12H13A2.5 2.5 0 0 0 8 12H5V22Z" />
    </svg>
  );
}

export function CheckIcon() {
  return (
    <svg aria-hidden="true" viewBox="0 0 24 24">
      <path d="m5 12.5 4.5 4.5L19 7.5" />
    </svg>
  );
}

export function ReopenIcon() {
  return (
    <svg aria-hidden="true" viewBox="0 0 24 24">
      <path d="M4 9h10a5 5 0 0 1 0 10h-3M8 5 4 9l4 4" />
    </svg>
  );
}

export function ChevronIcon() {
  return (
    <svg aria-hidden="true" viewBox="0 0 24 24">
      <path d="m9 6 6 6-6 6" />
    </svg>
  );
}
