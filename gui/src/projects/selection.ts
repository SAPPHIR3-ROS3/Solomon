import type { ModelChoice } from "./models";
import type { ReasoningEffort } from "./projects";

export type Selection = {
  current?: ModelChoice;
  fastMode?: boolean;
  reasoningEffort?: ReasoningEffort;
};

export const SELECTION_CHANGED_EVENT = "solomon:selection-changed";

const keys = ["current", "fastMode", "reasoningEffort"] as const;
const revisions = new Map<keyof Selection, number>();
let latest: Selection = {};
let revision = 0;
let batchStartedAt = 0;
let pendingWrites = 0;
let writeQueue: Promise<void> = Promise.resolve();

export function selectionRevision(): number {
  return revision;
}

export function selectionSince(startedAt: number): Selection {
  return Object.fromEntries(keys
    .filter((key) => (revisions.get(key) ?? 0) > startedAt)
    .map((key) => [key, latest[key]]));
}

export function isSelectionSaving(): boolean {
  return pendingWrites > 0;
}

export function selectionSaved(): Promise<void> {
  return writeQueue;
}

export function saveSelection<T>(write: () => Promise<T>, selectionOf: (saved: T) => Selection): Promise<T> {
  if (!pendingWrites) batchStartedAt = revision;
  pendingWrites += 1;
  const result = writeQueue.then(write).then((saved) => {
    const change = selectionOf(saved);
    revision += 1;
    const changed = keys.filter((key) => change[key] !== undefined);
    for (const key of changed) revisions.set(key, revision);
    latest = { ...latest, ...Object.fromEntries(changed.map((key) => [key, change[key]])) };
    return saved;
  }).finally(() => {
    pendingWrites -= 1;
    if (!pendingWrites && revision > batchStartedAt && typeof window !== "undefined") {
      window.dispatchEvent(new CustomEvent<Selection>(SELECTION_CHANGED_EVENT, { detail: selectionSince(batchStartedAt) }));
    }
  });
  writeQueue = result.then(() => undefined, () => undefined);
  return result;
}

export function onSelectionChange(listener: (selection: Selection) => void): () => void {
  const handle = (event: Event) => listener((event as CustomEvent<Selection>).detail);
  window.addEventListener(SELECTION_CHANGED_EVENT, handle);
  return () => window.removeEventListener(SELECTION_CHANGED_EVENT, handle);
}
