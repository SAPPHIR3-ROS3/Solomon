import assert from "node:assert/strict";
import test from "node:test";
import { TurnUsage } from "../src/usage.ts";

test("tool boundaries report only measured input and the final result does not repeat it", () => {
  const ledger = new TurnUsage();
  const assistant = { input_tokens: 4, output_tokens: 1, cache_read_input_tokens: 6, cache_creation_input_tokens: 3 };
  ledger.assistant("step", assistant);
  ledger.assistant("step", assistant);
  assert.deepEqual(ledger.take(), {
    promptTokens: 13, completionTokens: undefined, cachedTokens: 6, cacheWriteTokens: 3, referenceCostUSD: undefined,
  });
  const result = { input_tokens: 7, output_tokens: 12, cache_read_input_tokens: 10, cache_creation_input_tokens: 3 };
  assert.deepEqual(ledger.take({ usage: result, total_cost_usd: 0.125, session_id: "chat" }), {
    promptTokens: 7, completionTokens: 12, cachedTokens: 4, cacheWriteTokens: 0, referenceCostUSD: 0.125,
  });
  assert.equal(ledger.take({ usage: result, total_cost_usd: 0.375, session_id: "chat" })?.referenceCostUSD, 0.25);
  assert.equal(ledger.take({ usage: result, total_cost_usd: 0.0625, session_id: "reset" })?.referenceCostUSD, 0.0625);
  assert.equal(ledger.take({}), undefined);
});
