import type { Chat } from "./chatTypes";

const versions = new WeakMap<Chat, string>();

// A version belongs to one exact chat object: any local change drops it and
// the next load transfers the whole transcript again.
export function snapshotVersion(chat: Chat | null | undefined): string | undefined {
  return chat ? versions.get(chat) : undefined;
}

export function setSnapshotVersion<T extends Chat>(chat: T, version: string | undefined): T {
  if (version) versions.set(chat, version);
  return chat;
}
