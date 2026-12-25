import { useMemo, useSyncExternalStore, type SetStateAction } from "react";
import type { ComposerImageAttachment, ComposerTerminalClip } from "./composerTypes";
import { isSlashCommand } from "./slashCommands";

type Draft = { text: string; images: ComposerImageAttachment[]; clips: ComposerTerminalClip[] };
const drafts = new Map<string, Draft>();
const pendingSaves = new Map<string, number>();
const saveDelayMs = 250;
const listeners = new Set<() => void>();
const empty = (): Draft => ({ text: "", images: [], clips: [] });
const serverDraft = empty();
const storageKey = (key: string) => `solomon.composer-draft.v1.${key}`;
const subscribe = (listener: () => void) => { listeners.add(listener); return () => { listeners.delete(listener); }; };

export function composerDraftKey(projectID?: string, chatID?: string) {
  return JSON.stringify([projectID ?? "home", chatID ?? "new-chat"]);
}

export function readComposerDraft(key: string): Draft {
  const cached = drafts.get(key);
  if (cached) return cached;
  let draft = empty();
  try {
    const value = JSON.parse(window.localStorage.getItem(storageKey(key)) ?? "null");
    if (value && typeof value.text === "string") {
      draft.text = value.text;
      draft.clips = Array.isArray(value.clips) ? value.clips.filter((clip: ComposerTerminalClip) => clip && typeof clip.text === "string" && typeof clip.tag === "string" && Number.isFinite(clip.start) && Number.isFinite(clip.end)) : [];
    }
  } catch { /* Navigation still retains drafts when browser storage is unavailable. */ }
  drafts.set(key, draft);
  return draft;
}

function saveDraft(key: string) {
  window.clearTimeout(pendingSaves.get(key));
  pendingSaves.delete(key);
  const draft = readComposerDraft(key);
  try {
    if (draft.text || draft.clips.length) window.localStorage.setItem(storageKey(key), JSON.stringify({ text: draft.text, clips: draft.clips }));
    else window.localStorage.removeItem(storageKey(key));
  } catch { /* Keep the in-memory draft when storage is full. */ }
}

if (typeof window !== "undefined") {
  window.addEventListener("pagehide", () => {
    for (const key of pendingSaves.keys()) saveDraft(key);
  });
}

function writeDraft(key: string, draft: Draft, deferSave = false) {
  const previous = readComposerDraft(key);
  drafts.set(key, draft);
  // Image URLs belong to a draft, not the currently mounted input.
  if (previous.images !== draft.images) {
    for (const image of previous.images) {
      if (!draft.images.some(next => next.url === image.url)) URL.revokeObjectURL(image.url);
    }
  }
  if (deferSave) {
    window.clearTimeout(pendingSaves.get(key));
    pendingSaves.set(key, window.setTimeout(() => saveDraft(key), saveDelayMs));
  } else {
    saveDraft(key);
  }
  listeners.forEach(listener => listener());
}

export function clearComposerDraft(key: string) {
  writeDraft(key, empty());
}

export function updateComposerText(key: string, update: (text: string) => string) {
  const current = readComposerDraft(key);
  const text = update(current.text);
  if (text !== current.text) writeDraft(key, { ...current, text });
}

export function useComposerDraft(key: string) {
  return useSyncExternalStore(subscribe, () => readComposerDraft(key), () => serverDraft);
}

export function useComposerDraftActions(key: string) {
  return useMemo(() => {
    const set = <K extends keyof Draft>(field: K, value: SetStateAction<Draft[K]>) => {
      const current = readComposerDraft(key);
      const next = typeof value === "function" ? (value as (previous: Draft[K]) => Draft[K])(current[field]) : value;
      if (next !== current[field]) writeDraft(key, { ...current, [field]: next }, field === "text");
    };
    return {
      setDraft: (value: SetStateAction<string>) => set("text", value),
      setImages: (value: SetStateAction<ComposerImageAttachment[]>) => set("images", value),
      setClips: (value: SetStateAction<ComposerTerminalClip[]>) => set("clips", value),
    };
  }, [key]);
}

export function useComposerHasText(key: string) {
  return useSyncExternalStore(subscribe, () => Boolean(readComposerDraft(key).text.trim()), () => false);
}

export function useComposerCanSend(key: string, acceptsMessages: boolean) {
  return useSyncExternalStore(subscribe, () => {
    const { text, images } = readComposerDraft(key);
    return acceptsMessages ? Boolean(images.length || text.trim()) : isSlashCommand(text);
  }, () => false);
}

export function clearSentComposerDraft(key: string, sent: Draft) {
  // An async send may finish after navigation or a newer edit in the same chat.
  if (readComposerDraft(key) === sent) clearComposerDraft(key);
}
