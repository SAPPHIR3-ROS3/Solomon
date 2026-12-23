import { formatQuotaCountdown, type ProviderQuota } from "../projects/models";
import type { AnnouncedReset } from "../projects/announcedReset";
import type { QuotaBar } from "../projects/projects";
import { quotaPace } from "./quotaPace";

const HOUR = 60 * 60 * 1000;
const WEEK_SECONDS = 7 * 24 * 60 * 60;
const WEEK = WEEK_SECONDS * 1000;
const EARLY_LANDING = { time: 6 * HOUR, day: 30 * HOUR, reported: 30 * HOUR };

type BankedReset = { kind: "banked"; at: number; bar: QuotaBar; label: string; remaining: number };
type AnnouncedMark = { kind: "announced"; at: number; bar: QuotaBar; label: string; pin: number | null; post: string; sources: AnnouncedReset["sources"]; wasted: boolean };
export type UpcomingReset = BankedReset | AnnouncedMark;

export function upcomingReset(quota: Pick<ProviderQuota, "announcedReset" | "bars"> | undefined, now: number): UpcomingReset | null {
  const bar = quota?.bars.find(({ hidePercent, windowSeconds }) => !hidePercent && windowSeconds === WEEK_SECONDS);
  if (!quota || !bar) return null;
  const banked = bankedReset(bar, quota.bars, now);
  const announced = quota.announcedReset ? announcedMark(bar, quota.announcedReset, now) : null;
  if (!banked || !announced) return banked ?? announced;
  return banked.at < announced.at ? banked : announced;
}

function bankedReset(bar: QuotaBar, bars: QuotaBar[], now: number): BankedReset | null {
  const at = Math.min(...bars.flatMap(({ expiresAt }) => expiresAt && expiresAt > now ? [expiresAt] : []));
  if (at - now > WEEK) return null;
  return { kind: "banked", at, bar, label: `Banked reset expires ${formatQuotaCountdown(Math.ceil((at - now) / 1000))}`, remaining: ((at - now) / WEEK) * 100 };
}

function announcedMark(bar: QuotaBar, reset: AnnouncedReset, now: number): AnnouncedMark | null {
  const { at, sources, status, url: post } = reset;
  if (at <= now || at - now > WEEK || alreadyLanded(bar, reset)) return null;
  const mark = { kind: "announced" as const, at, bar, pin: null, post, sources, wasted: false };
  if (status === "reported") return { ...mark, label: "Reset reported" };
  if (status === "day") return { ...mark, label: `Reset by ${new Date(at).toLocaleDateString("en-US", { weekday: "short", month: "short", day: "numeric" })}` };
  const pin = bar.resetsAt && at < bar.resetsAt ? 100 - ((bar.resetsAt - at) / WEEK) * 100 : null;
  const wasted = pin !== null && quotaPace(bar, now).tone === "spare";
  const time = `~${clock(at, now)}`;
  return { ...mark, label: wasted ? `${Math.round(100 - pin)}% wasted at ${time}` : `Reset ${time}`, pin, wasted };
}

function alreadyLanded(bar: QuotaBar, { announcedAt, at, status }: AnnouncedReset): boolean {
  return Boolean(bar.resetsAt) && bar.resetsAt! - WEEK >= Math.max(announcedAt, at - EARLY_LANDING[status]);
}

function clock(at: number, now: number): string {
  const date = new Date(at);
  const time = `${String(date.getHours()).padStart(2, "0")}:${String(date.getMinutes()).padStart(2, "0")}`;
  return at - now < 24 * HOUR ? time : `${date.toLocaleDateString("en-US", { weekday: "short" })} ${time}`;
}
