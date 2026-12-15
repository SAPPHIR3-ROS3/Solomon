import { useEffect, useRef, useState } from "react";
import { updateRequest } from "./useAppUpdate";

type HelperUpdateStatus = {
  phase: "idle" | "checking" | "available" | "downloading" | "ready" | "installing";
  tag?: string;
  current_revision?: number;
  latest_revision?: number;
  downloaded?: number;
  total?: number;
  automatic?: boolean;
  auto_install?: boolean;
  error?: string;
};

const path = "/__solomon/helper-update";
const activePhases = new Set(["checking", "downloading", "installing"]);

export function helperUpdateLabel(status: HelperUpdateStatus) {
  if (!status.tag) return "";
  return status.latest_revision && status.latest_revision > 1 ? `${status.tag} r${status.latest_revision}` : status.tag;
}

export function useHelperUpdate() {
  const [status, setStatus] = useState<HelperUpdateStatus | null>(null);
  const [error, setError] = useState("");
  const [pending, setPending] = useState(false);
  const actionInFlight = useRef(false);
  const actionVersion = useRef(0);

  useEffect(() => {
    const controller = new AbortController();
    let timer: number | undefined;
    const poll = async () => {
      let delay = 60_000;
      const version = actionVersion.current;
      try {
        const next = await updateRequest<HelperUpdateStatus>({}, controller.signal, path);
        if (controller.signal.aborted) return;
        if (!actionInFlight.current && version === actionVersion.current) {
          setStatus(next);
          setError("");
        }
        if (activePhases.has(next.phase)) delay = 2000;
      } catch {
        delay = 10_000;
      } finally {
        if (!controller.signal.aborted) timer = window.setTimeout(() => void poll(), delay);
      }
    };
    if (status?.phase) {
      timer = window.setTimeout(() => void poll(), activePhases.has(status.phase) ? 2000 : 60_000);
    } else {
      void poll();
    }
    return () => { controller.abort(); window.clearTimeout(timer); };
  }, [status?.phase]);

  const busy = pending || status?.phase === "downloading" || status?.phase === "installing";

  async function post(action: "download" | "install", automatic = false) {
    if (actionInFlight.current) return;
    actionInFlight.current = true;
    actionVersion.current += 1;
    setPending(true);
    setError("");
    try {
      setStatus(await updateRequest<HelperUpdateStatus>({
        method: "POST", headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ action, automatic }),
      }, undefined, path));
    } catch (cause) {
      if (!automatic) setError(cause instanceof Error ? cause.message : "Unable to update solomonh. Try again.");
    } finally {
      actionInFlight.current = false;
      setPending(false);
    }
  }

  useEffect(() => {
    if (status?.phase === "ready" && status.auto_install) void post("install", true);
  }, [status?.phase, status?.auto_install]);

  async function act() {
    if (!status || busy) return;
    await post(status.phase === "ready" ? "install" : "download");
  }

  return { status, error, busy, act };
}

export type HelperUpdate = ReturnType<typeof useHelperUpdate>;
