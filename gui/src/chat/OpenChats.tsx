import { Activity, useRef, type ComponentProps, type ReactNode } from "react";
import { WorkspaceFilesProvider } from "../editor/WorkspaceFiles";
import type { Project, ProjectDirectoryEntry } from "../projects/projects";
import { ChatView } from "../shell/pages";
import type { Chat } from "./chatTypes";
import type { PreparedChat } from "./usePreparedChat";

const KEPT_CHATS = 4;

type OpenChatsProps = Omit<ComponentProps<typeof ChatView>, "chat"> & {
  chats: Chat[];
  chat: Chat | null;
  onOpenFile: (entry: ProjectDirectoryEntry) => void;
  prepared: PreparedChat | null;
  project: Project | null;
};

const chatKey = (chat: Chat) => JSON.stringify([chat.projectID, chat.id]);

// Recent chats stay mounted but hidden, so returning to one does not rebuild
// its transcript. A hidden chat keeps its last element and never re-renders.
export function OpenChats({ chats, chat, onOpenFile, prepared, project, ...view }: OpenChatsProps) {
  const kept = useRef(new Map<string, ReactNode>());
  const upcoming = useRef<{ chat: Chat; element: ReactNode } | null>(null);
  const element = (shown: Chat, owner: Project | null, props: typeof view) => (
    <WorkspaceFilesProvider project={owner} onOpen={onOpenFile}>
      <ChatView {...props} chat={shown} />
    </WorkspaceFilesProvider>
  );
  const visible = chat ? chatKey(chat) : "";
  const known = new Set(chats.map(chatKey));
  for (const key of kept.current.keys()) {
    if (!known.has(key)) kept.current.delete(key);
  }
  if (chat) {
    kept.current.delete(visible);
    kept.current.set(visible, element(chat, project, view));
    while (kept.current.size > KEPT_CHATS) kept.current.delete(kept.current.keys().next().value!);
  }
  const next = prepared && chats.find((candidate) => candidate.id === prepared.chatID && candidate.projectID === prepared.project.id);
  if (!prepared || !next || kept.current.has(chatKey(next))) {
    upcoming.current = null;
  } else if (upcoming.current?.chat !== next) {
    upcoming.current = {
      chat: next,
      element: element(next, prepared.project, {
        ...view, branch: next.branch, isStreaming: false, openSubagentRequest: null, queuedMessages: undefined,
        workspaceName: next.workspaceName, workspacePath: next.workspacePath, worktree: next.worktree,
      }),
    };
  }
  const mounted = [...kept.current];
  if (upcoming.current) mounted.push([chatKey(upcoming.current.chat), upcoming.current.element]);
  return mounted.sort(([left], [right]) => left < right ? -1 : 1).map(([key, content]) => (
    <Activity key={key} mode={key === visible ? "visible" : "hidden"}>{content}</Activity>
  ));
}
