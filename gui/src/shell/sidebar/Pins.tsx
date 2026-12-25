import { useEffect, useRef, useState, type DragEvent as ReactDragEvent } from "react";
import { serverEndpoint } from "../../platform";
import { invalidateProjectSidebarDataCache, type Project } from "../../projects/projects";

type PinAction = "pin" | "unpin" | "swap";

export function visibleProjectChats(project: Project, limit = Number.POSITIVE_INFINITY) {
  const ranks = new Map((project.pinnedChats ?? []).map((id, index) => [id, index]));
  const pinned = project.chats.filter((chat) => ranks.has(chat.id))
    .sort((left, right) => ranks.get(left.id)! - ranks.get(right.id)!);
  const recent = project.chats.filter((chat) => !ranks.has(chat.id))
    .sort((left, right) => (Date.parse(right.lastMessageAt) || 0) - (Date.parse(left.lastMessageAt) || 0));
  return [...pinned, ...recent.slice(0, Math.max(1, limit - pinned.length))];
}

export function useChatPins(update: (projectID: string, pins: string[]) => void) {
  const [error, setError] = useState("");
  const pending = useRef(Promise.resolve());
  function change(projectID: string, action: PinAction, chatID: string, targets: (string | undefined)[] = [undefined]) {
    pending.current = pending.current.then(async () => {
      for (const target of targets) if (!await save(projectID, action, chatID, target)) return;
    });
    return pending.current;
  }
  async function save(projectID: string, action: PinAction, chatID: string, target?: string) {
    setError("");
    try {
      const response = await fetch(await serverEndpoint(`/__solomon/projects/${encodeURIComponent(projectID)}/chat-pins`), {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ action, chatID, target }),
      });
      if (!response.ok) throw new Error(String(response.status));
      update(projectID, await response.json());
      invalidateProjectSidebarDataCache();
      return true;
    } catch {
      setError("Could not update pinned chats.");
      return false;
    }
  }
  return { change, error };
}

type PinTarget = { chatID: string; edge: "before" | "after" };
type PinDrag = { projectID: string; chatID: string; container: HTMLElement; target?: PinTarget; order?: string[] };

function pinnedRows(container: HTMLElement) {
  return [...container.querySelectorAll<HTMLElement>("[data-pinned-chat]")]
    .map((row) => ({ chatID: row.dataset.pinnedChat!, box: row.getBoundingClientRect() }));
}

function pinTargetAt({ container, chatID }: PinDrag, { clientX, clientY }: DragEvent): PinTarget | undefined {
  const rows = pinnedRows(container);
  const source = rows.findIndex((row) => row.chatID === chatID);
  const first = rows[0]?.box;
  const last = rows[rows.length - 1]?.box;
  if (source < 0 || clientX < first.left || clientX > first.right || clientY < first.top || clientY > last.bottom) return undefined;
  const gap = rows.filter(({ box }) => clientY > box.top + box.height / 2).length;
  if (gap === source || gap === source + 1) return undefined;
  return gap < source ? { chatID: rows[gap].chatID, edge: "before" } : { chatID: rows[gap - 1].chatID, edge: "after" };
}

export function usePinDrag(change: ReturnType<typeof useChatPins>["change"]) {
  const [drag, setDrag] = useState<PinDrag | null>(null);
  const changeRef = useRef(change);
  changeRef.current = change;

  useEffect(() => {
    if (!drag || drag.order) return;
    const over = (event: DragEvent) => {
      const target = pinTargetAt(drag, event);
      if (target) {
        event.preventDefault();
        if (event.dataTransfer) event.dataTransfer.dropEffect = "move";
      }
      if (target?.chatID !== drag.target?.chatID || target?.edge !== drag.target?.edge) setDrag({ ...drag, target });
    };
    const drop = (event: DragEvent) => {
      const target = pinTargetAt(drag, event);
      if (!target) return;
      event.preventDefault();
      const ids = pinnedRows(drag.container).map((row) => row.chatID);
      const from = ids.indexOf(drag.chatID);
      const to = ids.indexOf(target.chatID);
      const crossed = from < to ? ids.slice(from + 1, to + 1) : ids.slice(to, from).reverse();
      const order = ids.filter((id) => id !== drag.chatID);
      order.splice(to, 0, drag.chatID);
      const saving = { ...drag, target: undefined, order };
      setDrag(saving);
      void changeRef.current(drag.projectID, "swap", drag.chatID, crossed)
        .finally(() => setDrag((current) => current === saving ? null : current));
    };
    const end = () => setDrag((current) => current?.order ? current : null);
    window.addEventListener("dragenter", over);
    window.addEventListener("dragover", over);
    window.addEventListener("drop", drop);
    window.addEventListener("dragend", end);
    return () => {
      window.removeEventListener("dragenter", over);
      window.removeEventListener("dragover", over);
      window.removeEventListener("drop", drop);
      window.removeEventListener("dragend", end);
    };
  }, [drag]);

  function start(event: ReactDragEvent<HTMLElement>, projectID: string, chatID: string) {
    const row = event.currentTarget;
    const container = row.parentElement;
    if (!container) return;
    const box = row.getBoundingClientRect();
    row.classList.add("is-chat-dragging");
    event.dataTransfer.setDragImage(row, event.clientX - box.left, event.clientY - box.top);
    event.dataTransfer.effectAllowed = "copyMove";
    event.dataTransfer.setData("application/x-solomon-pinned-chat", chatID);
    window.setTimeout(() => setDrag({ projectID, chatID, container }));
  }

  return {
    ordered: (project: Project) => drag?.order && drag.projectID === project.id ? { ...project, pinnedChats: drag.order } : project,
    row: (projectID: string, chatID: string, pinned: boolean) => {
      const edge = drag?.projectID === projectID && drag.target?.chatID === chatID ? drag.target.edge : undefined;
      const isDragging = drag?.projectID === projectID && drag.chatID === chatID && !drag.order;
      return {
        className: `side-panel-chat-row${isDragging ? " is-chat-dragging" : ""}${edge ? ` is-pin-${edge}` : ""}`,
        "data-pinned-chat": pinned ? chatID : undefined,
        onDragStart: (event: ReactDragEvent<HTMLElement>) => start(event, projectID, chatID),
      };
    },
  };
}

export function ChatPin({ pinned, timeLabel, toggle }: {
  pinned: boolean; timeLabel: string; toggle: () => void;
}) {
  return (
    <button aria-label={pinned ? "Unpin chat" : "Pin chat"} aria-pressed={pinned}
      className="side-panel-chat-pin" draggable={pinned} onClick={toggle}
      title={pinned ? "Unpin chat (drag to reorder)" : "Pin chat"} type="button">
      <span aria-hidden="true">{timeLabel}</span>
      <svg aria-hidden="true" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8">
        <path d="M16 3 21 8l-3 1-3 4v3l-2 2-7-7 2-2h3l4-3zM9 15l-6 6" />
      </svg>
    </button>
  );
}
