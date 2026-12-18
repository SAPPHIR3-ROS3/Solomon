import { serverEndpoint } from "./platform";

const reasonKey = "solomon.reload-reason";
const hiddenKey = "solomon.hidden-at";
const sessionKey = "solomon.page-session";

export function markReload(reason: string): void {
  try { sessionStorage.setItem(reasonKey, reason); } catch { /* Private mode keeps no reason. */ }
}

function takeReason(): string {
  try {
    const reason = sessionStorage.getItem(reasonKey) ?? "";
    sessionStorage.removeItem(reasonKey);
    if (!reason && sessionStorage.getItem("solomon.startup-retry")) return "startup-retry";
    return reason;
  } catch {
    return "";
  }
}

function hiddenFor(): number {
  try {
    const hiddenAt = Number(localStorage.getItem(hiddenKey));
    return hiddenAt > 0 ? Math.max(0, Date.now() - hiddenAt) : -1;
  } catch {
    return -1;
  }
}

function newSession(): boolean {
  try {
    const fresh = !sessionStorage.getItem(sessionKey);
    sessionStorage.setItem(sessionKey, "1");
    return fresh;
  } catch {
    return true;
  }
}

function trackVisibility(): void {
  const markHidden = () => { try { localStorage.setItem(hiddenKey, String(Date.now())); } catch { /* Ignore storage failures. */ } };
  const markVisible = () => { try { localStorage.removeItem(hiddenKey); } catch { /* Ignore storage failures. */ } };
  document.addEventListener("visibilitychange", () => { if (document.hidden) markHidden(); else markVisible(); });
  window.addEventListener("pageshow", () => { if (!document.hidden) markVisible(); });
}

export function reportPageLoad(): void {
  const entry = performance.getEntriesByType?.("navigation")[0] as PerformanceNavigationTiming | undefined;
  const event = {
    navigation: entry?.type ?? "unknown",
    reason: takeReason(),
    hidden_ms: hiddenFor(),
    new_session: newSession(),
    standalone: window.matchMedia?.("(display-mode: standalone)").matches || (navigator as Navigator & { standalone?: boolean }).standalone === true,
    visible: !document.hidden,
  };
  trackVisibility();
  if (!document.hidden) { try { localStorage.removeItem(hiddenKey); } catch { /* Ignore storage failures. */ } }
  void (async () => {
    try {
      await fetch(await serverEndpoint("/__solomon/client-page-load"), {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(event),
        keepalive: true,
      });
    } catch { /* Diagnostics never block startup. */ }
  })();
}
