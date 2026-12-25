import { useEffect, useRef, useState, type KeyboardEvent } from "react";
import { createPortal } from "react-dom";
import { copyText } from "../../chat/chatClipboard";
import { useFloatingMenu } from "../menus";

type TextField = HTMLInputElement | HTMLTextAreaElement;
type Target = {
  x: number;
  y: number;
  host: Element;
  field: HTMLElement | null;
  text: string;
  terminal: boolean;
  canCopy: boolean;
  canEdit: boolean;
};

const TEXT_INPUTS = ["text", "search", "email", "url", "tel", "password", "number"];

function isTextField(element: Element | null): element is TextField {
  return element instanceof HTMLTextAreaElement || (element instanceof HTMLInputElement && TEXT_INPUTS.includes(element.type));
}

function describe(element: Element): Omit<Target, "x" | "y" | "host"> {
  const selection = window.getSelection()?.toString() ?? "";
  const terminal = element.closest(".xterm")?.querySelector("textarea");
  if (terminal) return { field: terminal, text: terminal.value, terminal: true, canCopy: Boolean(terminal.value), canEdit: true };
  const field = element.closest<HTMLElement>("input, textarea, [contenteditable='true']");
  if (isTextField(field)) {
    const secret = field instanceof HTMLInputElement && field.type === "password";
    const selected = field.selectionStart === null ? Boolean(field.value) : field.selectionStart !== field.selectionEnd;
    return { field, text: "", terminal: false, canCopy: selected && !secret, canEdit: !field.readOnly && !field.disabled };
  }
  if (field?.isContentEditable) {
    return { field, text: "", terminal: false, canCopy: Boolean(selection), canEdit: field.getAttribute("aria-readonly") !== "true" };
  }
  return { field: null, text: selection, terminal: false, canCopy: Boolean(selection), canEdit: false };
}

async function paste(field: HTMLElement) {
  const text = await window.runtime?.ClipboardGetText?.().catch(() => "") ?? "";
  field.focus({ preventScroll: true });
  const clipboardData = new DataTransfer();
  clipboardData.setData("text/plain", text);
  const unhandled = field.dispatchEvent(new ClipboardEvent("paste", { bubbles: true, cancelable: true, clipboardData }));
  if (unhandled && text) document.execCommand("insertText", false, text);
}

export function TextMenu() {
  const [target, setTarget] = useState<Target | null>(null);
  const menuRef = useRef<HTMLDivElement>(null);
  useFloatingMenu(menuRef, target, () => setTarget(null), "button:not(:disabled)");

  useEffect(() => {
    const show = (event: MouseEvent) => {
      if (event.defaultPrevented || !window.runtime?.BrowserOpenURL || !(event.target instanceof Element)) return;
      if (event.target.closest("img, video, audio")) return;
      event.preventDefault();
      const next = describe(event.target);
      if (!next.canCopy && !next.canEdit) { setTarget(null); return; }
      const bounds = event.target.getBoundingClientRect();
      setTarget({ ...next, host: event.target.closest("dialog") ?? document.body, x: event.clientX || bounds.left, y: event.clientY || bounds.bottom });
    };
    document.addEventListener("contextmenu", show);
    return () => document.removeEventListener("contextmenu", show);
  }, []);

  if (!target) return null;
  const { field, terminal, canCopy, canEdit } = target;

  function run(action: () => void) {
    setTarget(null);
    field?.focus({ preventScroll: true });
    action();
  }

  function navigate(event: KeyboardEvent<HTMLDivElement>) {
    event.stopPropagation();
    if (event.key === "Escape") { event.preventDefault(); run(() => {}); return; }
    if (!["ArrowDown", "ArrowUp", "Home", "End", "Tab"].includes(event.key)) return;
    event.preventDefault();
    const items = Array.from(event.currentTarget.querySelectorAll<HTMLButtonElement>("button:not(:disabled)"));
    const index = items.indexOf(document.activeElement as HTMLButtonElement);
    const step = event.key === "ArrowUp" || (event.key === "Tab" && event.shiftKey) ? -1 : 1;
    const next = event.key === "Home" ? 0 : event.key === "End" ? items.length - 1 : (index + step + items.length) % items.length;
    items[next]?.focus();
  }

  const copy = () => {
    if (target.text) void copyText(target.text).catch(() => {});
    else document.execCommand("copy");
  };

  return createPortal(
    <div aria-label="Text actions" className="project-context-menu surface-text-menu" onContextMenu={(event) => event.preventDefault()} onKeyDown={navigate} onMouseDown={(event) => event.preventDefault()} ref={menuRef} role="menu" style={{ left: target.x, top: target.y }}>
      {field && !terminal ? <button disabled={!canCopy || !canEdit} onClick={() => run(() => document.execCommand("cut"))} role="menuitem" type="button">Cut</button> : null}
      <button disabled={!canCopy} onClick={() => run(copy)} role="menuitem" type="button">Copy</button>
      {field ? <button disabled={!canEdit} onClick={() => run(() => { void paste(field); })} role="menuitem" type="button">Paste</button> : null}
      {field && !terminal ? <button onClick={() => run(() => document.execCommand("selectAll"))} role="menuitem" type="button">Select all</button> : null}
    </div>,
    target.host,
  );
}
