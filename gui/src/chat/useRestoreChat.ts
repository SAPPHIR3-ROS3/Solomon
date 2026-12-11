import { useEffect, useRef } from "react";
import { fetchProjectSidebarData, type Project } from "../projects/projects";
import { agentPagePath } from "../shell/agentLocation";
import { getRememberedActiveChat } from "./chatStore";

export function useRestoreChat(openChat: (project: Project, chatID: string) => Promise<void>) {
  const finished = useRef(false);
  useEffect(() => {
    if (finished.current || agentPagePath() !== "/") return;
    const selection = getRememberedActiveChat();
    if (!selection) {
      finished.current = true;
      return;
    }
    const controller = new AbortController();
    const { signal } = controller;
    const cancel = () => { finished.current = true; controller.abort(); };
    window.addEventListener("pointerdown", cancel, { capture: true, signal });
    window.addEventListener("keydown", cancel, { capture: true, signal });
    void fetchProjectSidebarData().then(async ({ projects }) => {
      if (signal.aborted) return;
      cancel();
      if (agentPagePath() !== "/") return;
      const project = projects.find(({ id }) => id === selection.projectID);
      if (project) await openChat(project, selection.chatID);
    }).catch(() => { if (!signal.aborted) cancel(); });
    return () => controller.abort();
  }, [openChat]);
}
