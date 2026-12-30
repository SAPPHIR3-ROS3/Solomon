import { useCallback, useEffect, useRef, useState } from "react";
import { getChat } from "../chatStore";
import type { Chat, ChatMessage } from "../chatTypes";
import { removeQueuedMessage } from "../messageDeletion";
import { moveToFront, startsNextTurn, withoutSendNow } from "./posting";
import { usePostedMessages } from "./usePostedMessages";

type Options = {
  chats: readonly Chat[];
  streamingChatIDs: ReadonlySet<string>;
  isSettling: (chatID: string) => boolean;
  // requeue takes the message back when the server refuses it because the chat is busy.
  send: (chat: Chat, message: ChatMessage, requeue: () => void) => void;
  setError: (message: string) => void;
};

export function useMessageQueue({ chats, streamingChatIDs, isSettling, send, setError }: Options) {
  const queues = useRef(new Map<string, ChatMessage[]>());
  const [queuedMessages, setQueuedMessages] = useState<Map<string, ChatMessage[]>>(() => new Map());

  const publish = useCallback(() => setQueuedMessages(new Map(queues.current)), []);

  const start = useCallback((chat: Chat, message: ChatMessage) => {
    send(chat, message, () => {
      queues.current.set(chat.id, withoutSendNow([message, ...(queues.current.get(chat.id) ?? [])]));
      publish();
    });
  }, [publish, send]);

  const sendNext = useCallback((chat: Chat) => {
    const queue = queues.current.get(chat.id);
    if (!queue?.length) return;
    const [message, ...remaining] = queue;
    if (remaining.length) queues.current.set(chat.id, remaining);
    else queues.current.delete(chat.id);
    publish();
    start(chat, message);
  }, [publish, start]);

  const enqueueOrSend = useCallback((chat: Chat, message: ChatMessage) => {
    const isRunning = isSettling(chat.id) || chat.status === "running";
    if (!isRunning && !queues.current.has(chat.id)) {
      start(chat, message);
      return;
    }
    queues.current.set(chat.id, [...(queues.current.get(chat.id) ?? []), message]);
    publish();
    if (!isRunning) sendNext(chat);
  }, [isSettling, publish, sendNext, start]);

  const { withdraw, deliverNow } = usePostedMessages({ chats, queues, queuedMessages, publish });

  useEffect(() => {
    for (const [chatID, queue] of [...queues.current]) {
      const chat = getChat(chatID);
      // Wait for the stream and its final snapshot before starting the next turn.
      // A requested stop must finish on the server before the next turn starts.
      if (!chat?.projectID || isSettling(chatID) || !startsNextTurn(chat, queue)) continue;
      sendNext(chat);
    }
  }, [chats, streamingChatIDs, queuedMessages, isSettling, sendNext]);

  const remove = useCallback((chatID: string, messageID: string) => {
    const removed = removeQueuedMessage(queues.current, chatID, messageID);
    if (removed) {
      withdraw(chatID, messageID);
      publish();
    }
    return removed;
  }, [publish, withdraw]);

  const sendNow = useCallback((chatID: string, messageID: string) => {
    const chat = getChat(chatID);
    const queue = queues.current.get(chatID);
    const message = queue?.find((candidate) => candidate.id === messageID);
    if (!chat?.projectID || !queue || !message || message.sendNow) return;
    queues.current.set(chatID, moveToFront(queue, messageID));
    publish();
    if (chat.status !== "running") {
      if (!isSettling(chatID)) sendNext(chat);
      return;
    }
    const release = () => {
      const current = queues.current.get(chatID);
      if (!current?.some((candidate) => candidate.id === messageID && candidate.sendNow)) return;
      queues.current.set(chatID, withoutSendNow(current));
      publish();
    };
    void deliverNow(chat, message).then((accepted) => {
      if (!accepted) release();
    }).catch((reason: unknown) => {
      release();
      setError(reason instanceof Error ? reason.message : "Unable to send message");
    });
  }, [deliverNow, isSettling, publish, sendNext, setError]);

  const forget = useCallback((chatID: string) => {
    queues.current.delete(chatID);
    publish();
  }, [publish]);

  return { queuedMessages, enqueueOrSend, forget, publish, remove, sendNow };
}
