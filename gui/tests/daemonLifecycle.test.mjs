import assert from "node:assert/strict";
import { after, test } from "node:test";
import { fileURLToPath } from "node:url";
import { createServer } from "./support/vite.mjs";

const server = await createServer({ root: fileURLToPath(new URL("..", import.meta.url)), configFile: false, server: { middlewareMode: true, hmr: false } });
const { daemonRestartTracker } = await server.ssrLoadModule("/src/daemonLifecycle.ts");
after(() => server.close());
const health = (pid, version = "v2026.1003.0", started_at = "2026-10-03T00:00:00Z") => ({ ok: true, server: { pid, version, started_at } });

test("clients reload only after a healthy new daemon is available", () => {
  const restarted = daemonRestartTracker();
  assert.equal(restarted(health(123)), false);
  assert.equal(restarted(health(123)), false);
  assert.equal(restarted(null), false);
  assert.equal(restarted({ ok: false }), false);
  assert.equal(restarted({ ok: true, server: {} }), false);
  assert.equal(restarted(health(124, "v2026.1003.1")), true);
  assert.equal(restarted(health(124, "v2026.1003.1")), false);
});

test("a same-version daemon restart keeps the loaded page", () => {
  const restarted = daemonRestartTracker();
  assert.equal(restarted(health(123)), false);
  assert.equal(restarted(health(123, "v2026.1003.0", "2026-10-03T01:00:00Z")), false);
  assert.equal(restarted(health(999, "v2026.1003.0", "2026-10-03T02:00:00Z")), false);
});

test("a source rebuild with an unchanged development version reloads clients", () => {
  const restarted = daemonRestartTracker();
  const build = (pid, source_tree) => ({ ...health(pid, "v2026.1003.0-dev"), server: { ...health(pid, "v2026.1003.0-dev").server, source_tree } });
  assert.equal(restarted(build(123, "a".repeat(40))), false);
  assert.equal(restarted(build(124, "a".repeat(40))), false);
  assert.equal(restarted(build(125, "b".repeat(40))), true);
});

test("frontend transitions reload clients without requiring a daemon restart", () => {
  const changed = daemonRestartTracker();
  const normal = { ...health(123), server: { ...health(123).server, mode: "normal" } };
  const dev = { ...normal, server: { ...normal.server, mode: "dev", vite_url: "http://127.0.0.1:4567", dev_directory: "/custom/gui" } };
  assert.equal(changed(normal), false);
  assert.equal(changed(dev), true);
  assert.equal(changed(dev), false);
  assert.equal(changed(normal), true);
});
