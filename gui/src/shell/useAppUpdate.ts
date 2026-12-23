import { useEffect, useRef, useState } from "react";
import { serverEndpoint } from "../platform";

type UpdateStatus = {
  current: string;
  downloaded?: number;
  total?: number;
  latest?: string;
  phase: "idle" | "checking" | "available" | "downloading" | "ready" | "installing" | "restarting";
  error?: string;
  notice?: string;
  helper?: string;
};

// Bound both the response and its body: a connection left open during restart
// must not stop all subsequent status checks.
export async function updateRequest<T extends { error?: string } = UpdateStatus>(init: RequestInit = {}, signal?: AbortSignal, path = "/__solomon/update") {
  const controller = new AbortController();
  const abort = () => controller.abort();
  signal?.addEventListener("abort", abort, { once: true });
  if (signal?.aborted) controller.abort();
  const timeout = window.setTimeout(abort, 10_000);
  try {
    return await new Promise<T>((resolve, reject) => {
      const onAbort = () => reject(new Error("Update request aborted."));
      controller.signal.addEventListener("abort", onAbort, { once: true });
      if (controller.signal.aborted) onAbort();
      const request = async () => {
        const endpoint = await serverEndpoint(path);
        if (controller.signal.aborted) throw new Error("Update request aborted.");
        const response = await fetch(endpoint, {
          ...init, cache: "no-store", signal: controller.signal,
        });
        const next: T = await response.json();
        if (!response.ok) throw new Error(next.error || "Unable to update Solomon. Try again.");
        return next;
      };
      void request().then(resolve, reject).finally(() => {
        controller.signal.removeEventListener("abort", onAbort);
      });
    });
  } catch (cause) {
    if (controller.signal.aborted && !signal?.aborted) {
      throw new Error("Update request timed out. Try again.");
    }
    throw cause;
  } finally {
    window.clearTimeout(timeout);
    signal?.removeEventListener("abort", abort);
  }
}

export function useUpdateEndpoint<T extends { phase: string; error?: string }>(path: string, activePhases: string[], idleDelay: number, failureDelay: number, fallbackError: string) {
  const [status, setStatus] = useState<T | null>(null);
  const [error, setError] = useState("");
  const [pending, setPending] = useState(false);
  const actionInFlight = useRef(false);
  const actionVersion = useRef(0);

  useEffect(() => {
    const controller = new AbortController();
    let timer: number | undefined;
    const poll = async () => {
      let delay = idleDelay;
      const version = actionVersion.current;
      try {
        const next = await updateRequest<T>({}, controller.signal, path);
        if (controller.signal.aborted) return;
        if (!actionInFlight.current && version === actionVersion.current) {
          setStatus(next);
          setError("");
        }
        if (activePhases.includes(next.phase)) delay = 2000;
      } catch {
        delay = failureDelay;
      } finally {
        if (!controller.signal.aborted) timer = window.setTimeout(() => void poll(), delay);
      }
    };
    if (status?.phase) {
      timer = window.setTimeout(() => void poll(), activePhases.includes(status.phase) ? 2000 : idleDelay);
    } else {
      void poll();
    }
    return () => { controller.abort(); window.clearTimeout(timer); };
  }, [status?.phase]);

  async function post(body: Record<string, unknown>, silent = false) {
    if (actionInFlight.current) return;
    actionInFlight.current = true;
    actionVersion.current += 1;
    setPending(true);
    setError("");
    try {
      setStatus(await updateRequest<T>({
        method: "POST", headers: { "Content-Type": "application/json" },
        body: JSON.stringify(body),
      }, undefined, path));
    } catch (cause) {
      if (!silent) setError(cause instanceof Error ? cause.message : fallbackError);
    } finally {
      actionInFlight.current = false;
      setPending(false);
    }
  }

  return { status, error, pending, post };
}

export function useAppUpdate() {
  const update = useUpdateEndpoint<UpdateStatus>("/__solomon/update", ["checking", "downloading", "installing", "restarting"], 30_000, 2000, "Unable to update Solomon. Try again.");
  const { status } = update;
  const busy = update.pending || status?.phase === "downloading" || status?.phase === "installing" || status?.phase === "restarting";

  async function act() {
    if (!status || busy) return;
    await update.post({ action: status.phase === "ready" ? "install" : "download" });
  }

  return { status, error: update.error, busy, act };
}

export type AppUpdate = ReturnType<typeof useAppUpdate>;
