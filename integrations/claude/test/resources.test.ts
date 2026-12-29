import assert from "node:assert/strict";
import { cpus, totalmem } from "node:os";
import test from "node:test";
import { saturated, SystemGauge } from "../src/resources.ts";

test("the gauge measures this machine and reserves room for starting sessions", async () => {
  const gauge = new SystemGauge();
  await gauge.sample();
  const idle = gauge.load(0);
  assert.equal(idle.cpu, 0, "a window of a few milliseconds is only noise");
  for (const value of [idle.cpu, idle.memory]) assert.ok(value >= 0 && value <= 1, String(value));
  const one = gauge.load(1);
  assert.ok(Math.abs(one.memory - Math.min(1, idle.memory + 256 * 1024 * 1024 / totalmem())) < 1e-9);
  assert.ok(Math.abs(one.cpu - Math.min(1, idle.cpu + 1 / cpus().length)) < 1e-9);
});

test("either resource at 80% saturates the machine", () => {
  assert.deepEqual(saturated({ cpu: 0.79, memory: 0.79 }), []);
  assert.deepEqual(saturated({ cpu: 0.8, memory: 0.1 }), ["cpu"]);
  assert.deepEqual(saturated({ cpu: 0.9, memory: 0.95 }), ["cpu", "memory"]);
});
