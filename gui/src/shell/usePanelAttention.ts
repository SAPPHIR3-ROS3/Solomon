import { useEffect, useState } from "react";
import { fetchChatActivity } from "./ActiveAgentsPage";
import type { AwaitingInput } from "./sidebar/awaitingInput";
import type { AppUpdate } from "./useAppUpdate";
import { useHelperUpdateStatus } from "./useHelperUpdate";

export const CHAT_ACTIVITY_POLL_MS = 1000;

function updateNeedsAction(phase: string | undefined): boolean {
  return phase === "available" || phase === "ready";
}

export function usePanelAttention(appUpdate: AppUpdate, focusedChatID: string | null): string {
  const [awaitingInput, setAwaitingInput] = useState<AwaitingInput[]>([]);
  const helperUpdate = useHelperUpdateStatus();
  useEffect(() => {
    let cancelled = false;
    let timer: number | undefined;
    const poll = async () => {
      try {
        const next = await fetchChatActivity();
        if (!cancelled) setAwaitingInput(next.awaitingInput);
      } catch {
      } finally {
        if (!cancelled) timer = window.setTimeout(() => void poll(), CHAT_ACTIVITY_POLL_MS);
      }
    };
    void poll();
    return () => { cancelled = true; window.clearTimeout(timer); };
  }, []);
  if (awaitingInput.some((entry) => entry.chatID !== focusedChatID)) return "a chat needs your input";
  if (updateNeedsAction(appUpdate.status?.phase) || updateNeedsAction(helperUpdate.status?.phase)) return "an update is available";
  return "";
}
