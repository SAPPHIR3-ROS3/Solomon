import { serverEndpoint } from "../../platform";
import { chatRequest } from "../chatRequest";
import type { WidgetScope } from "./scope";

export type WidgetItem = { name: string; mime: string; width?: number; height?: number; url: string };

export type WidgetEndpoint = { url: string; intent: string };

export type Widget = {
  id: string;
  type: string;
  title?: string;
  intent?: string;
  network: WidgetEndpoint[];
  createdAt: number;
  valid: boolean;
  error?: string;
  items: WidgetItem[];
};

export type WidgetLookup = { state: "ready"; widget: Widget } | { state: "missing" };

const WIDGET_ID = /^[0-9a-f]{8}$/;
const CACHE_MS = 60_000;
const cache = new Map<string, { at: number; lookup: Promise<WidgetLookup> }>();

export function isWidgetID(value: string): boolean {
  return WIDGET_ID.test(value);
}

export function loadWidget(scope: WidgetScope, id: string): Promise<WidgetLookup> {
  const key = `${scope.projectID}\u0000${scope.chatID}\u0000${id}`;
  const cached = cache.get(key);
  if (cached && Date.now() - cached.at < CACHE_MS) return cached.lookup;
  const pending = fetchWidget(scope, id);
  const entry = { at: Date.now(), lookup: pending };
  cache.set(key, entry);
  const forget = () => { if (cache.get(key) === entry) cache.delete(key); };
  void pending.then(result => { if (result.state !== "ready" || !result.widget.valid) forget(); }, forget);
  return pending;
}

async function fetchWidget(scope: WidgetScope, id: string): Promise<WidgetLookup> {
  const path = `/__solomon/projects/${encodeURIComponent(scope.projectID)}/chats/${encodeURIComponent(scope.chatID)}/widgets/${id}`;
  const endpoint = await serverEndpoint(path);
  const response = await chatRequest("Unable to load widget", endpoint, { cache: "no-store" });
  if (response.status === 404) return { state: "missing" };
  if (!response.ok) throw new Error(`Unable to load widget ${id}: HTTP ${response.status}`);
  return { state: "ready", widget: widgetFromPayload(await response.json(), originOf(endpoint)) };
}

export async function loadWidgetPage(url: string): Promise<string> {
  const response = await chatRequest("Unable to load widget page", url);
  if (!response.ok) throw new Error(`Unable to load widget page: HTTP ${response.status}`);
  return response.text();
}

export type WidgetFetchResult = { status: number; contentType: string; body: ArrayBuffer } | { error: string; denied?: string };

export async function fetchForWidget(pageURL: string, url: string, signal: AbortSignal): Promise<WidgetFetchResult> {
  const response = await chatRequest("Unable to reach the network for a widget", pageURL.replace(/\/0$/, "/fetch"), {
    body: JSON.stringify({ url }),
    headers: { "Content-Type": "application/json" },
    method: "POST",
    signal,
  });
  const result = await response.json() as { status?: number; type?: string; body?: string; error?: string; denied?: string };
  if (!result.status) return { error: result.error || `HTTP ${response.status}`, denied: result.denied };
  return { status: result.status, contentType: result.type ?? "", body: Uint8Array.from(atob(result.body ?? ""), char => char.charCodeAt(0)).buffer };
}

export function widgetFromPayload(payload: unknown, origin: string): Widget {
  const record = payload && typeof payload === "object" ? payload as Record<string, unknown> : {};
  const items = Array.isArray(record.items) ? record.items : [];
  const network = Array.isArray(record.network) ? record.network as Partial<WidgetEndpoint>[] : [];
  const created = Date.parse(String(record.createdAt ?? ""));
  return {
    id: String(record.id ?? ""),
    type: String(record.type ?? ""),
    title: typeof record.title === "string" && record.title ? record.title : undefined,
    intent: typeof record.intent === "string" && record.intent ? record.intent : undefined,
    network: network.map(endpoint => ({ url: String(endpoint.url ?? ""), intent: String(endpoint.intent ?? "") })),
    createdAt: Number.isFinite(created) ? created : 0,
    valid: record.valid === true,
    error: typeof record.error === "string" && record.error ? record.error : undefined,
    items: items.map(item => {
      const value = item && typeof item === "object" ? item as Record<string, unknown> : {};
      const url = String(value.url ?? "");
      return {
        name: String(value.name ?? "item"),
        mime: String(value.mime ?? ""),
        width: typeof value.width === "number" ? value.width : undefined,
        height: typeof value.height === "number" ? value.height : undefined,
        url: url.startsWith("/") && origin ? origin + url : url,
      };
    }),
  };
}

function originOf(endpoint: string): string {
  try {
    return new URL(endpoint).origin;
  } catch {
    return "";
  }
}
