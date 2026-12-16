import assert from "node:assert/strict";
import test from "node:test";
import { nextAction, normalizeMessages, plainText } from "../src/history.ts";
import { toolContent, user } from "../src/runner.ts";

const png = { type: "image_url", image_url: { url: "data:image/png;base64,aWNvbg==" } };
const pngBlock = { type: "image", source: { type: "base64", media_type: "image/png", data: "aWNvbg==" } };

test("a new text chat starts a live session", () => {
  const action = nextAction([], null, [{ role: "system", content: "Be brief" }, { role: "user", content: "Hello" }]);
  assert.equal(action.type, "start");
  if (action.type === "start") {
    assert.equal(action.system, "Be brief");
    assert.deepEqual(action.prompt, [{ type: "text", text: "Hello" }]);
  }
});

test("existing transcripts are replayed with their images in place", () => {
  const action = nextAction([], null, [{ role: "system", content: "Be brief" }, { role: "user", content: "Hi" }, { role: "assistant", content: "", tool_calls: [{ id: "call-1", name: "search", arguments: "{\"q\":\"x\"}" }] }, { role: "tool", tool_call_id: "call-1", content: "found" }, { role: "user", content: [{ type: "text", text: "Image read by tool: /a.png" }, png] }, { role: "user", content: "andata?" }]);
  assert.equal(action.type, "start");
  if (action.type === "start") {
    const prompt = plainText(action.prompt);
    assert.equal(action.system, "Be brief");
    assert.match(prompt, /\[user\]\nHi/);
    assert.match(prompt, /<tool_call name="search">\{"q":"x"\}<\/tool_call>/);
    assert.match(prompt, /\[tool result call-1\]\nfound/);
    assert.match(prompt, /\[user\]\nandata\?$/);
    const index = action.prompt.findIndex((block) => block.type === "image");
    assert.deepEqual(action.prompt[index], pngBlock);
    assert.match(plainText(action.prompt.slice(0, index)), /Image read by tool: \/a\.png$/);
  }
});

test("unsupported content is still rejected", () => {
  assert.equal(nextAction([], null, [{ role: "user", content: [{ type: "image_url", image_url: { url: "https://example.com/a.png" } }] }]).type, "reject");
  assert.equal(nextAction([], null, [{ role: "user", content: [{ type: "image_url", image_url: { url: "data:image/tiff;base64,aa" } }] }]).type, "reject");
  assert.equal(nextAction([], null, [{ role: "user", content: [{ type: "input_audio" }] }]).type, "reject");
});

test("a user message with an attached image starts and continues a live session", () => {
  const first = [{ role: "user", content: [{ type: "text", text: "What is it?" }, png] }];
  const start = nextAction([], null, first);
  assert.deepEqual(start, { type: "start", system: "", prompt: [{ type: "text", text: "What is it?" }, pngBlock] });
  const next = nextAction(first, { content: "An icon", tools: [] }, [...first, { role: "assistant", content: "An icon" }, { role: "user", content: [png] }]);
  assert.deepEqual(next, { type: "user", prompt: [pngBlock] });
});

test("tool results continue only the matching live call", () => {
  const accepted = [{ role: "user", content: "Read it" }];
  const produced = { content: "", tools: [{ id: "call-1", name: "search", arguments: "{}" }] };
  const incoming = normalizeMessages([...accepted, { role: "assistant", tool_calls: [{ id: "call-1", function: { name: "search", arguments: "{}" } }] }, { role: "tool", tool_call_id: "call-1", content: "done" }]);
  const action = nextAction(accepted, produced, incoming);
  assert.deepEqual(action, { type: "tools", results: [{ id: "call-1", output: [{ type: "text", text: "done" }] }] });
  const changed = incoming.map((message) => ({ ...message }));
  changed[1] = { ...changed[1], content: "different" };
  assert.equal(nextAction(accepted, produced, changed).type, "reject");
  assert.equal(nextAction(accepted, produced, [...incoming, { role: "user", content: "text only" }]).type, "reject");
});

test("images read by tools are folded into the last tool result", () => {
  const accepted = [{ role: "user", content: "Look" }];
  const produced = { content: "", tools: [{ id: "call-1", name: "read", arguments: "{}" }, { id: "call-2", name: "read", arguments: "{}" }] };
  const incoming = normalizeMessages([...accepted, { role: "assistant", tool_calls: produced.tools }, { role: "tool", tool_call_id: "call-1", content: "one" }, { role: "tool", tool_call_id: "call-2", content: "two" }, { role: "user", content: [{ type: "text", text: "Image read by tool: /b.png" }, png] }]);
  const action = nextAction(accepted, produced, incoming);
  assert.deepEqual(action, { type: "tools", results: [{ id: "call-1", output: [{ type: "text", text: "one" }] }, { id: "call-2", output: [{ type: "text", text: "two" }, { type: "text", text: "Image read by tool: /b.png" }, pngBlock] }] });
  const later = nextAction(incoming, { content: "Seen", tools: [] }, [...incoming, { role: "assistant", content: "Seen" }, { role: "user", content: "ok" }]);
  assert.deepEqual(later, { type: "user", prompt: [{ type: "text", text: "ok" }] });
});

test("blocks become SDK user messages and MCP tool results", () => {
  assert.deepEqual(user([{ type: "text", text: "a" }, { type: "text", text: "b" }]).message.content, "ab");
  assert.deepEqual(user([{ type: "text", text: "a" }, pngBlock as never]).message.content, [{ type: "text", text: "a" }, pngBlock]);
  assert.deepEqual(toolContent([pngBlock as never]), { content: [{ type: "image", data: "aWNvbg==", mimeType: "image/png" }] });
  assert.deepEqual(toolContent([]), { content: [{ type: "text", text: "" }] });
});
