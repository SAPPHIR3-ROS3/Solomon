import { fetchChatHistory, fetchLiveChat } from "./chatClient";

export const CHAT_REFERENCE = "application/x-solomon-chat-reference";

export class ChatAttachment extends File {}

export async function readChatAttachment(value: string): Promise<File> {
  const reference = JSON.parse(value);
  if (typeof reference?.projectID !== "string" || !reference.projectID ||
      typeof reference.chatID !== "string" || !reference.chatID ||
      typeof reference.title !== "string") {
    throw new Error("Invalid chat attachment");
  }

  const chat = await fetchLiveChat(reference.projectID, reference.chatID);
  const history = chat.messages.some((message) => message.historyAvailable)
    ? await fetchChatHistory(reference.projectID, reference.chatID)
    : [];
  const transcript = [...history, ...chat.messages]
    .filter((message) => message.content.trim())
    .map((message) => `${message.role === "user" ? "User" : "Assistant"}:\n${message.content}`)
    .join("\n\n");
  const title = chat.title || reference.title || "Chat";
  const name = title.replace(/[\\/\r\n]/g, "_");
  const filename = name === "." || name === ".." ? `${name}.txt` : name;
  return new ChatAttachment([`${title}\n\n${transcript}`], filename, { type: "text/plain" });
}
