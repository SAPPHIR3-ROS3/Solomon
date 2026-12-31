import { startTransition, useEffect, useLayoutEffect, useRef, useState, type RefObject } from "react";
import { historyHeadID } from "./archive";
import type { ChatMessage } from "./chatTypes";
import { followsLatestMessage } from "./useChatScroll";

const PAGE_SIZE = 60;
const SCROLL_PAGE_SIZE = 12;
const FILLED_SCREENS = 2;
const JUMP_CONTEXT = 20;
const FIRST_PAINT_MESSAGES = 4;
const FIRST_PAINT_CHARS = 2000;
const rememberedWindows = new Map<string, WindowRange>();

type WindowRange = { start: number; end?: number };
type HistoryWindow = WindowRange & { key: string; length: number; headID: string; pinned: boolean; partial?: boolean };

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

// The newest turns that fill a screen, painted before the rest of the page.
export function firstPaintStart(messages: { content?: string; role?: string }[]) {
  let start = messages.length;
  let chars = 0;
  while (start > 0 && (messages.length - start < FIRST_PAINT_MESSAGES || chars < FIRST_PAINT_CHARS)) {
    start--;
    chars += messages[start]?.content?.length ?? 0;
  }
  return Math.max(tailHistoryStart(messages), visibleHistoryStart(messages, start));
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
  const pinned = remembered === undefined || (remembered.end === undefined && remembered.start >= Math.max(0, messages.length - PAGE_SIZE));
  if (pinned && followsLatestMessage(chatKey)) {
    const start = firstPaintStart(messages);
    return { key: chatKey, start, length: messages.length, headID: historyHeadID(messages), pinned, partial: start > 0 || messages.length === 0 };
  }
  return { key: chatKey, start: remembered ? visibleHistoryStart(messages, remembered.start) : tail, end: visibleHistoryEnd(messages, remembered?.end), length: messages.length, headID: historyHeadID(messages), pinned };
}

// A snapshot can replace a short cache with the full transcript. Stay on the
// recent page instead of painting the older tool calls over the open chat.
export function reconcileHistoryWindow(current: HistoryWindow, messages: { archivedFrom?: string; id?: string; kind?: string; role?: string }[]): HistoryWindow {
  const headID = historyHeadID(messages);
  const growth = messages.length - current.length;
  if (growth === 0 && headID === current.headID) return current;
  const prepended = growth > 0 && current.headID !== "" && messages[growth]?.id === current.headID;
  const appended = growth > 0 && headID !== "" && headID === current.headID;
  const replaced = growth < 0 || (current.headID === "" && growth > 0) || (current.headID !== "" && !prepended && !appended);
  if (current.length === 0 && current.partial) {
    const start = firstPaintStart(messages);
    return { ...current, partial: start > 0, start, length: messages.length, headID };
  }
  if (current.pinned && (replaced || prepended || (appended && growth > PAGE_SIZE))) {
    return { ...current, partial: false, start: tailHistoryStart(messages), end: undefined, length: messages.length, headID };
  }
  const start = visibleHistoryStart(messages, current.start);
  return { ...current, start, end: visibleHistoryEnd(messages, current.end), length: messages.length, headID };
}

// Render the recent transcript first; prepend history until it fills a few
// screens, and then as the reader approaches its start. Keep each assistant turn with its preceding user message.
export function useChatHistoryWindow(chatKey: string, messages: ChatMessage[], shellRef: RefObject<HTMLDivElement | null>) {
  const [windowState, setWindowState] = useState(() => initialWindow(chatKey, messages));
  const active = windowState.key === chatKey ? windowState : initialWindow(chatKey, messages);
  const next = reconcileHistoryWindow(active, messages);
  if (next.key !== windowState.key || next.start !== windowState.start || next.end !== windowState.end || next.length !== windowState.length || next.headID !== windowState.headID || next.pinned !== windowState.pinned) {
    setWindowState(next);
  }
  const { start, end } = next;
  const partial = next.partial ?? false;
  const latestMessages = useRef(messages);
  latestMessages.current = messages;
  const partialHeight = useRef<number | null>(null);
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
    else if (partialHeight.current !== null && shell) shell.scrollTop += shell.scrollHeight - partialHeight.current;
    partialHeight.current = null;
    pendingAnchor.current = null;
    const frame = requestAnimationFrame(() => { allowScrollLoad.current = true; });
    return () => cancelAnimationFrame(frame);
  }, [chatKey, start, end, next.headID, shellRef]);

  useEffect(() => {
    if (!partial) return;
    let timer: number | undefined;
    const frame = requestAnimationFrame(() => {
      timer = window.setTimeout(() => {
        const shell = shellRef.current;
        if (!shell) return;
        const filled = shell.scrollHeight >= shell.clientHeight * FILLED_SCREENS;
        partialHeight.current = filled ? null : shell.scrollHeight;
        startTransition(() => setWindowState((current) => {
          if (current.key !== chatKey || !current.partial || current.length === 0) return current;
          const earlier = filled ? current.start : visibleHistoryStart(latestMessages.current, current.start - SCROLL_PAGE_SIZE);
          return { ...current, partial: !filled && earlier > 0, start: earlier };
        }));
      });
    });
    return () => {
      cancelAnimationFrame(frame);
      window.clearTimeout(timer);
    };
  }, [chatKey, partial, start, shellRef]);

  function notePrepended(count: number) {
    if (count <= 0) return;
    const shell = shellRef.current;
    if (shell) pendingAnchor.current = { key: chatKey, height: shell.scrollHeight, top: shell.scrollTop };
    setWindowState((current) => {
      const base = current.key === chatKey ? current : next;
      return { ...base, key: chatKey, partial: false, pinned: false, start: base.start, end: base.end === undefined ? undefined : base.end + count };
    });
  }

  function reveal(index: number) {
    const shell = shellRef.current;
    if (!shell || index >= start || pendingAnchor.current) return;
    pendingAnchor.current = { key: chatKey, height: shell.scrollHeight, top: shell.scrollTop };
    setWindowState({ ...next, partial: false, pinned: false, start: Math.max(0, index) });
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
    setWindowState({ ...next, ...range, partial: false, end: range.end, pinned: range.end === undefined });
    return index < start ? -1 : 1;
  }

  function loadLater() {
    if (end !== undefined) setWindowState({ ...next, pinned: false, end: end + PAGE_SIZE });
  }

  function loadEarlier() {
    reveal(visibleHistoryStart(messages, start - SCROLL_PAGE_SIZE));
  }

  function loadEarlierFromScroll() {
    if (allowScrollLoad.current) loadEarlier();
  }

  const hasEarlier = (partial ? tailHistoryStart(messages) : start) > 0;
  return { start, end, hasEarlier, loadEarlier, loadEarlierFromScroll, loadLater, notePrepended, show };
}
