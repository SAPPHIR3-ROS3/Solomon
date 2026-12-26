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

function isPostable(message: ChatMessage): boolean {
  const content = message.content.trim();
  return Boolean(content) && !isSlashCommand(content) && !content.startsWith("!") && !message.images?.length && !message.clips?.length;
}
