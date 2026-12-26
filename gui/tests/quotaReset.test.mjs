import assert from "node:assert/strict";
import { after, test } from "node:test";
import { fileURLToPath } from "node:url";
import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { createServer } from "./support/vite.mjs";

const root = fileURLToPath(new URL("..", import.meta.url));
const server = await createServer({ root, configFile: false, server: { middlewareMode: true, hmr: false } });
const { upcomingReset } = await server.ssrLoadModule("/src/home/quotaReset.ts");
const { announcedResetFromPayload } = await server.ssrLoadModule("/src/projects/announcedReset.ts");
const { quotaValue } = await server.ssrLoadModule("/src/home/quotaPace.ts");
const { QuotaTrack } = await server.ssrLoadModule("/src/home/QuotaTrack.tsx");
after(() => server.close());

const now = new Date(2026, 0, 1, 12).getTime();
const hour = 3_600_000;
const session = { label: "5-hour limit", percent: 10, windowSeconds: 18_000 };
const weekly = { label: "Weekly limit", percent: 30, windowSeconds: 604_800 };
const opus = { label: "Weekly Opus limit", percent: 5, windowSeconds: 604_800 };
const banked = (hours) => ({ label: "Banked resets", percent: 0, hidePercent: true, expiresAt: now + hours * hour });
const halfway = (percent) => ({ ...weekly, percent, resetsAt: now + 84 * hour });
const announced = (hours, status = "time", announcedHours = -10) => ({
  announcedAt: now + announcedHours * hour, at: now + hours * hour, sources: [{ name: "GPT Resets", url: "https://gpt-resets.com/" }, { name: "X", url: "https://x.com/thsottiaux" }], status, url: "https://x.com/thsottiaux/status/1",
});
const markup = (quota) => {
  const reset = upcomingReset(quota, now);
  return renderToStaticMarkup(createElement(QuotaTrack, { bar: reset.bar, now, reset }));
};

test("a banked reset drains beside the main weekly bar", () => {
  const reset = upcomingReset({ bars: [session, weekly, opus, banked(52)] }, now);
  assert.equal(reset.bar, weekly);
  assert.equal(reset.label, "Banked reset expires in 2d 4h");
  assert.equal(Math.round(reset.remaining), 31);
  assert.equal(upcomingReset({ bars: [weekly, banked(168)] }, now).remaining, 100);
});

test("the banked count sits in the heading like a percentage", () => {
  assert.equal(quotaValue({ ...banked(1), availableResets: 2 }), "2 available");
  assert.equal(quotaValue(banked(1)), "0 available");
  assert.equal(quotaValue(weekly), "30%");
  assert.equal(quotaValue({ label: "Credits", percent: 0, hidePercent: true }), "");
});

test("distant, expired, unknown and unanchored banked resets are hidden", () => {
  for (const bars of [[weekly, banked(169)], [weekly, banked(0)], [weekly, { ...banked(1), expiresAt: undefined }], [weekly], [session, banked(52)]]) {
    assert.equal(upcomingReset({ bars }, now), null);
  }
  assert.equal(upcomingReset(undefined, now), null);
});

test("only the nearest reset is shown", () => {
  assert.equal(upcomingReset({ bars: [weekly, banked(90), banked(-1), banked(12)] }, now).label, "Banked reset expires in 12h");
  const quota = { bars: [halfway(20), banked(12)], announcedReset: announced(13) };
  assert.equal(upcomingReset(quota, now).kind, "banked");
  assert.equal(upcomingReset(quota, now + 12 * hour).kind, "announced");
});

test("an announced reset marks the even pace and the waste only when under pace", () => {
  const under = upcomingReset({ bars: [halfway(20)], announcedReset: announced(13) }, now);
  assert.equal(Math.round(under.pin), 58);
  assert.equal(under.label, "42% wasted at ~01:00");
  assert.equal(under.wasted, true);
  for (const percent of [50, 80, 100]) {
    const reset = upcomingReset({ bars: [halfway(percent)], announcedReset: announced(13) }, now);
    assert.equal(reset.label, "Reset ~01:00");
    assert.equal(reset.wasted, false);
    assert.equal(Math.round(reset.pin), 58);
  }
  assert.equal(upcomingReset({ bars: [halfway(50)], announcedReset: announced(37) }, now).label, "Reset ~Sat 01:00");
});

test("an announced reset without an agreed time has no pin", () => {
  const day = upcomingReset({ bars: [halfway(20)], announcedReset: announced(24, "day") }, now);
  assert.deepEqual([day.label, day.pin, day.wasted], ["Reset by Fri, Jan 2", null, false]);
  const reported = upcomingReset({ bars: [halfway(20)], announcedReset: announced(24, "reported") }, now);
  assert.deepEqual([reported.label, reported.pin, reported.wasted], ["Reset reported", null, false]);
  assert.equal(upcomingReset({ bars: [{ ...weekly, resetsAt: now + 5 * hour }], announcedReset: announced(13) }, now).pin, null);
});

test("an announced reset disappears once it passes or the quota already restarted", () => {
  const restarted = (hoursAgo) => ({ ...weekly, percent: 1, resetsAt: now + (168 - hoursAgo) * hour });
  assert.equal(upcomingReset({ bars: [halfway(20)], announcedReset: announced(0) }, now), null);
  assert.equal(upcomingReset({ bars: [restarted(1)], announcedReset: announced(2) }, now), null);
  assert.equal(upcomingReset({ bars: [restarted(9)], announcedReset: announced(2) }, now).kind, "announced");
  assert.equal(upcomingReset({ bars: [restarted(3)], announcedReset: announced(2, "time", -1) }, now).kind, "announced");
});

test("pin, stripes and credits follow the announced reset", () => {
  const under = markup({ bars: [halfway(20)], announcedReset: announced(13) });
  assert.match(under, /quota-reset-pin/);
  assert.match(under, /title="Expected used quota at reset: 58%"/);
  assert.match(under, /quota-reset-wasted/);
  assert.match(under, /is-spare/);
  assert.match(under, /href="https:\/\/gpt-resets.com\/"/);
  assert.match(under, /href="https:\/\/x.com\/thsottiaux\/status\/1"/);
  assert.doesNotMatch(under, /quota-reset-cell/);
  const over = markup({ bars: [halfway(80)], announcedReset: announced(13) });
  assert.match(over, /quota-reset-pin/);
  assert.match(over, /is-over/);
  assert.doesNotMatch(over, /quota-reset-wasted/);
  const cell = markup({ bars: [weekly, banked(52)] });
  assert.match(cell, /quota-reset-cell/);
  assert.doesNotMatch(cell, /quota-reset-pin|quota-reset-credit/);
});

test("malformed announcements and unsafe links are dropped", () => {
  for (const value of [undefined, null, {}, { at: "soon", status: "time" }, { at: now, status: "maybe" }]) assert.equal(announcedResetFromPayload(value), undefined);
  const parsed = announcedResetFromPayload({ at: now, status: "time", url: "javascript:alert(1)", sources: [null, { name: "bad", url: "javascript:alert(1)" }, { name: "ok", url: "https://ok.example/" }] });
  assert.deepEqual([parsed.url, parsed.sources], ["", [{ name: "ok", url: "https://ok.example/" }]]);
});
