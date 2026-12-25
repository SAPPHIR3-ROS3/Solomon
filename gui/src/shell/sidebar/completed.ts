import type { Project, ProjectChatSummary } from "../../projects/projects";

export type CompletedChat = { chat: ProjectChatSummary; project: Project };

export function splitCompletedChats(projects: Project[], pending: ReadonlyMap<string, boolean>, isLive: (chatID: string) => boolean) {
  const completed: CompletedChat[] = [];
  let hidden = 0;
  const active = new Map(projects.map((project) => {
    hidden += Math.max(0, (project.completedCount ?? 0) - project.chats.filter((chat) => chat.completed).length);
    const chats = project.chats.filter((chat) => {
      const isCompleted = (pending.get(chat.id) ?? chat.completed ?? false) && !project.pinnedChats?.includes(chat.id) && !isLive(chat.id);
      if (isCompleted) completed.push({ chat, project });
      return !isCompleted;
    });
    return [project.id, chats];
  }));
  completed.sort((left, right) => (Date.parse(right.chat.lastMessageAt) || 0) - (Date.parse(left.chat.lastMessageAt) || 0));
  return { active, completed, total: completed.length + hidden };
}
