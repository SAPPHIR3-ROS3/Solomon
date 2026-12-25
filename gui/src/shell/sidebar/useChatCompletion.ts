import { useState } from "react";
import { forgetProjectChatActivity } from "../../projects/chatActivity";
import { expandProjectSidebar, refreshProjectSidebar, type ProjectSidebarData } from "../../projects/projects";
import { postJSON } from "../../platform";

const COLLAPSED_KEY = "solomon:completed-chats-collapsed";
const COMPLETED_STEP = 5;

function readCollapsed() {
  try {
    return window.localStorage.getItem(COLLAPSED_KEY) === "true";
  } catch {
    return false;
  }
}

export function useChatCompletion(apply: (data: ProjectSidebarData) => void) {
  const [pending, setPending] = useState<ReadonlyMap<string, boolean>>(() => new Map());
  const [error, setError] = useState("");
  const [isCollapsed, setIsCollapsed] = useState(readCollapsed);
  const [visible, setVisible] = useState(COMPLETED_STEP);

  async function reload() {
    apply(await refreshProjectSidebar());
  }

  async function change(projectID: string, chatID: string, completed: boolean) {
    setError("");
    setPending((current) => new Map(current).set(chatID, completed));
    try {
      await postJSON(`/__solomon/projects/${encodeURIComponent(projectID)}/chat-completion`, { chatID, completed }, "Unable to update the chat");
      if (completed) forgetProjectChatActivity(projectID, chatID);
      await reload();
    } catch {
      setError(completed ? "Could not complete the chat." : "Could not reopen the chat.");
    } finally {
      setPending((current) => {
        const next = new Map(current);
        next.delete(chatID);
        return next;
      });
    }
  }

  function toggle() {
    setIsCollapsed(!isCollapsed);
    try {
      window.localStorage.setItem(COLLAPSED_KEY, String(!isCollapsed));
    } catch {
      return;
    }
  }

  async function showMore() {
    const next = visible + COMPLETED_STEP;
    apply(await expandProjectSidebar(next));
    setVisible(next);
  }

  return { change, error, isCollapsed, pending, reload, showMore, toggle, visible };
}
