import assert from "node:assert/strict";
import test from "node:test";
import { RoundReader } from "../src/reader.ts";

const usage = { input_tokens: 1, output_tokens: 2 };
const names = new Map([["mcp__solomon__docs_read", "docs.read"]]);
const assistant = (...content: unknown[]) => ({ type: "assistant", message: { id: "message", content } });
const stream = (type: string, fields: object = {}) => ({ type: "stream_event", event: { type, ...fields } });
const call = (id: string, name = "mcp__solomon__docs_read") => assistant({ type: "tool_use", id, name, input: { path: id } });

test("parallel tool calls are returned together, once the message is complete", () => {
  const text: string[] = [];
  const reader = new RoundReader(names, (delta) => text.push(delta));
  for (const message of [stream("message_start", { message: { usage } }), assistant({ type: "text", text: "Looking" }), call("a"), call("b"), call("c", "Unknown")]) assert.equal(reader.read(message), null);
  assert.equal(reader.running("a"), null);
  assert.equal(reader.read(stream("message_delta", { usage: { output_tokens: 9 } })), null);
  const completion = reader.read(stream("message_stop"));
  assert.deepEqual(completion, { content: "Looking", toolCalls: ["a", "b"].map((id) => ({ id, name: "docs.read", arguments: JSON.stringify({ path: id }) })), finishReason: "tool_calls", usage: { promptTokens: 1, completionTokens: 9, cachedTokens: 0, cacheWriteTokens: 0 } });
  assert.deepEqual(text, ["Looking"]);
});

test("Claude answers unknown tools itself, and a call outside a stream still reaches Solomon", () => {
  const reader = new RoundReader(names, () => {});
  for (const message of [stream("message_start"), call("a", "Unknown"), stream("message_stop"), call("b")]) assert.equal(reader.read(message), null);
  assert.equal(reader.running("other"), null);
  assert.deepEqual(reader.running("b")?.toolCalls.map((entry) => entry.id), ["b"]);
});

test("a finished answer reports why it stopped", () => {
  for (const [reason, expected] of [["end_turn", "stop"], ["max_tokens", "length"]]) {
    const reader = new RoundReader(names, () => {});
    reader.read(assistant({ type: "text", text: "Hi" }));
    assert.equal(reader.read({ type: "result", subtype: "success", stop_reason: reason, usage })?.finishReason, expected);
    assert.equal(reader.answerID, "message");
  }
});

test("only a session that Claude cannot read is replayed", () => {
  const failed = (error?: string) => {
    const reader = new RoundReader(names, () => {});
    if (error) reader.read({ ...assistant({ type: "text", text: "API Error" }), error });
    assert.throws(() => reader.read({ type: "result", subtype: "error_during_execution", is_error: true, errors: ["broken"] }), /broken/);
    return reader.resumable;
  };
  assert.equal(failed(), true);
  assert.equal(failed("invalid_request"), true);
  assert.equal(failed("server_error"), false);
});
