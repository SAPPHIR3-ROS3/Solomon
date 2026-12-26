import { CloseIcon, SendNowIcon } from "../ChatIcons";
import { ChatImageAttachments } from "../ChatMessageParts";
import type { ChatMessage } from "../chatTypes";
import { decorateText } from "../rehypeImageTags";
import "./style.css";

function renderPreview(text: string) {
  return decorateText({ type: "text", value: text }).map((part, index) =>
    part.type === "text" ? part.value : (
      <span className={(part.properties.className as string[]).join(" ")} key={index}>
        {part.children.map((child) => child.type === "text" ? child.value : "")}
      </span>
    ),
  );
}

type MessageQueueProps = {
  messages: readonly ChatMessage[];
  onRemove: (messageID: string) => void;
  onSendNow: (messageID: string) => void;
};

export function MessageQueue({ messages, onRemove, onSendNow }: MessageQueueProps) {
  if (!messages.length) return null;

  return (
    <div className="chat-pending-panel">
      <div aria-hidden="true" className="chat-composer-background chat-pending-background" />
      <ul aria-label="Queued messages" aria-live="polite" className="chat-pending-messages">
        {messages.map((message, index) => {
          const firstLine = message.content.trimStart().split(/[\r\n]/, 1)[0].trimEnd();
          const images = (message.images ?? []).filter((image) => image.kind !== "file" && image.kind !== "video");
          const attachments = [...(message.images ?? []).map((image) => image.tag || image.name), ...(message.clips ?? []).map(() => "Terminal output")];
          const extraTags = firstLine ? images.flatMap(({ tag }) => tag && !firstLine.includes(tag) ? [tag] : []) : [];
          return (
            <li className="chat-pending-row" key={message.id}>
              <div className="chat-pending-content">
                {images.length > 0 ? <ChatImageAttachments fit images={images} /> : null}
                <div className="chat-pending-preview">{renderPreview(firstLine || attachments.join(", ") || "Queued message")}</div>
                {extraTags.length > 0 ? <div className="chat-pending-preview">{renderPreview(extraTags.join(" "))}</div> : null}
              </div>
              <button
                aria-label={`Send queued message ${index + 1} now`}
                aria-pressed={Boolean(message.sendNow)}
                className="chat-send-queued-message"
                onClick={() => onSendNow(message.id)}
                title={message.sendNow ? "Sending after the current tool call" : "Send after the current tool call"}
                type="button"
              >
                <SendNowIcon />
              </button>
              <button
                aria-label={`Remove queued message ${index + 1}`}
                className="chat-delete-message"
                onClick={() => onRemove(message.id)}
                title="Remove from queue"
                type="button"
              >
                <CloseIcon />
              </button>
            </li>
          );
        })}
      </ul>
    </div>
  );
}
