import type { LiveChat } from "./chatClient";
import type { Chat, ChatMessage } from "./chatTypes";
import { chatPresentationKey } from "./chatPresentationKey";

const ARCHIVE_PREFIX = "m-archive-";

export function isArchivedMessage(message: { id?: string }): boolean {
  return message.id?.startsWith(ARCHIVE_PREFIX) ?? false;
}

export function currentMessages(chat: Chat): ChatMessage[] {
  return chat.messages.filter((message) => !isArchivedMessage(message));
}

export function historyHeadID(messages: { archivedFrom?: string; id?: string; kind?: string }[]): string {
  const head = messages.find((message) => message.kind !== "compaction") ?? messages[0];
  return head?.archivedFrom ?? head?.id ?? "";
}

// A compaction seen while the chat is open keeps its messages on screen as local archive entries.
export function retainArchive(previous: Chat, next: LiveChat): { previous: Chat; next: LiveChat } {
  const known = new Set(previous.knownCompactionIDs ?? []);
  for (const message of previous.messages) if (message.kind === "compaction") known.add(message.id);
  const latestKnown = Math.max(-1, ...[...known].map(compactionNumber));
  const nextIDs = next.messages.filter((message) => message.kind === "compaction").map((message) => message.id);
  const latest = Math.max(-1, ...nextIDs.map(compactionNumber));
  const started = latest > latestKnown;
  if (started) previous = { ...previous, messages: archiveMessages(previous.messages, next.messages, latest) };
  const history = started || nextIDs.some((id) => known.has(id))
    ? previous.messages.filter((message) => isArchivedMessage(message) && !next.messages.some((candidate) => candidate.id === message.id))
    : [];
  for (const id of nextIDs) known.add(id);
  const hasUnloaded = previous.messages.some((message) => message.historyAvailable);
  return {
    previous,
    next: {
      ...next,
      knownCompactionIDs: known.size ? [...known] : undefined,
      messages: history.length
        ? [...history.map((message) => message.historyAvailable ? { ...message, historyAvailable: false } : message),
          ...next.messages.map((message) => message.historyAvailable ? { ...message, historyAvailable: hasUnloaded } : message)]
        : next.messages,
    },
  };
}

function archiveMessages(messages: ChatMessage[], next: ChatMessage[], compaction: number): ChatMessage[] {
  const users = next.filter((message) => message.role === "user");
  let end = messages.length;
  while (end > 0 && messages[end - 1].role === "user" && users.some((user) => user.content.trim() === messages[end - 1].content.trim())) end--;
  return [
    ...messages.slice(0, end).flatMap((message, index) => {
      if (message.kind === "compaction") return message.historyAvailable ? [message] : [];
      if (isArchivedMessage(message)) return [message];
      return [{
        ...message,
        archivedFrom: message.id,
        id: `${ARCHIVE_PREFIX}live-${compaction}-${index}`,
        presentationID: message.presentationID ?? (message.checkpointSeq === undefined ? message.id : undefined),
        streamTurn: undefined,
      }];
    }),
    ...messages.slice(end),
  ];
}

// Checkpoints restart after a compaction, so new messages need keys that differ from the archived ones.
export function separatePresentationKeys(messages: ChatMessage[]): ChatMessage[] {
  const archived = new Set(messages.filter(isArchivedMessage).map(chatPresentationKey));
  if (!archived.size) return messages;
  const compaction = messages.find((message) => message.kind === "compaction")?.id ?? "current";
  return messages.map((message) => !isArchivedMessage(message) && archived.has(chatPresentationKey(message))
    ? { ...message, presentationID: `${compaction}:${message.id}` }
    : message);
}

export function collapseArchive<T extends Chat>(chat: T): T {
  if (!chat.messages.some((message) => message.archivedFrom !== undefined)) return chat;
  return {
    ...chat,
    messages: currentMessages(chat).map((message) => message.kind === "compaction" ? { ...message, historyAvailable: true } : message),
  };
}

export function historyCursor(chat: Chat) {
  const first = chat.messages.find(isArchivedMessage);
  const match = /^m-archive-(live-)?(\d+)-(\d+)$/.exec(first?.id ?? "");
  let snapshot = match ? Number(match[2]) : compactionNumber(chat.messages.find((message) => message.kind === "compaction")?.id ?? "");
  let before = match && !match[1] ? Number(match[3]) : -1;
  if (match?.[1] || before === 0) {
    snapshot--;
    before = -1;
  }
  return `snapshot=${Math.max(0, snapshot)}&before=${before}`;
}

export function prependHistory(chat: Chat, earlier: ChatMessage[], hasMore = false): Chat {
  const existing = new Set(chat.messages.map((message) => message.id));
  const firstLive = Number(/^m-archive-live-(\d+)-/.exec(chat.messages.find((message) => message.archivedFrom !== undefined)?.id ?? "")?.[1] ?? Infinity);
  const older = earlier.filter((message) => !existing.has(message.id) && Number(/^m-archive-(\d+)-/.exec(message.id)?.[1] ?? 0) < firstLive);
  if (!older.length && !chat.messages.some((message) => message.historyAvailable)) return chat;
  return {
    ...chat,
    messages: [...older.map((message) => ({ ...message, presentationID: message.id })), ...chat.messages.map((message) => message.historyAvailable && !hasMore ? { ...message, historyAvailable: false } : message)],
  };
}

function compactionNumber(id: string): number {
  return Number(/^compaction-(\d+)$/.exec(id)?.[1] ?? -1);
}
