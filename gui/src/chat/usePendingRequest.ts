import { useEffect, useState } from "react";
import { jsonErrorMessage, sendJSON, serverEndpoint } from "../platform";

export function usePendingRequest<Request extends { id: string }>(path: string, project: string, chat: string, running: boolean) {
  const [requests, setRequests] = useState<Request[]>([]);
  const target = `${path}?${new URLSearchParams({ project, chat })}`;
  useEffect(() => {
    const controller = new AbortController();
    let timer: ReturnType<typeof setTimeout>;
    async function refresh() {
      let isSupported = true;
      try {
        const response = await fetch(await serverEndpoint(target), { signal: controller.signal });
        isSupported = response.status !== 404;
        if (response.ok) {
          const data = await response.json();
          if (!controller.signal.aborted) setRequests(Array.isArray(data) ? data : []);
        }
      } catch {
      } finally {
        if (isSupported && !controller.signal.aborted) timer = setTimeout(refresh, running ? 650 : 2000);
      }
    }
    void refresh();
    return () => { controller.abort(); clearTimeout(timer); };
  }, [target, running]);

  async function answer(body: { id: string; [field: string]: unknown }, failure: string) {
    const response = await sendJSON(target, body);
    if (!response.ok) throw new Error(await jsonErrorMessage(response) ?? failure);
    setRequests((current) => current.filter((entry) => entry.id !== body.id));
  }
  return { request: requests.at(0), answer };
}
