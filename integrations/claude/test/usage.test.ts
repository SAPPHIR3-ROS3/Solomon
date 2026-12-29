import assert from "node:assert/strict";
import test from "node:test";
import { RequestUsage } from "../src/usage.ts";

test("usage covers every message of one request", () => {
  const usage = new RequestUsage();
  usage.update({ input_tokens: 2, cache_read_input_tokens: 10, cache_creation_input_tokens: 3, output_tokens: 1 });
  usage.update({ output_tokens: 7, input_tokens: null });
  usage.finishMessage();
  assert.deepEqual(usage.total(), { promptTokens: 15, completionTokens: 7, cachedTokens: 10, cacheWriteTokens: 3 });
  usage.update({ input_tokens: 1, output_tokens: 1 });
  usage.finishMessage();
  assert.deepEqual(usage.total({ usage: { input_tokens: 100 } }), { promptTokens: 16, completionTokens: 8, cachedTokens: 10, cacheWriteTokens: 3 });
});

test("a result without streamed messages reports its own usage", () => {
  assert.equal(new RequestUsage().total(), undefined);
  assert.equal(new RequestUsage().total({ usage: { input_tokens: 4, output_tokens: 2 } })?.promptTokens, 4);
});
