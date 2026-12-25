import type { ComponentProps } from "react";
import { ChatListButton, ChevronIcon, ReopenIcon } from "./elements";
import type { CompletedChat } from "./completed";

type CompletedChatsProps = {
  button: (entry: CompletedChat) => ComponentProps<typeof ChatListButton>;
  chats: CompletedChat[];
  isCollapsed: boolean;
  onReopen: (entry: CompletedChat) => void;
  onShowMore: () => void;
  onToggle: () => void;
  total: number;
  visible: number;
};

export function CompletedChats({ button, chats, isCollapsed, onReopen, onShowMore, onToggle, total, visible }: CompletedChatsProps) {
  if (!total) return null;
  return (
    <section aria-label="Completed chats" className="side-panel-completed">
      <button aria-expanded={!isCollapsed} className="side-panel-completed-trigger" onClick={onToggle} type="button">
        <span>Completed</span>
        <small>{total}</small>
        <ChevronIcon />
      </button>
      {!isCollapsed ? <div className="side-panel-completed-list">
        {chats.slice(0, visible).map((entry) => (
          <div className="side-panel-chat-row" key={entry.chat.id}>
            <ChatListButton {...button(entry)} detail={entry.project.name} />
            <button aria-label="Reopen chat" className="side-panel-chat-reopen" onClick={() => onReopen(entry)} title="Reopen chat" type="button">
              <ReopenIcon />
            </button>
          </div>
        ))}
        {total > visible ? <button className="side-panel-show-more" onClick={onShowMore} type="button">Show more</button> : null}
      </div> : null}
    </section>
  );
}
