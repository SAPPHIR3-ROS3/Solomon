import { useEffect, useState } from "react";
import { fetchNextPrompt } from "./chatClient";

// Returns the message that the daemon predicts the user will send next in an idle chat.
export function useNextPrompt(projectID: string | undefined, chatID: string, lastMessageID: string | undefined, idle: boolean): string {
  const [prediction, setPrediction] = useState<{ key: string; text: string }>();
  const key = projectID && lastMessageID && idle ? JSON.stringify([projectID, chatID, lastMessageID]) : "";
  useEffect(() => {
    if (!projectID || !key) {
      setPrediction(undefined);
      return;
    }
    const controller = new AbortController();
    // A prediction is a convenience: without one the composer keeps its usual placeholder.
    void fetchNextPrompt(projectID, chatID, controller.signal)
      .then((text) => { if (!controller.signal.aborted) setPrediction({ key, text }); })
      .catch(() => undefined);
    return () => controller.abort();
  }, [projectID, chatID, key]);
  return prediction && prediction.key === key ? prediction.text : "";
}
