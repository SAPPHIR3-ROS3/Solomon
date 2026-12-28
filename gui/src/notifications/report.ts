import { nativeBindings, serverEndpoint } from "../platform";
import { recentClientErrors } from "./store";

type PendingReport = { note: string; clientErrors: string[] };

const directEndpoint = "https://solomon-reports.sapphir3ros3.workers.dev/reports";
const storageKey = "solomon:pending-reports";
const pendingLimit = 5;
const sent = "Report sent.";
const saved = "Report saved. Solomon will send it by itself as soon as the connection works.";
const redactions: Array<[RegExp, string]> = [
  [/[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+\.[A-Za-z]{2,}/g, "<email>"],
  [/\bBearer\s+\S+/gi, "Bearer <secret>"],
  [/\b(?:sk|pk|api|key|token)[-_][A-Za-z0-9_-]{8,}\b/g, "<secret>"],
  [/\?[^\s"'?#]*=[^\s"']*/g, "?<query>"],
  [/(?:[A-Za-z]:\\|\/|~\/)(?:[\w.+@~-]+[/\\])+[\w.+@~-]*/g, "<path>"],
  [/\b[A-Za-z0-9+/_-]{40,}={0,2}/g, "<secret>"],
  [/\b(?:\d{1,3}\.){3}\d{1,3}\b/g, "<ip>"],
];

let pendingInMemory: PendingReport[] = [];
let resending = false;

function pendingReports(): PendingReport[] {
  try { return JSON.parse(localStorage.getItem(storageKey) ?? "[]"); } catch { return pendingInMemory; }
}

function keepPending(reports: PendingReport[]) {
  pendingInMemory = reports.slice(-pendingLimit);
  try {
    if (pendingInMemory.length) localStorage.setItem(storageKey, JSON.stringify(pendingInMemory));
    else localStorage.removeItem(storageKey);
  } catch { /* The reports stay in memory. */ }
}

async function sendThroughSolomon(report: PendingReport): Promise<string> {
  const bridge = nativeBindings()?.ServerBridge;
  if (bridge?.SendReport) return await bridge.SendReport(report.note, report.clientErrors) ? saved : sent;
  const alive = await fetch(await serverEndpoint("/__solomon/notifications"), { signal: AbortSignal.timeout(5000) });
  if (!alive.ok) throw new Error("Solomon does not answer");
  const response = await fetch(await serverEndpoint("/__solomon/report"), {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(report),
    signal: AbortSignal.timeout(100_000),
  });
  const payload = await response.json().catch(() => ({}));
  if (!response.ok) throw new Error(payload.error || "Unable to send report");
  return payload.saved ? saved : sent;
}

async function sendDirectly(report: PendingReport, failure: unknown): Promise<string> {
  const lines = [...report.clientErrors, `${new Date().toISOString()} error sent by the browser, Solomon failed: ${failure}`];
  const logs = lines.map((line) => "[gui] " + redactions.reduce((text, [pattern, mask]) => text.replace(pattern, mask), line)).join("\n");
  const response = await fetch(directEndpoint, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ sentAt: new Date().toISOString(), version: "browser", os: navigator.platform, note: report.note, logs, memory: "" }),
    signal: AbortSignal.timeout(15_000),
  });
  if (!response.ok) throw new Error(`Report was rejected: ${response.status}`);
  return sent;
}

export async function sendReport(note: string): Promise<string> {
  const report = { note, clientErrors: recentClientErrors() };
  try {
    return await sendThroughSolomon(report);
  } catch (failure) {
    try {
      return await sendDirectly(report, failure);
    } catch {
      keepPending([...pendingReports(), report]);
      return saved;
    }
  }
}

export async function resendReports(): Promise<void> {
  if (resending || !pendingReports().length) return;
  resending = true;
  try {
    for (let report = pendingReports()[0]; report; report = pendingReports()[0]) {
      await sendThroughSolomon(report);
      keepPending(pendingReports().slice(1));
    }
  } catch { /* The next notification update tries again. */ } finally {
    resending = false;
  }
}
