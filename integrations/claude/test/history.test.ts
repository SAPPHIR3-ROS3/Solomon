import assert from "node:assert/strict";
import test from "node:test";
import { assertSupported, continuation, markOf, normalizeMessages, plainText, replay, resumption, systemPrompt } from "../src/history.ts";
import { toolContent, user } from "../src/options.ts";

const png = { type: "image_url", image_url: { url: "data:image/png;base64,aWNvbg==" } };
const pngBlock = { type: "image", source: { type: "base64", media_type: "image/png", data: "aWNvbg==" } };

test("a new text chat starts a session", () => {
  const messages = [{ role: "system", content: "Be brief" }, { role: "user", content: "Hello" }];
  assert.equal(systemPrompt(messages), "Be brief");
  assert.deepEqual(replay(messages), [{ type: "text", text: "Hello" }]);
});

test("existing transcripts are replayed with their images in place", () => {
  const prompt = replay([{ role: "system", content: "Be brief" }, { role: "user", content: "Hi" }, { role: "assistant", content: "", tool_calls: [{ id: "call-1", name: "search", arguments: "{\"q\":\"x\"}" }] }, { role: "tool", tool_call_id: "call-1", content: "found" }, { role: "user", content: [{ type: "text", text: "Image read by tool: /a.png" }, png] }, { role: "user", content: "andata?" }]);
  const text = plainText(prompt);
  assert.match(text, /\[user\]\nHi/);
  assert.match(text, /<tool_call name="search">\{"q":"x"\}<\/tool_call>/);
  assert.match(text, /\[tool result call-1\]\nfound/);
  assert.match(text, /\[user\]\nandata\?$/);
  const index = prompt.findIndex((block) => block.type === "image");
  assert.deepEqual(prompt[index], pngBlock);
  assert.match(plainText(prompt.slice(0, index)), /Image read by tool: \/a\.png$/);
});

test("unsupported content is still rejected", () => {
  for (const part of [{ type: "image_url", image_url: { url: "https://example.com/a.png" } }, { type: "image_url", image_url: { url: "data:image/tiff;base64,aa" } }, { type: "input_audio" }]) {
    assert.throws(() => assertSupported([{ role: "user", content: [part] }]), /unsupported content/);
  }
  assertSupported([{ role: "user", content: [png] }]);
});

test("a user message with an attached image starts and continues a session", () => {
  const first = [{ role: "user", content: [{ type: "text", text: "What is it?" }, png] }];
  assert.deepEqual(replay(first), [{ type: "text", text: "What is it?" }, pngBlock]);
  const next = continuation(markOf(first, { content: "An icon", toolCalls: [] }), [...first, { role: "assistant", content: "An icon" }, { role: "user", content: [png] }]);
  assert.deepEqual(next, { results: [], prompt: [pngBlock] });
});

test("tool results continue only the history that asked for them", () => {
  const accepted = [{ role: "user", content: "Read it" }];
  const toolCalls = [{ id: "call-1", name: "search", arguments: "{}" }, { id: "call-2", name: "search", arguments: "{}" }];
  const mark = markOf(accepted, { content: "", toolCalls });
  const incoming = normalizeMessages([...accepted, { role: "assistant", tool_calls: toolCalls.map(({ id, ...call }) => ({ id, function: call })) as never }, { role: "tool", tool_call_id: "call-2", content: "two" }, { role: "tool", tool_call_id: "call-1", content: "one" }]);
  assert.deepEqual(continuation(mark, incoming), { results: [{ id: "call-1", output: [{ type: "text", text: "one" }] }, { id: "call-2", output: [{ type: "text", text: "two" }] }], prompt: [] });
  const changed = incoming.map((message) => ({ ...message }));
  changed[1] = { ...changed[1], content: "different" };
  for (const history of [changed, incoming.slice(0, 3), incoming.slice(0, 2), accepted]) assert.equal(continuation(mark, history), null);
});

test("new instructions do not change the history of a chat", () => {
  const history = (system: string) => [{ role: "system", content: system }, { role: "user", content: "Hi" }];
  const mark = markOf(history("first"), { content: "Hello", toolCalls: [] });
  assert.deepEqual(continuation(mark, [...history("second"), { role: "assistant", content: "Hello" }, { role: "user", content: "Go" }]), { results: [], prompt: [{ type: "text", text: "Go" }] });
});

test("a saved session receives what followed it", () => {
  const accepted = [{ role: "user", content: "Hi" }];
  const mark = markOf(accepted, { content: "Hello", toolCalls: [] });
  const answered = [...accepted, { role: "assistant", content: "Hello" }];
  assert.deepEqual(resumption(mark, [...answered, { role: "user", content: "Go" }]), [{ type: "text", text: "Go" }]);
  const stopped = [...answered, { role: "user", content: "Search" }, { role: "assistant", content: "", tool_calls: [{ id: "call-1", name: "search", arguments: "{}" }] }, { role: "tool", tool_call_id: "call-1", content: "stopped" }, { role: "user", content: "Continue" }];
  const text = plainText(resumption(mark, stopped)!);
  assert.match(text, /^The messages that followed your last answer/);
  assert.match(text, /\[user\]\nSearch[^]*<tool_call name="search">[^]*\[tool result call-1\]\nstopped[^]*\[user\]\nContinue$/);
  assert.doesNotMatch(text, /Hello/);
  assert.equal(resumption(mark, answered), null);
  assert.equal(resumption(mark, [{ role: "user", content: "Edited" }, ...stopped.slice(1)]), null);
});

test("images read by tools are folded into the last tool result", () => {
  const accepted = [{ role: "user", content: "Look" }];
  const toolCalls = [{ id: "call-1", name: "read", arguments: "{}" }, { id: "call-2", name: "read", arguments: "{}" }];
  const incoming = normalizeMessages([...accepted, { role: "assistant", tool_calls: toolCalls }, { role: "tool", tool_call_id: "call-1", content: "one" }, { role: "tool", tool_call_id: "call-2", content: "two" }, { role: "user", content: [{ type: "text", text: "Image read by tool: /b.png" }, png] }]);
  assert.deepEqual(continuation(markOf(accepted, { content: "", toolCalls }), incoming), { results: [{ id: "call-1", output: [{ type: "text", text: "one" }] }, { id: "call-2", output: [{ type: "text", text: "two" }, { type: "text", text: "Image read by tool: /b.png" }, pngBlock] }], prompt: [] });
});

test("blocks become SDK user messages and tool results", () => {
  assert.deepEqual(user([{ type: "text", text: "a" }, { type: "text", text: "b" }]).message.content, "ab");
  assert.deepEqual(user([{ type: "text", text: "a" }, pngBlock as never]).message.content, [{ type: "text", text: "a" }, pngBlock]);
  assert.deepEqual(toolContent([{ type: "text", text: "a" }, pngBlock as never]), { content: [{ type: "text", text: "a" }, { type: "image", data: "aWNvbg==", mimeType: "image/png" }] });
  assert.deepEqual(toolContent([]), { content: [{ type: "text", text: "(no output)" }] });
});

test("notices and messages that follow tool results become the next prompt", () => {
  const accepted = [{ role: "user", content: "Go" }];
  const toolCalls = [{ id: "call-1", name: "orchestrate", arguments: "{}" }];
  const notice = { role: "user", content: "[run-completed] Orchestrate run a finished" };
  const real = { role: "user", content: "a real message" };
  const pending = [...accepted, { role: "assistant", content: "", tool_calls: toolCalls }, { role: "tool", tool_call_id: "call-1", content: "started" }];
  const step = continuation(markOf(accepted, { content: "", toolCalls }), [...pending, notice, real])!;
  assert.deepEqual(step.results, [{ id: "call-1", output: [{ type: "text", text: "started" }] }]);
  assert.equal(plainText(step.prompt), notice.content + "\n\n" + real.content);
});
