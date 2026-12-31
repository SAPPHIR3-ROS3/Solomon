import { serverEndpoint } from "../platform";

export type Kind = "fact" | "decision" | "preference" | "rule";
export type Memory = { id: string; kind: Kind; text: string; quote?: string; keywords?: string; wing: string; room: string; roomId: string; project: string; pending?: boolean; updated_at: string; why?: string };
export type Room = { id: string; wing: string; name: string; memories: number };
export type Neighbor = { id: string; link?: string; outgoing?: boolean; why: string; text: string };
export type Version = { position: number; kind: Kind; text: string; wing: string; room: string; replaced_at: string };
export type Source = { project: string; chat: string; title: string };
export type Page = { memory?: Memory; room?: Room; memories?: Memory[]; versions?: Version[]; neighbors?: Neighbor[]; sources?: Source[] };
export type Overview = { rooms: Room[]; waiting: Memory[]; latest: Memory[] };
export type Edit = { kind: Kind; text: string; keywords: string; wing: string; room: string; everywhere: boolean };
export type Status = { enabled: boolean; read: number; remaining: number; skipped: number; failed: number; saved: number; reading?: string; waiting?: string; next_at?: string; problem?: string; urgent?: number; hours_left: number; search_by_meaning?: Meaning };
export type Meaning = { state: "off" | "downloading" | "indexing" | "ready" | "failed"; percent?: number; missing?: number; problem?: string };

async function request<Result>(path: string, method = "GET", body?: unknown): Promise<Result> {
  const response = await fetch(await serverEndpoint(`/__solomon/memories${path}`), {
    cache: "no-store", method, ...(body === undefined ? {} : { headers: { "Content-Type": "application/json" }, body: JSON.stringify(body) }),
  });
  const payload = await response.json().catch(() => null);
  if (!response.ok || !payload) throw new Error(typeof payload?.error === "string" ? payload.error : "Unable to reach the memory");
  return payload;
}

export const fetchOverview = () => request<Overview>("");
export const searchMemories = async (query: string) => (await request<{ memories: Memory[] }>(`?${new URLSearchParams({ query })}`)).memories;
export const fetchPage = (id: string) => request<Page>(`/${encodeURIComponent(id)}`);
export const editMemory = (id: string, edit: Edit) => request<Memory>(`/${id}`, "PATCH", edit);
export const forgetMemory = (id: string) => request<unknown>(`/${id}`, "DELETE");
export const approveRule = (rule: Memory) => request<Memory>(`/${rule.id}/approve`, "POST", { text: rule.text });
export const restoreVersion = (id: string, position: number) => request<Memory>(`/${id}/restore`, "POST", { position });
export const fetchStatus = () => request<Status>("/progress");
export const readChatsNow = (chats: number) => request<Status>("/progress", "POST", { read_now: chats });
export const obsidian = (mode: string, dir: string) => request<number>("/obsidian", "POST", { mode, dir });
export type Preview = { Items: { Kind: string; Text: string; Quote: string }[]; Token: string; Saved: number; Skipped: number };
export const importNotes = (app: string, text: string, confirm?: string) => request<Preview>("/import", "POST", { app, text, confirm });
