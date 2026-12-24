import { useLayoutEffect, useRef, useState, type RefObject } from "react";
import { historyHeadID } from "./archive";
import type { ChatMessage } from "./chatTypes";

const PAGE_SIZE = 60;
const JUMP_CONTEXT = 20;
const rememberedWindows = new Map<string, WindowRange>();

type WindowRange = { start: number; end?: number };
type HistoryWindow = WindowRange & { key: string; length: number; headID: string; pinned: boolean };

// Keep a turn that begins with an assistant message together with its user message.
export function visibleHistoryStart(messages: { role?: string }[], requested: number) {
  if (messages.length === 0) return 0;
  let start = Math.min(Math.max(0, requested), messages.length - 1);
  while (start > 0 && messages[start]?.role === "assistant") start--;
  return start;
}

export function tailHistoryStart(messages: { role?: string }[]) {
  return visibleHistoryStart(messages, Math.max(0, messages.length - PAGE_SIZE));
}

// An undefined end keeps the window attached to the latest messages.
export function visibleHistoryEnd(messages: { role?: string }[], requested: number | undefined) {
  if (requested === undefined) return undefined;
  let end = Math.max(1, requested);
  while (end < messages.length && messages[end]?.role === "assistant") end++;
  return end < messages.length ? end : undefined;
}

export function historyRangeAround(messages: { role?: string }[], index: number): WindowRange {
  const tail = tailHistoryStart(messages);
  if (index >= tail) return { start: tail };
  return { start: visibleHistoryStart(messages, index - JUMP_CONTEXT), end: visibleHistoryEnd(messages, index + PAGE_SIZE) };
}

function readRemembered(chatKey: string): WindowRange | undefined {
  const remembered = rememberedWindows.get(chatKey);
  if (remembered !== undefined) return remembered;
  try {
    const saved = window.sessionStorage.getItem(`solomon.chat-history-start.v1.${chatKey}`);
    const range = /^(\d+)(?::(\d+))?$/.exec(saved ?? "");
    if (range) return { start: Number(range[1]), end: range[2] === undefined ? undefined : Number(range[2]) };
  } catch { /* In-memory restoration still works when storage is disabled. */ }
  return undefined;
}

function initialWindow(chatKey: string, messages: ChatMessage[]): HistoryWindow {
  const remembered = readRemembered(chatKey);
  const tail = tailHistoryStart(messages);
  const pinned = remembered === undefined || remembered.start >= Math.max(0, messages.length - PAGE_SIZE);
  return { key: chatKey, start: pinned ? tail : visibleHistoryStart(messages, remembered.start), end: pinned ? undefined : visibleHistoryEnd(messages, remembered.end), length: messages.length, headID: historyHeadID(messages), pinned };
}

// A snapshot can replace a short cache with the full transcript. Stay on the
// recent page instead of painting the older tool calls over the open chat.
export function reconcileHistoryWindow(current: HistoryWindow, messages: { archivedFrom?: string; id?: string; kind?: string; role?: string }[]): HistoryWindow {
  const headID = historyHeadID(messages);
  const growth = messages.length - current.length;
  const prepended = growth > 0 && current.headID !== "" && messages[growth]?.id === current.headID;
  const appended = growth > 0 && headID !== "" && headID === current.headID;
  const replaced = growth < 0 || (current.headID === "" && growth > 0) || (current.headID !== "" && !prepended && !appended);
  if (current.pinned && (replaced || prepended || (appended && growth > PAGE_SIZE))) {
    return { ...current, start: tailHistoryStart(messages), end: undefined, length: messages.length, headID };
  }
  const start = visibleHistoryStart(messages, current.start);
  return { ...current, start, end: visibleHistoryEnd(messages, current.end), length: messages.length, headID };
}

// Render the recent transcript first; prepend history as the reader approaches
// its start. Keep each assistant turn with its preceding user message.
export function useChatHistoryWindow(chatKey: string, messages: ChatMessage[], shellRef: RefObject<HTMLDivElement | null>) {
  const [windowState, setWindowState] = useState(() => initialWindow(chatKey, messages));
  const active = windowState.key === chatKey ? windowState : initialWindow(chatKey, messages);
  const next = reconcileHistoryWindow(active, messages);
  if (next.key !== windowState.key || next.start !== windowState.start || next.end !== windowState.end || next.length !== windowState.length || next.headID !== windowState.headID || next.pinned !== windowState.pinned) {
    setWindowState(next);
  }
  const { start, end } = next;
  const pendingAnchor = useRef<{ key: string; height: number; top: number } | null>(null);
  const allowScrollLoad = useRef(false);

  useLayoutEffect(() => {
    allowScrollLoad.current = false;
    rememberedWindows.delete(chatKey);
    rememberedWindows.set(chatKey, { start, end });
    try { window.sessionStorage.setItem(`solomon.chat-history-start.v1.${chatKey}`, end === undefined ? String(start) : `${start}:${end}`); } catch { /* Retain the in-memory window. */ }
    while (rememberedWindows.size > 100) rememberedWindows.delete(rememberedWindows.keys().next().value!);
    const anchor = pendingAnchor.current;
    const shell = shellRef.current;
    if (anchor?.key === chatKey && shell) shell.scrollTop = anchor.top + shell.scrollHeight - anchor.height;
    pendingAnchor.current = null;
    const frame = requestAnimationFrame(() => { allowScrollLoad.current = true; });
    return () => cancelAnimationFrame(frame);
  }, [chatKey, start, end, shellRef]);

  function notePrepended(count: number) {
    if (count <= 0) return;
    setWindowState((current) => {
      const base = current.key === chatKey ? current : next;
      return { ...base, key: chatKey, pinned: false, start: base.start + count, end: base.end === undefined ? undefined : base.end + count };
    });
  }

  function reveal(index: number) {
    const shell = shellRef.current;
    if (!shell || index >= start || pendingAnchor.current) return;
    pendingAnchor.current = { key: chatKey, height: shell.scrollHeight, top: shell.scrollTop };
    setWindowState({ ...next, pinned: false, start: Math.max(0, index) });
  }

  // Reports the side a replaced window was entered from, or 0 when the message joins the current one.
  function show(index: number): -1 | 0 | 1 {
    const last = end ?? messages.length;
    if (index >= start && index < last) return 0;
    if (index < start && index >= start - PAGE_SIZE) {
      reveal(index);
      return 0;
    }
    if (index >= last && index < last + PAGE_SIZE) {
      loadLater();
      return 0;
    }
    pendingAnchor.current = null;
    const range = historyRangeAround(messages, index);
    setWindowState({ ...next, ...range, end: range.end, pinned: range.end === undefined });
    return index < start ? -1 : 1;
  }

  function loadLater() {
    if (end !== undefined) setWindowState({ ...next, pinned: false, end: end + PAGE_SIZE });
  }

  function loadEarlier() {
    reveal(Math.max(0, start - PAGE_SIZE));
  }

  function loadEarlierFromScroll() {
    if (!allowScrollLoad.current) return;
    loadEarlier();
  }

  return { start, end, loadEarlier, loadEarlierFromScroll, loadLater, notePrepended, show };
}
