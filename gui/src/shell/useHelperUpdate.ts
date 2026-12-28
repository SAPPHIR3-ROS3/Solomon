import { useEffect } from "react";
import { useUpdateEndpoint } from "./useAppUpdate";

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


export function helperUpdateLabel(status: HelperUpdateStatus) {
  if (!status.tag) return "";
  return status.latest_revision && status.latest_revision > 1 ? `${status.tag} r${status.latest_revision}` : status.tag;
}

export function useHelperUpdateStatus() {
  return useUpdateEndpoint<HelperUpdateStatus>("/__solomon/helper-update", ["checking", "downloading", "installing"], 60_000, 10_000, "Unable to update solomonh. Try again.");
}

export function useHelperUpdate() {
  const update = useHelperUpdateStatus();
  const { status } = update;
  const busy = update.pending || status?.phase === "downloading" || status?.phase === "installing";

  useEffect(() => {
    if (status?.phase === "ready" && status.auto_install) void update.post({ action: "install", automatic: true }, true);
  }, [status?.phase, status?.auto_install]);

  async function act() {
    if (!status || busy) return;
    await update.post({ action: status.phase === "ready" ? "install" : "download", automatic: false });
  }

  return { status, error: update.error, busy, act };
}

export type HelperUpdate = ReturnType<typeof useHelperUpdate>;
