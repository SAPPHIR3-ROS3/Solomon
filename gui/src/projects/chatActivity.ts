import type { Project } from "./projects";

export const PROJECT_CHAT_ACTIVITY_EVENT = "solomon:project-chat-activity";

const sentMessages = new Map<string, Map<string, number>>();

export function recordProjectChatActivity(projectID: string, chatID: string): void {
  const chats = sentMessages.get(projectID) ?? new Map();
  chats.set(chatID, Date.now());
  sentMessages.set(projectID, chats);
  window.dispatchEvent(new CustomEvent(PROJECT_CHAT_ACTIVITY_EVENT));
}

export function forgetProjectChatActivity(projectID: string, chatID: string): void {
  sentMessages.get(projectID)?.delete(chatID);
}

// Keep local sends visible even when an in-flight sidebar request returns an
// older snapshot, or when the daemon has not saved the running turn yet.
export function applyProjectChatActivity(projects: Project[]): Project[] {
  return projects.map((project) => {
    const activity = sentMessages.get(project.id);
    if (!activity) return project;
    let reopened = 0;
    const chats = project.chats.map((chat) => {
      const sent = activity.get(chat.id);
      if (sent === undefined) return chat;
      if (chat.completed) reopened++;
      return { ...chat, ...(chat.completed ? { completed: false } : {}), lastMessageAt: new Date(sent).toISOString() };
    });
    return { ...project, ...(reopened ? { completedCount: (project.completedCount ?? 0) - reopened } : {}), chats };
  }).sort((left, right) => latestActivity(right) - latestActivity(left));
}

function latestActivity(project: Project): number {
  return project.chats.reduce((latest, chat) => Math.max(latest, Date.parse(chat.lastMessageAt) || 0), 0);
}
