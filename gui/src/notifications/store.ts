import { useSyncExternalStore } from "react";
import { serverEndpoint } from "../platform";
import { randomID } from "../randomID";

export type Notification = { id: string; createdAt: string; level: string; message: string; action?: string };
export type NotificationGroup = Notification & { children: Notification[] };
export type Toast = NotificationGroup & { expiresAt: number };

// Bound each burst to its first notification so a continuous stream cannot extend it forever.
export function groupNotifications(entries: Notification[]): NotificationGroup[] {
  const groups: NotificationGroup[] = [];
  const roots = new Map<string, NotificationGroup>();
  for (const entry of [...entries].sort((a, b) => Date.parse(a.createdAt) - Date.parse(b.createdAt) || a.id.localeCompare(b.id))) {
    const grouped = entry.level === "error" || entry.level === "warning";
    const root = grouped ? roots.get(entry.level) : undefined;
    if (root && Date.parse(entry.createdAt) - Date.parse(root.createdAt) <= 5000) {
      root.children.push(entry);
    } else {
      const group = { ...entry, children: [] };
      groups.push(group);
      if (grouped) roots.set(entry.level, group);
    }
  }
  return groups.reverse();
}
const storageKey = "solomon:notification-errors";
const countWindow = 7 * 24 * 60 * 60 * 1000;
type LocalNotification = Notification & { mirrored?: boolean };
type NotificationPage = { entries: Notification[]; weekCount: number; next: string };
let local: LocalNotification[] = [];
try { local = JSON.parse(localStorage.getItem(storageKey) ?? "[]").filter(isNotification); } catch { /* Storage can be unavailable. */ }
const remote = new Map<string, Notification>();
let remoteWeekCount = 0;
let olderCursor = "";
let loadingOlder: Promise<void> | null = null;
let received = local.length;
let history: Notification[] = mergeHistory();
let toasts: Toast[] = [];
type Snapshot = { history: Notification[]; weekCount: number; received: number; hasOlder: boolean; toasts: Toast[]; problem: Notification | null };
let problem: Notification | null = null;
let snapshot: Snapshot = takeSnapshot();
const listeners = new Set<() => void>();
function takeSnapshot(): Snapshot {
  const oldest = Date.now() - countWindow;
  const localWeekCount = local.filter((entry) => !entry.mirrored && Date.parse(entry.createdAt) >= oldest).length;
  return { history, weekCount: remoteWeekCount + localWeekCount, received, hasOlder: olderCursor !== "", toasts, problem };
}
// Local entries older than the loaded pages wait for their page, so the order never has gaps.
function mergeHistory(): Notification[] {
  const reached = olderCursor ? Date.parse(olderCursor.split(",")[0]) : -Infinity;
  return [...remote.values(), ...local.filter((entry) => !entry.mirrored && Date.parse(entry.createdAt) >= reached)]
    .sort((a, b) => Date.parse(b.createdAt) - Date.parse(a.createdAt));
}
function saveLocal() {
  try { localStorage.setItem(storageKey, JSON.stringify(local)); } catch { /* Keep the in-memory history. */ }
}
function addRemote(entries: Notification[]): Notification[] {
  const added = entries.filter((entry) => !remote.has(entry.id));
  let mirrored = 0;
  for (const entry of added) {
    remote.set(entry.id, entry);
    const createdAt = Date.parse(entry.createdAt);
    for (const own of local) {
      if (own.mirrored || own.message !== entry.message || Math.abs(Date.parse(own.createdAt) - createdAt) >= 10_000) continue;
      own.mirrored = true;
      mirrored += 1;
    }
  }
  if (mirrored) saveLocal();
  return added;
}
function publish() {
  snapshot = takeSnapshot();
  listeners.forEach((listener) => listener());
}
function isNotification(value: unknown): value is Notification {
  if (!value || typeof value !== "object") return false;
  const entry = value as Notification;
  return [entry.id, entry.createdAt, entry.level, entry.message].every((field) => typeof field === "string");
}
function toast(entry: Notification) {
  const group = groupNotifications(history).find((group) => group.id === entry.id || group.children.some((child) => child.id === entry.id));
  if (!group) return;
  const existing = toasts.find((current) => current.id === group.id);
  if (existing) {
    toasts = toasts.map((current) => current.id === group.id ? { ...group, expiresAt: current.expiresAt } : current);
    return;
  }
  // A child never opens a second popup, even if the first was dismissed.
  if (group.id !== entry.id || toasts.some((current) => current.message === entry.message)) return;
  toasts = [...toasts, { ...group, expiresAt: Date.now() + 10_000 }];
}
export function notifyError(message: string) { notifyNotification(message, "error"); }
export function notifyNotification(message: string, level = "system") {
  if (!message.trim()) return;
  if (history.some((entry) => entry.message === message && Date.now() - Date.parse(entry.createdAt) < 10_000)) return;
  const entry = { id: randomID(), createdAt: new Date().toISOString(), level, message };
  local = [entry, ...local];
  saveLocal();
  received += 1;
  history = [entry, ...history];
  toast(entry);
  publish();
}
export function recentClientErrors(limit = 30): string[] {
  return local
    .filter((entry) => entry.level === "error" || entry.level === "warning")
    .slice(0, limit)
    .map((entry) => `${entry.createdAt} ${entry.level} ${entry.message}`.slice(0, 500));
}
export function dismissToast(id: string) {
  toasts = toasts.filter((entry) => entry.id !== id);
  publish();
}
export function dismissProblem() {
  problem = null;
  publish();
}
function announce(entry: Notification) {
  if (entry.action === "report") problem ??= entry;
  else toast(entry);
}
export function useNotifications() {
  return useSyncExternalStore((listener) => { listeners.add(listener); return () => { listeners.delete(listener); }; }, () => snapshot);
}

async function fetchPage(before: string, signal?: AbortSignal): Promise<NotificationPage> {
  const query = before ? `?before=${encodeURIComponent(before)}` : "";
  const response = await fetch(await serverEndpoint(`/__solomon/notifications${query}`), { signal });
  if (!response.ok) throw new Error("Unable to load notifications");
  const page = await response.json() as NotificationPage;
  if (!Array.isArray(page?.entries)) throw new Error("Invalid notification history");
  return { entries: page.entries.filter(isNotification), weekCount: page.weekCount, next: page.next };
}

export function loadOlderNotifications(): Promise<void> {
  if (!olderCursor) return Promise.resolve();
  loadingOlder ??= (async () => {
    const cursor = olderCursor;
    try {
      const page = await fetchPage(cursor);
      if (cursor !== olderCursor) return;
      addRemote(page.entries);
      olderCursor = page.next;
      history = mergeHistory();
      publish();
    } finally { loadingOlder = null; }
  })();
  return loadingOlder;
}

// The first successful fetch loads history silently. Only later arrivals produce toasts.
export function watchNotifications() {
  const controller = new AbortController();
  let loaded = false;
  let timer: ReturnType<typeof setTimeout>;
  async function poll() {
    try {
      const page = await fetchPage("", controller.signal);
      if (controller.signal.aborted) return;
      // Without a known entry in the newest page, the pages in between are missing.
      if (!page.entries.some((entry) => remote.has(entry.id))) {
        if (page.next) remote.clear();
        if (page.next || !loaded) olderCursor = page.next;
      }
      const unmirrored = local.filter((entry) => !entry.mirrored).length;
      const arrivals = addRemote(page.entries).reverse();
      received += arrivals.length - (unmirrored - local.filter((entry) => !entry.mirrored).length);
      remoteWeekCount = page.weekCount;
      history = mergeHistory();
      if (loaded) arrivals.forEach(announce);
      loaded = true;
      publish();
    } catch { /* Reconnect without generating repeated connection errors. */ }
    if (!controller.signal.aborted) timer = setTimeout(poll, 2000);
  }
  void poll();
  return () => { controller.abort(); clearTimeout(timer); };
}
