import type { Terminal } from "@xterm/xterm";
import { copyText } from "../chat/chatClipboard";
import { initialClient } from "../platform";
import { selectedTerminalText } from "./selection";

const LITERAL_PASTE = "\x16";

export function installTerminalClipboard(term: Terminal, host: HTMLElement) {
  if (initialClient().os === "macos") return { dispose() {} };
  let shifted = false;

  const insert = (text: string) => {
    if (text) term.paste(text);
    else if (!shifted) term.input(LITERAL_PASTE);
  };

  term.attachCustomKeyEventHandler((event) => {
    if (!event.ctrlKey || event.altKey || event.metaKey) return true;
    const key = event.key.toLowerCase();
    if (key === "c") {
      if (!event.shiftKey && !term.hasSelection()) return true;
      event.preventDefault();
      if (event.type !== "keydown" || !term.hasSelection()) return false;
      void copyText(selectedTerminalText(term)).catch(console.error);
      if (!event.shiftKey) term.clearSelection();
      return false;
    }
    if (key !== "v") return true;
    if (event.type !== "keydown") return false;
    shifted = event.shiftKey;
    const read = window.runtime?.ClipboardGetText;
    if (read) {
      event.preventDefault();
      void read().catch(() => "").then(insert);
    }
    return false;
  });

  const paste = (event: ClipboardEvent) => {
    if (window.runtime?.ClipboardGetText || event.clipboardData?.getData("text/plain")) return;
    event.preventDefault();
    event.stopPropagation();
    insert("");
  };
  host.addEventListener("paste", paste, true);
  return { dispose: () => host.removeEventListener("paste", paste, true) };
}
