import { serverEndpoint } from "./platform";
import { markReload } from "./reloadDiagnostics";

// A temporary outage or a same-version restart keeps the loaded page.
// A new frontend (version, source build, mode, or dev server) reloads it.
export function daemonRestartTracker(): (payload: unknown) => boolean {
  let generation = "";
  return (payload) => {
    const health = payload as { ok?: boolean; server?: { pid?: number; started_at?: string; version?: string; source_tree?: string; mode?: string; vite_url?: string; dev_directory?: string } } | null;
    if (!health?.ok || typeof health.server?.pid !== "number" || typeof health.server.started_at !== "string" || typeof health.server.version !== "string") return false;
    const next = JSON.stringify([health.server.version, health.server.source_tree ?? "", health.server.mode ?? "normal", health.server.vite_url ?? "", health.server.dev_directory ?? ""]);
    const changed = generation !== "" && next !== generation;
    generation = next;
    return changed;
  };
}

export function watchDaemonLifecycle(onRestart: () => void): () => void {
  const restarted = daemonRestartTracker();
  let stopped = false;
  let timer: number | undefined;
  let request: AbortController | undefined;
  const check = async () => {
    request = new AbortController();
    const timeout = window.setTimeout(() => request?.abort(), 4000);
    try {
      const response = await fetch(await serverEndpoint("/health"), { cache: "no-store", signal: request.signal });
      if (response.ok && restarted(await response.json()) && !stopped) {
        stopped = true;
        markReload("daemon-restart");
        onRestart();
      }
    } catch {
      // Wait for the coordinator to finish before reloading the frontend.
    } finally {
      window.clearTimeout(timeout);
      if (!stopped) timer = window.setTimeout(() => { void check(); }, 2000);
    }
  };
  void check();
  return () => {
    stopped = true;
    window.clearTimeout(timer);
    request?.abort();
  };
}
