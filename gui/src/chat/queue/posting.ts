import { isSlashCommand } from "../slashCommands";
import type { Chat, ChatMessage } from "../chatTypes";

export function runningScripts(chat: Chat): string {
  return chat.messages.flatMap((message) => message.toolCalls ?? [])
    .filter((tool) => tool.async && tool.status === "running" && tool.result)
    .map((tool) => tool.id)
    .join(" ");
}

export function dropDeliveredMessages(chat: Chat, queue: readonly ChatMessage[]): ChatMessage[] {
  const delivered = new Set(chat.messages.flatMap((message) => message.requestID ?? []));
  return queue.filter((message) => !delivered.has(message.id));
}

export function nextPostedMessage(chat: Chat, queue: readonly ChatMessage[], attempts: ReadonlyMap<string, string>): ChatMessage | undefined {
  if (chat.status !== "running") return undefined;
  const scripts = runningScripts(chat);
  if (!scripts) return undefined;
  for (const message of queue) {
    if (!isPostable(message)) return undefined;
    if (attempts.get(message.id) !== scripts) return message;
  }
  return undefined;
}

// A failed run holds the queue, so that one error does not use up every message.
// A message the user asked to send now goes out anyway.
export function startsNextTurn(chat: Chat, queue: readonly ChatMessage[]): boolean {
  if (chat.status === "running") return false;
  return chat.status !== "error" || Boolean(queue[0]?.sendNow);
}

export function isPostable(message: ChatMessage): boolean {
  const content = message.content.trim();
  return Boolean(content) && !isSlashCommand(content) && !content.startsWith("!") && !message.images?.length && !message.clips?.length;
}

export function moveToFront(queue: readonly ChatMessage[], messageID: string): ChatMessage[] {
  const target = queue.find((message) => message.id === messageID);
  if (!target) return [...queue];
  return [{ ...target, sendNow: true }, ...withoutSendNow(queue.filter((message) => message !== target))];
}

export function withoutSendNow(queue: readonly ChatMessage[]): ChatMessage[] {
  return queue.map((message) => message.sendNow ? { ...message, sendNow: undefined } : message);
}
