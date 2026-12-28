import assert from "node:assert/strict";
import test from "node:test";
import { connectionFailure } from "../src/connection.ts";

const retry = { type: "system", subtype: "api_retry", attempt: 3, max_retries: 10, retry_delay_ms: 2319, error_status: null, error: "unknown" };

test("repeated connection failures end the request and name the host", () => {
  assert.match(connectionFailure(retry)!.message, /cannot reach api\.anthropic\.com$/);
  assert.ok(connectionFailure({ ...retry, attempt: 4 }));
});

test("other retries are left to the Claude CLI", () => {
  for (const message of [
    { ...retry, attempt: 2 },
    { ...retry, error_status: 529 },
    { ...retry, no_response: { waited_ms: 1, retry_wait_ms: 1 } },
    { ...retry, usage_limit: { resets_at: 1 } },
    { type: "system", subtype: "init" },
    { type: "assistant", message: {} },
  ]) assert.equal(connectionFailure(message), undefined);
});
