export type AwaitingInput = { chatID: string; projectID: string };

export function awaitingInputFromPayload(value: unknown): AwaitingInput[] {
  if (!Array.isArray(value)) return [];
  return value.flatMap((entry) => (
    entry && typeof entry.chatID === "string" && typeof entry.projectID === "string"
      ? [{ chatID: entry.chatID, projectID: entry.projectID }]
      : []
  ));
}

export function awaitingInputMarkers({ awaitingInput, focusedChatID, hasMoreChats, isProjectOpen, projectID, visibleChatIDs }: {
  awaitingInput: AwaitingInput[];
  focusedChatID: string | null;
  hasMoreChats: boolean;
  isProjectOpen: boolean;
  projectID: string;
  visibleChatIDs: string[];
}): { chatIDs: Set<string>; folder: boolean; showMore: boolean } {
  const waiting = awaitingInput.filter((entry) => entry.projectID === projectID && entry.chatID !== focusedChatID).map((entry) => entry.chatID);
  if (!isProjectOpen) return { chatIDs: new Set(), folder: waiting.length > 0, showMore: false };
  const chatIDs = new Set(waiting.filter((chatID) => visibleChatIDs.includes(chatID)));
  const isHidden = chatIDs.size < waiting.length;
  return { chatIDs, folder: isHidden && !hasMoreChats, showMore: isHidden && hasMoreChats };
}
