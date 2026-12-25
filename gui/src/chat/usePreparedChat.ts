import { useCallback, useEffect, useRef, useState } from "react";
import type { Project } from "../projects/projects";
import { fetchLiveChat } from "./chatClient";
import { getChat, saveChat } from "./chatStore";
import { setSnapshotVersion, snapshotVersion } from "./snapshotVersions";

export type PreparedChat = { chatID: string; project: Project };

// Loads the chat under the pointer, so that opening it only has to show it.
export function usePreparedChat() {
  const [prepared, setPrepared] = useState<PreparedChat | null>(null);
  const request = useRef<AbortController | null>(null);
  const prepareChat = useCallback((project: Project, chatID: string) => {
    request.current?.abort();
    const controller = new AbortController();
    request.current = controller;
    const load = async () => {
      if (!getChat(chatID)) {
        const chat = await fetchLiveChat(project.id, chatID, controller.signal);
        if (controller.signal.aborted) return;
        if (!getChat(chatID)) setSnapshotVersion(saveChat({ ...chat, workspaceName: project.name, workspacePath: project.path }), snapshotVersion(chat));
      }
      setPrepared({ chatID, project });
    };
    // Opening the chat reports its own errors.
    void load().catch(() => {});
  }, []);
  useEffect(() => () => request.current?.abort(), []);
  return { prepared, prepareChat };
}
