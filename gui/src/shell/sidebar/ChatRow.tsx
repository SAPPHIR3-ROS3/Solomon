import type { ComponentProps, HTMLAttributes } from "react";
import { ChatPin } from "./Pins";
import { ChatListButton, CheckIcon } from "./elements";
import { SubagentStack } from "./SubagentStack";

type ChatRowProps = {
  button: ComponentProps<typeof ChatListButton>;
  onComplete?: () => void;
  onTogglePin: () => void;
  pinned: boolean;
  row: HTMLAttributes<HTMLDivElement>;
  subagentProviders: string[];
};

export function ChatRow({ button, onComplete, onTogglePin, pinned, row, subagentProviders }: ChatRowProps) {
  const isBusy = Boolean(button.isWorking || button.isAwaitingInput);
  return (
    <div {...row} className={`${row.className ?? ""}${onComplete ? " has-footer" : ""}`}>
      <ChatListButton {...button} />
      <ChatPin pinned={pinned} timeLabel={button.timeLabel} toggle={onTogglePin} />
      {onComplete ? (
        <div className="side-panel-chat-footer">
          <SubagentStack providers={subagentProviders} />
          {!pinned ? (
            <button aria-label="Complete chat" className="side-panel-chat-complete" disabled={isBusy} onClick={onComplete}
              title={isBusy ? "Available when the chat finishes" : "Move to Completed"} type="button">
              <CheckIcon />Complete
            </button>
          ) : null}
        </div>
      ) : null}
    </div>
  );
}
