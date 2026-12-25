import { reportGUIError } from "../diagnostics";
import { useEffect, type RefObject } from "react";
import { fetchChangedLiveChat, preserveLiveWorkState } from "./chatClient";
import { setSnapshotVersion, snapshotVersion } from "./snapshotVersions";
import { getChat, saveChat } from "./chatStore";
import type { Chat } from "./chatTypes";

export function useSubagentRefresh(chat: Chat | null, active: boolean, deleting: RefObject<Set<string>>, streams: RefObject<Map<string, AbortController>>) {
  useEffect(() => {
    if (!chat?.projectID || !active) return;
    const projectID = chat.projectID;
    const chatID = chat.id;
    const workspace = {
      workspaceName: chat.workspaceName,
      workspacePath: chat.workspacePath,
      branch: chat.branch,
      worktree: chat.worktree,
    };
    return startRefresh(async (signal) => {
      if (streams.current.has(chatID) || deleting.current.has(chatID)) return;
      const current = getChat(chatID);
      if (current?.status === "running") return;
      const latest = await fetchChangedLiveChat(projectID, chatID, snapshotVersion(current), signal);
      if (!latest || signal.aborted || deleting.current.has(chatID) || streams.current.has(chatID) || getChat(chatID) !== current) return;
      setSnapshotVersion(saveChat({ ...(current ? preserveLiveWorkState(current, latest) : latest), ...workspace }), snapshotVersion(latest));
    });
  }, [chat?.id, chat?.projectID, chat?.workspaceName, chat?.workspacePath, chat?.branch, chat?.worktree, active, deleting, streams]);
}

export function startRefresh(task: (signal: AbortSignal) => Promise<void>) {
  const controller = new AbortController();
  let timer: number;
  const refresh = async () => {
    try {
      await task(controller.signal);
    } catch (error) {
 if (!controller.signal.aborted) reportGUIError(error, "background-refresh");
    } finally {
      if (!controller.signal.aborted) timer = window.setTimeout(refresh, 1000);
    }
  };
  timer = window.setTimeout(refresh, 1000);
  return () => {
    controller.abort();
    window.clearTimeout(timer);
  };
}
