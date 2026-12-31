import { fileAccessLevels, webAccessLevels, usageAccessLevels, type FileAccessLevel, type WebAccessLevel, type UsageAccessLevel } from "./permissionDefaults";
import { chatRequest, contextualChatError } from "./chatRequest";
import { notifyNotification } from "../notifications/store";
import { measureNavigation, measureNavigationSync } from "./navigationPerformance";
import { initialClient, serverEndpoint } from "../platform";
import type { ComposerImageAttachment } from "./composerTypes";
export { applyLiveStreamEvent, preserveLiveWorkState } from "./events";
import { arrayValue, objectValue, stringValue, firstString, messageFromPayload, dateToMilliseconds, chatStatusFromPayload, subchatStatusFromPayload } from "./payload";
import { setSnapshotVersion } from "./snapshotVersions";
import type { Chat, ChatImage, ChatMessage, ChatModel, ChatPermissions, ChatToolResult } from "./chatTypes";

export type ChatImageInput = {
  kind?: "image" | "file";
  tag?: string;
  data: string;
  name: string;
};

export type ChatClipInput = {
  end: number;
  start: number;
  tag: string;
  text: string;
};

export type LiveChat = Chat & {
  source: "daemon";
  projectID: string;
  subchatStatus?: ChatToolResult["subchatStatus"];
};

export type ChatStreamEvent = Record<string, unknown>;

export type ChatStreamEventHandler = (event: ChatStreamEvent, replay?: boolean, imageOrigin?: string) => void;

export async function fetchChatHistory(projectID: string, chatID: string): Promise<Chat["messages"]> {
  return (await fetchHistoryPage(projectID, chatID, "")).messages;
}

export async function fetchHistoryPage(projectID: string, chatID: string, cursor: string) {
  const endpoint = await serverEndpoint(`${chatPath(projectID, chatID)}/history${cursor ? "?" + cursor : ""}`);
  const response = await chatRequest("Unable to load earlier messages", endpoint, { cache: "no-store" });
  const payload = await readResponsePayload(response, "Unable to load earlier messages");
  const origin = assetOrigin(endpoint);
  const messages = arrayValue(objectValue(payload).messages).flatMap((message, index) => {
    const parsed = messageFromPayload(message, index, origin);
    return parsed ? [parsed] : [];
  });
  return { messages, hasMore: objectValue(payload).hasMore === true };
}

export async function fetchLiveChat(projectID: string, chatID: string, signal?: AbortSignal, navigationID?: number): Promise<LiveChat> {
  const chat = await fetchChangedLiveChat(projectID, chatID, undefined, signal, navigationID);
  if (!chat) throw new Error("Unable to load chat: the server returned no transcript");
  return chat;
}

// Resolves null when the server still has the version the caller already shows.
export async function fetchChangedLiveChat(projectID: string, chatID: string, known: string | undefined, signal?: AbortSignal, navigationID?: number): Promise<LiveChat | null> {
  const endpoint = await measureNavigation(navigationID, "chat.endpoint", () => serverEndpoint(chatPath(projectID, chatID)));
  const query = known ? `?known=${encodeURIComponent(known)}` : "";
  const response = await measureNavigation(navigationID, "chat.headers", () => chatRequest("Unable to load chat", endpoint + query, { cache: "no-store", signal }));
  if (response.status === 204) return null;
  const payload = await readResponsePayload(response, "Unable to load chat", navigationID);
  return measureNavigationSync(navigationID, "chat.normalize", () => setSnapshotVersion(
    liveChatFromPayload(payload, projectID, assetOrigin(endpoint)),
    stringValue(objectValue(payload).version) || undefined,
  ));
}

export async function createLiveChat(projectID: string, title = "", signal?: AbortSignal, permissions?: ChatPermissions, model?: ChatModel): Promise<LiveChat> {
  const endpoint = await serverEndpoint(`${projectChatsPath(projectID)}`);
  const response = await chatRequest("Unable to create chat", endpoint, {
    body: JSON.stringify({ title: title.trim() || undefined, ...permissions, provider: model?.provider, model: model?.model }),
    headers: { "Content-Type": "application/json" },
    method: "POST",
    signal,
  });
  const payload = await readResponsePayload(response, "Unable to create chat");
  return liveChatFromPayload(payload, projectID, assetOrigin(endpoint));
}

// Resolves true when the command starts an agent turn and belongs in a new chat.
export async function sendProjectCommand(projectID: string, content: string, signal?: AbortSignal): Promise<boolean> {
  const response = await chatRequest("Unable to run command", await serverEndpoint(projectID ? `${projectChatsPath(projectID).replace(/\/chats$/, "")}/commands` : "/__solomon/commands"), {
    body: JSON.stringify({ content, surface: initialClient().surface }),
    headers: { "Content-Type": "application/json" },
    method: "POST",
    signal,
  });
  const payload = objectValue(await readResponsePayload(response, "Unable to run command"));
  if (Array.isArray(payload.notifications)) {
    for (const item of payload.notifications) {
      const notification = objectValue(item);
      if (typeof notification.message === "string") notifyNotification(notification.message, stringValue(notification.level) || "system");
    }
  }
  return payload.open_chat === true;
}

export async function updateLiveChatPermissions(projectID: string, chatID: string, permissions: ChatPermissions): Promise<ChatPermissions> {
  const endpoint = await serverEndpoint(`${chatPath(projectID, chatID)}/permissions`);
  const operation = "Unable to save chat permissions";
  const response = await chatRequest(operation, endpoint, {
    body: JSON.stringify(permissions),
    headers: { "Content-Type": "application/json" },
    method: "PATCH",
  });
  const saved = objectValue(await readResponsePayload(response, operation));
  return {
    ...(typeof saved.fileAccess === "string" && { fileAccess: fileAccessLevels.find((level) => level === saved.fileAccess) }),
    ...(typeof saved.usageAccess === "string" && { usageAccess: usageAccessLevels.find((level) => level === saved.usageAccess) }),
    ...(typeof saved.webAccess === "string" && { webAccess: webAccessLevels.find((level) => level === saved.webAccess) }),
  };
}

export async function updateLiveChatModel(projectID: string, chatID: string, choice: ChatModel): Promise<ChatModel> {
  const operation = "Unable to save chat model";
  const response = await chatRequest(operation, await serverEndpoint(`${chatPath(projectID, chatID)}/model`), {
    body: JSON.stringify({ provider: choice.provider, model: choice.model }),
    headers: { "Content-Type": "application/json" },
    method: "PUT",
  });
  const saved = chatModelFromPayload(await readResponsePayload(response, operation));
  if (!saved) throw new Error(`${operation}: invalid response`);
  return saved;
}

export async function renameLiveChat(projectID: string, chatID: string, title: string): Promise<LiveChat> {
  const endpoint = await serverEndpoint(chatPath(projectID, chatID));
  const response = await chatRequest("Unable to rename chat", endpoint, {
    body: JSON.stringify({ title }),
    headers: { "Content-Type": "application/json" },
    method: "PATCH",
  });
  const payload = await readResponsePayload(response, "Unable to rename chat");
  return liveChatFromPayload(payload, projectID, assetOrigin(endpoint));
}

export async function fetchNextPrompt(projectID: string, chatID: string, signal: AbortSignal): Promise<string> {
  const response = await fetch(await serverEndpoint(`${chatPath(projectID, chatID)}/suggestion`), { cache: "no-store", signal });
  return response.ok ? stringValue(objectValue(await response.json()).suggestion) : "";
}

export async function deleteLiveChat(projectID: string, chatID: string): Promise<void> {
  const endpoint = await serverEndpoint(chatPath(projectID, chatID));
  await readResponsePayload(await chatRequest("Unable to delete chat", endpoint, { method: "DELETE" }), "Unable to delete chat");
}

export async function deleteLiveChatMessage(projectID: string, chatID: string, messageID: string): Promise<LiveChat> {
  const endpoint = await serverEndpoint(`${chatPath(projectID, chatID)}/messages/${encodeURIComponent(messageID)}`);
  const response = await chatRequest("Unable to delete message", endpoint, { method: "DELETE" });
  const payload = await readResponsePayload(response, "Unable to delete message");
  return liveChatFromPayload(payload, projectID, assetOrigin(endpoint));
}

export async function stopLiveChat(projectID: string, chatID: string, includeSubagents = false, requestID?: string): Promise<void> {
  const params = new URLSearchParams();
  if (includeSubagents) params.set("subagents", "true");
  if (requestID) params.set("request_id", requestID);
  const endpoint = await serverEndpoint(`${chatPath(projectID, chatID)}/stop${params.size ? `?${params}` : ""}`);
  const response = await chatRequest("Unable to stop chat", endpoint, { method: "POST" });
  await readResponsePayload(response, "Unable to stop chat");
}

export async function fetchLiveSubchat(projectID: string, subchatID: string): Promise<LiveChat> {
  const endpoint = await serverEndpoint(`${projectSubchatsPath(projectID)}/${encodeURIComponent(subchatID)}`);
  const response = await chatRequest("Unable to load subchat", endpoint, { cache: "no-store" });
  const payload = await readResponsePayload(response, "Unable to load subchat");
  return liveChatFromPayload(payload, projectID, assetOrigin(endpoint));
}

export async function controlLiveSubchat(projectID: string, subchatID: string, action: "stop" | "cancel" | "resume"): Promise<void> {
  const endpoint = await serverEndpoint(`${projectSubchatsPath(projectID)}/${encodeURIComponent(subchatID)}`);
  const response = await chatRequest("Unable to control subchat", endpoint, {
    body: JSON.stringify({ action }),
    headers: { "Content-Type": "application/json" },
    method: "POST",
  });
  await readResponsePayload(response, "Unable to control subchat");
}

export async function setRateLimitResume(projectID: string, chatID: string, armed: boolean): Promise<number | undefined> {
  const endpoint = await serverEndpoint(`${chatPath(projectID, chatID)}/rate-limit-resume`);
  const response = await chatRequest("Unable to update rate-limit resume", endpoint, { method: armed ? "POST" : "DELETE" });
  if (response.status === 204) return undefined;
  const payload = await readResponsePayload(response, "Unable to update rate-limit resume");
  return dateToMilliseconds(stringValue(objectValue(payload).scheduledAt));
}

/** The chat already runs a turn, for example one started from another window. */
export class ChatBusyError extends Error {}

export async function streamLiveChatMessage(
  projectID: string,
  chatID: string,
  content: string,
  images: ChatImageInput[],
  clips: ChatClipInput[],
  fileAccess: FileAccessLevel | undefined,
  webAccess: WebAccessLevel | undefined,
  requestID: string,
  signal: AbortSignal,
  onEvent: ChatStreamEventHandler,
  usageAccess?: UsageAccessLevel,
  model?: ChatModel,
): Promise<void> {
  const endpoint = await serverEndpoint(`${chatPath(projectID, chatID)}/messages`);
  const response = await chatRequest("Unable to send message", endpoint, {
    body: JSON.stringify({ content, images: images.filter(image => image.kind !== "file"), files: images.filter(image => image.kind === "file"), clips, fileAccess, webAccess, usageAccess, provider: model?.provider, model: model?.model, request_id: requestID, surface: initialClient().surface }),
    headers: { "Content-Type": "application/json", Accept: "text/event-stream" },
    method: "POST",
    signal,
  });
  if (response.status === 409) throw new ChatBusyError("Chat is already running");
  if (!response.ok) {
    await readResponsePayload(response, "Unable to send message");
    return;
  }
  await consumeChatStream(response, onEvent, false, assetOrigin(endpoint));
}

export async function postLiveChatMessage(projectID: string, chatID: string, message: ChatMessage): Promise<boolean> {
  const endpoint = await serverEndpoint(`${chatPath(projectID, chatID)}/posted-messages`);
  const response = await chatRequest("Unable to send message", endpoint, {
    body: JSON.stringify({ content: message.content, fileAccess: message.fileAccess, webAccess: message.webAccess, usageAccess: message.usageAccess, request_id: message.id }),
    headers: { "Content-Type": "application/json" },
    method: "POST",
  });
  return objectValue(await readResponsePayload(response, "Unable to send message")).accepted === true;
}

export async function endLiveChatTurn(projectID: string, chatID: string, messageID: string): Promise<boolean> {
  const endpoint = await serverEndpoint(`${chatPath(projectID, chatID)}/posted-messages/${encodeURIComponent(messageID)}`);
  return objectValue(await readResponsePayload(await chatRequest("Unable to send message", endpoint, { method: "PUT" }), "Unable to send message")).accepted === true;
}

export async function withdrawLiveChatMessage(projectID: string, chatID: string, messageID: string): Promise<void> {
  const endpoint = await serverEndpoint(`${chatPath(projectID, chatID)}/posted-messages/${encodeURIComponent(messageID)}`);
  await readResponsePayload(await chatRequest("Unable to remove message", endpoint, { method: "DELETE" }), "Unable to remove message");
}

export async function streamLiveChatEvents(
  projectID: string,
  chatID: string,
  startingAfter: number,
  signal: AbortSignal,
  onEvent: ChatStreamEventHandler,
): Promise<void> {
  const endpoint = await serverEndpoint(`${chatPath(projectID, chatID)}/events?starting_after=${Math.max(0, Math.floor(startingAfter))}`);
  const response = await chatRequest("Unable to reconnect chat stream", endpoint, {
    headers: { Accept: "text/event-stream" },
    method: "GET",
    signal,
  });
  if (!response.ok) {
    await readResponsePayload(response, "Unable to reconnect chat stream");
    return;
  }
  await consumeChatStream(response, onEvent, true, assetOrigin(endpoint));
}

async function consumeChatStream(
  response: Response,
  onEvent: ChatStreamEventHandler,
  replay: boolean,
  imageOrigin: string,
): Promise<void> {
  if (!response.body) throw new Error("Chat stream has no response body");
  const reader = response.body.getReader();
  const decoder = new TextDecoder();
  let buffer = "";
  while (true) {
    const { done, value } = await reader.read().catch((cause: unknown) => {
      throw contextualChatError(cause, "Chat event stream interrupted", response.url);
    });
    buffer += decoder.decode(value ?? new Uint8Array(), { stream: !done });
    const frames = buffer.split(/\r?\n\r?\n/);
    buffer = frames.pop() ?? "";
    for (const frame of frames) {
      const event = parseSSEFrame(frame);
      if (event) onEvent(event, replay, imageOrigin);
    }
    if (done) break;
  }
  const finalEvent = parseSSEFrame(buffer);
  if (finalEvent) onEvent(finalEvent, replay, imageOrigin);
}

export async function snapshotComposerImages(images: ComposerImageAttachment[]): Promise<ChatImage[]> {
  return Promise.all(images.map(async (image) => ({
    name: image.name,
    kind: image.kind,
    tag: image.tag,
    url: image.blob ? await blobToDataURL(image.blob) : image.url,
  })));
}

export function chatImageInputs(images: ChatImage[] | undefined): ChatImageInput[] {
  return (images ?? []).map((image) => ({ data: image.url, name: image.name, tag: image.tag, kind: image.kind === "video" ? undefined : image.kind }));
}

export function liveChatFromPayload(payload: unknown, projectID: string, imageOrigin = ""): LiveChat {
  const record = objectValue(payload);
  const resume = objectValue(record.rateLimitResume);
  const messages = arrayValue(record.messages).flatMap((message, index) => {
    const parsed = messageFromPayload(message, index, imageOrigin);
    return parsed ? [parsed] : [];
  });
  return {
    createdAt: dateToMilliseconds(stringValue(record.createdAt)),
    id: stringValue(record.id),
    fileAccess: fileAccessLevels.find((level) => level === record.fileAccess),
    usageAccess: usageAccessLevels.find((level) => level === record.usageAccess),
    webAccess: webAccessLevels.find((level) => level === record.webAccess),
    messages,
    model: chatModelFromPayload(record.model),
    modeSwitchTarget: record.mode === "agent" ? undefined : "agent",
    projectID,
    rateLimitNotice: stringValue(record.rateLimitNotice) || undefined,
    rateLimitResume: typeof resume.provider === "string" && typeof resume.model === "string" ? {
      provider: resume.provider,
      model: resume.model,
      reasoningEffort: stringValue(resume.reasoningEffort) || undefined,
      fastMode: typeof resume.fastMode === "boolean" ? resume.fastMode : undefined,
    } : undefined,
    rateLimitResetAt: dateToMilliseconds(stringValue(record.rateLimitResetAt)),
    rateLimitScheduledAt: dateToMilliseconds(stringValue(record.rateLimitScheduledAt)),
    runStartedAt: dateToMilliseconds(stringValue(record.runStartedAt)),
    source: "daemon",
    status: chatStatusFromPayload(record.status),
    subchatStatus: subchatStatusFromPayload(record.status),
    title: stringValue(record.title) || "Untitled chat",
    branch: stringValue(record.branch) || undefined,
    worktree: stringValue(record.worktree) || undefined,
    workspaceName: stringValue(record.workspaceName) || undefined,
    workspacePath: stringValue(record.workspacePath) || undefined,
  };
}

function chatModelFromPayload(payload: unknown): ChatModel | undefined {
  const { provider, model, reasoningEffort, fastMode } = objectValue(payload);
  if (typeof provider !== "string" || typeof model !== "string" || !provider || !model) return undefined;
  return {
    provider,
    model,
    reasoningEffort: typeof reasoningEffort === "string" ? reasoningEffort : undefined,
    fastMode: typeof fastMode === "boolean" ? fastMode : undefined,
  };
}

function parseSSEFrame(frame: string): ChatStreamEvent | null {
  const data = frame.split(/\r?\n/)
    .filter((line) => line.startsWith("data:"))
    .map((line) => line.slice(5).trimStart())
    .join("\n");
  if (!data) return null;
  try {
    const value: unknown = JSON.parse(data);
    return value && typeof value === "object" && !Array.isArray(value) ? value as ChatStreamEvent : null;
  } catch {
    return null;
  }
}

async function readResponsePayload(response: Response, fallback: string, navigationID?: number): Promise<unknown> {
  const text = await measureNavigation(navigationID, "chat.body", () => response.text().catch((cause: unknown) => { throw contextualChatError(cause, `${fallback}: response body interrupted`, response.url); }));
  let payload: unknown;
  try {
    payload = measureNavigationSync(navigationID, "chat.json", () => text ? JSON.parse(text) : undefined);
  } catch {
    payload = undefined;
  }
  if (!response.ok) {
    const rawError = objectValue(payload).error;
    const nestedError = objectValue(rawError);
    const error = typeof rawError === "string"
      ? rawError.trim()
      : firstString(nestedError, ["message", "detail", "error"]);
    const bodyText = text.trim().replace(/\s+/g, " ");
    throw new Error(`${fallback} (HTTP ${response.status}${response.statusText ? ` ${response.statusText}` : ""}): ${error || bodyText.slice(0, 500) || "Server returned no error details"}`);
  }
  return payload;
}

function projectChatsPath(projectID: string): string {
  return `/__solomon/projects/${encodeURIComponent(projectID)}/chats`;
}

function projectSubchatsPath(projectID: string): string {
  return `/__solomon/projects/${encodeURIComponent(projectID)}/subchats`;
}

function chatPath(projectID: string, chatID: string): string {
  return `${projectChatsPath(projectID)}/${encodeURIComponent(chatID)}`;
}

function assetOrigin(endpoint: string): string {
  try {
    return new URL(endpoint).origin;
  } catch {
    return "";
  }
}

function blobToDataURL(blob: Blob): Promise<string> {
  return new Promise((resolve, reject) => {
    const reader = new FileReader();
    reader.addEventListener("error", () => reject(reader.error ?? new Error("Unable to read image attachment")));
    reader.addEventListener("load", () => typeof reader.result === "string" ? resolve(reader.result) : reject(new Error("Unable to encode image attachment")));
    reader.readAsDataURL(blob);
  });
}
