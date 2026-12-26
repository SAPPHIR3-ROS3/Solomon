import { useRef, useState } from "react";
import { notifyError } from "../notifications/store";
import { getCachedCurrentModel, type ModelChoice } from "../projects/models";
import { PROJECTS_CHANGED_EVENT, saveFastMode, saveReasoningEffort } from "../projects/projects";
import { updateLiveChatModel } from "./chatClient";
import { getChat, updateChat } from "./chatStore";
import type { Chat, ChatModel } from "./chatTypes";

export function useChatModel(chat: Chat) {
  const [defaultModel, setDefaultModel] = useState(getCachedCurrentModel);
  const request = useRef(0);
  const writes = useRef<Promise<void>>(Promise.resolve());

  function save(next: ChatModel, write: () => Promise<Partial<ChatModel>>): Promise<void> {
    const previous = getChat(chat.id)?.model;
    const requestID = ++request.current;
    const show = (model: ChatModel | undefined) => {
      if (requestID === request.current) updateChat(chat.id, (current) => ({ ...current, model }));
    };
    show(next);
    writes.current = writes.current.then(write).then((saved) => show({ ...next, ...saved }), (reason: unknown) => {
      show(previous);
      notifyError(reason instanceof Error ? reason.message : "Unable to save chat model");
    });
    return writes.current;
  }

  async function selectModel(choice: ModelChoice) {
    const projectID = chat.projectID;
    if (!projectID) return;
    const next = { provider: choice.provider, model: choice.model };
    await save({ ...getChat(chat.id)?.model, ...next }, () => updateLiveChatModel(projectID, chat.id, next));
  }

  async function changeModelMode(change: Pick<ChatModel, "reasoningEffort" | "fastMode">) {
    const model = getChat(chat.id)?.model;
    if (!model) return;
    await save({ ...model, ...change }, async () => {
      if (change.reasoningEffort !== undefined) await saveReasoningEffort(change.reasoningEffort, model);
      if (change.fastMode !== undefined) await saveFastMode(change.fastMode, model);
      window.dispatchEvent(new CustomEvent(PROJECTS_CHANGED_EVENT));
      return change;
    });
  }

  return { selectedModel: chat.model ?? defaultModel, setDefaultModel, selectModel, changeModelMode };
}
