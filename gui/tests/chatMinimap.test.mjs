import assert from "node:assert/strict";
import { after, test } from "node:test";
import { fileURLToPath } from "node:url";
import { createServer } from "./support/vite.mjs";

const server = await createServer({ root: fileURLToPath(new URL("..", import.meta.url)), configFile: false, server: { middlewareMode: true, hmr: false } });
after(() => server.close());
const { clampOffset, offsetShowing, promptIndexes, turnAt, turnPreview, visibleTurns } = await server.ssrLoadModule("/src/chat/scroll/turns.ts");

const correction = "Native API tool_calls are disabled because legacy tools force is ON. Do not use function calling. Emit tool invocations only inside a <tool_calls> XML block as described in the system prompt.";
const messages = [
  { id: "u1", role: "user", content: "First\n  prompt" },
  { id: "a1", role: "assistant", content: "Working on it" },
  { id: "c1", role: "user", content: correction },
  { id: "a2", role: "assistant", content: "## Done\n- **Fixed** `main.go` in [docs](http://x)\n```go\ncode\n```" },
  { id: "k1", role: "user", kind: "compaction", content: "" },
  { id: "u2", role: "user", content: " ", images: [{ name: "shot.png", url: "x" }] },
];

test("prompts exclude corrections and compactions", () => {
  assert.deepEqual(promptIndexes(messages), [0, 5]);
});

test("previews pair the prompt with the last reply of its turn", () => {
  assert.deepEqual(turnPreview(messages, 0), { prompt: "First prompt", reply: "Done Fixed main.go in docs" });
  assert.deepEqual(turnPreview(messages, 5), { prompt: "shot.png", reply: "" });
});

test("pointer positions and rail offsets reach every prompt", () => {
  assert.equal(turnAt(-5, 100, 11), 0);
  assert.equal(turnAt(52, 100, 11), 5);
  assert.equal(turnAt(500, 100, 11), 10);
  assert.equal(clampOffset(-4, 200, 50), 0);
  assert.equal(clampOffset(180, 200, 50), 150);
  assert.equal(clampOffset(10, 20, 20), 0);
  assert.equal(offsetShowing(60, 0, 200, 50), 11);
  assert.equal(offsetShowing(5, 30, 200, 50), 5);
  assert.equal(offsetShowing(40, 30, 200, 50), 30);
});

test("visible turns span from the prompt to the next one", () => {
  assert.deepEqual(visibleTurns([undefined, -500, -100, 300, 900], 0, 600), { first: 2, last: 3 });
  assert.equal(visibleTurns([undefined, 700], 0, 600), null);
});
