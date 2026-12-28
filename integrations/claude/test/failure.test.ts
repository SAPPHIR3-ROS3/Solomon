import assert from "node:assert/strict";
import test from "node:test";
import { failureStatus } from "../src/failure.ts";

test("only temporary failures use a status that Solomon retries", () => {
  const cases: Array<[string, number]> = [
    ["Claude sidecar history diverged", 422],
    ["Claude Sub is not logged in: run /connect", 401],
    ["Claude sidecar is at capacity: 4 conversations", 503],
    ["API Error: 400 {\"type\":\"error\"}", 400],
    ["API Error: 529 overloaded", 529],
    ["Prompt is too long", 400],
    ["Claude connection error: cannot reach api.anthropic.com", 502],
    ["Claude sidecar session ended before a response", 502],
  ];
  for (const [message, status] of cases) assert.equal(failureStatus(message), status, message);
});
