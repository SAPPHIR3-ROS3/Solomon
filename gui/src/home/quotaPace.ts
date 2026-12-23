import type { QuotaBar } from "../projects/projects";

const PACE_TOLERANCE = 5;

export type QuotaSegment = { tone: "used" | "over" | "spare"; width: number };
export type QuotaPace = { even: number | null; label: string; segments: QuotaSegment[]; tone: QuotaSegment["tone"] };

export function quotaValue(bar: QuotaBar): string {
  if (bar.label === "Banked resets") return `${bar.availableResets ?? 0} available`;
  return bar.hidePercent ? "" : `${Math.round(bar.percent)}%`;
}

export function quotaPace(bar: QuotaBar, now: number): QuotaPace {
  const used = Math.max(0, Math.min(100, bar.percent));
  const even = evenPace(bar, now);
  if (used >= 100) return { even, label: "Out of usage", segments: [{ tone: "over", width: 100 }], tone: "over" };
  const steady: QuotaPace = { even, label: "", segments: [{ tone: "used", width: used }], tone: "used" };
  if (even === null) return steady;
  const gap = used - even;
  if (gap > PACE_TOLERANCE) {
    return { even, label: `Slow down · ${Math.round(gap)}% over`, segments: [{ tone: "used", width: even }, { tone: "over", width: gap }], tone: "over" };
  }
  if (gap < -PACE_TOLERANCE) {
    return { even, label: `Go faster · ${Math.round(-gap)}% spare`, segments: [{ tone: "used", width: used }, { tone: "spare", width: -gap }], tone: "spare" };
  }
  return steady;
}

function evenPace(bar: QuotaBar, now: number): number | null {
  if (!bar.resetsAt || !bar.windowSeconds) return null;
  const remaining = bar.resetsAt - now;
  if (remaining <= 0) return null;
  return Math.max(0, Math.min(100, 100 - (remaining / (bar.windowSeconds * 1000)) * 100));
}
