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
      void postLiveChatMessage(chat.projectID, chatID, message)
        .catch((reason: unknown) => reportGUIError(reason, "background-refresh"));
    }
    if (changed) publish();
  }, [chats, queuedMessages, queues, publish]);

  const withdraw = useCallback((chatID: string, messageID: string) => {
    const projectID = getChat(chatID)?.projectID;
    if (!attempts.current.delete(messageID) || !projectID) return;
    void withdrawLiveChatMessage(projectID, chatID, messageID)
      .catch((reason: unknown) => reportGUIError(reason, "background-refresh"));
  }, []);

  const deliverNow = useCallback(async (chat: Chat, message: ChatMessage): Promise<boolean> => {
    if (!chat.projectID) return false;
    attempts.current.set(message.id, runningScripts(chat));
    if (isPostable(message) && await postLiveChatMessage(chat.projectID, chat.id, message)) return true;
    return attempts.current.has(message.id) && endLiveChatTurn(chat.projectID, chat.id, message.id);
  }, []);

  return { withdraw, deliverNow };
}
