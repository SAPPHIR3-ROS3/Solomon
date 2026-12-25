import assert from "node:assert/strict";
import { after, test } from "node:test";
import { fileURLToPath } from "node:url";
import { createServer } from "./support/vite.mjs";

const root = fileURLToPath(new URL("..", import.meta.url));
const server = await createServer({ root, configFile: false, server: { middlewareMode: true, hmr: false } });
const { quotaPace } = await server.ssrLoadModule("/src/home/quotaPace.ts");
after(() => server.close());

const now = Date.UTC(2026, 0, 1);
const segments = (pace) => pace.segments.map(({ tone, width }) => [tone, Math.round(width)]);
const bar = (percent, elapsed) => ({ label: "Limit", percent, windowSeconds: 1000, resetsAt: now + (100 - elapsed) * 10_000 });

test("usage above the even pace turns only the excess red", () => {
  const pace = quotaPace(bar(68, 42), now);
  assert.equal(pace.label, "Slow down · 26% over");
  assert.deepEqual(segments(pace), [["used", 42], ["over", 26]]);
});

test("usage below the even pace turns only the gap green", () => {
  const pace = quotaPace(bar(27, 58), now);
  assert.equal(pace.label, "Go faster · 31% spare");
  assert.deepEqual(segments(pace), [["used", 27], ["spare", 31]]);
});

test("usage within five points of the even pace has no label", () => {
  for (const percent of [45, 50, 55]) {
    const pace = quotaPace(bar(percent, 50), now);
    assert.equal(pace.label, "");
    assert.equal(Math.round(pace.even), 50);
    assert.deepEqual(segments(pace), [["used", percent]]);
  }
});

test("a full bar is out of usage with or without a window", () => {
  for (const full of [bar(100, 50), { label: "Credits", percent: 100 }]) {
    const pace = quotaPace(full, now);
    assert.equal(pace.label, "Out of usage");
    assert.deepEqual(segments(pace), [["over", 100]]);
  }
});

test("unknown or expired windows show plain usage", () => {
  for (const plain of [{ label: "Credits", percent: 25 }, { ...bar(80, 50), resetsAt: now - 1 }, { ...bar(80, 50), windowSeconds: 0 }]) {
    const pace = quotaPace(plain, now);
    assert.equal(pace.even, null);
    assert.equal(pace.label, "");
    assert.deepEqual(segments(pace), [["used", plain.percent]]);
  }
});
