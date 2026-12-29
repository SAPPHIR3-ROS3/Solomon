import { useCallback, useEffect, useRef, type MutableRefObject } from "react";
import { reportGUIError } from "../../diagnostics";
import { endLiveChatTurn, postLiveChatMessage, withdrawLiveChatMessage } from "../chatClient";
import { getChat } from "../chatStore";
import type { Chat, ChatMessage } from "../chatTypes";
import { dropDeliveredMessages, isPostable, nextPostedMessage, runningScripts } from "./posting";

type Options = {
  chats: readonly Chat[];
  queues: MutableRefObject<Map<string, ChatMessage[]>>;
  queuedMessages: ReadonlyMap<string, readonly ChatMessage[]>;
  publish: () => void;
};

export function usePostedMessages({ chats, queues, queuedMessages, publish }: Options) {
  const attempts = useRef(new Map<string, string>());

  // The message can be removed or sent as a new turn while a request is under way.
  // Take the request back then, or it would act on a turn it was not meant for.
  const request = useCallback(async (chat: Chat, message: ChatMessage, send: typeof postLiveChatMessage): Promise<boolean> => {
    const isQueued = () => queues.current.get(chat.id)?.some((candidate) => candidate.id === message.id) ?? false;
    if (!chat.projectID || !isQueued() || !await send(chat.projectID, chat.id, message)) return false;
    if (isQueued()) return true;
    await withdrawLiveChatMessage(chat.projectID, chat.id, message.id);
    return false;
  }, [queues]);

  useEffect(() => {
    let changed = false;
    for (const [chatID, queue] of [...queues.current]) {
      const chat = getChat(chatID);
      if (!chat) continue;
      const remaining = dropDeliveredMessages(chat, queue);
      if (remaining.length !== queue.length) {
        changed = true;
        if (remaining.length) queues.current.set(chatID, remaining);
        else queues.current.delete(chatID);
      }
      const message = nextPostedMessage(chat, remaining, attempts.current);
      if (!message || !chat.projectID) continue;
      attempts.current.set(message.id, runningScripts(chat));
      void request(chat, message, postLiveChatMessage)
        .catch((reason: unknown) => reportGUIError(reason, "background-refresh"));
    }
    if (changed) publish();
  }, [chats, queuedMessages, queues, publish, request]);

  const withdraw = useCallback((chatID: string, messageID: string) => {
    const projectID = getChat(chatID)?.projectID;
    if (!attempts.current.delete(messageID) || !projectID) return;
    void withdrawLiveChatMessage(projectID, chatID, messageID)
      .catch((reason: unknown) => reportGUIError(reason, "background-refresh"));
  }, []);

  const deliverNow = useCallback(async (chat: Chat, message: ChatMessage): Promise<boolean> => {
    attempts.current.set(message.id, runningScripts(chat));
    if (isPostable(message) && await request(chat, message, postLiveChatMessage)) return true;
    return request(chat, message, (projectID, chatID) => endLiveChatTurn(projectID, chatID, message.id));
  }, [request]);

  return { withdraw, deliverNow };
}
