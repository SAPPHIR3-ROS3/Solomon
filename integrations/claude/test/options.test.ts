import assert from "node:assert/strict";
import test from "node:test";
import { PromptInput } from "../src/input.ts";
import { toolServer } from "../src/options.ts";

test("tools keep Solomon's whole schema and accept any input", async () => {
  const parameters = { type: "object", properties: { path: { type: "string", description: "File" }, tags: { type: "array", items: { enum: ["a"] } } }, required: ["path"], additionalProperties: false };
  const { names, server } = toolServer([{ function: { name: "docs.read", description: "Read", parameters } }, { function: {} }], async (id) => [{ type: "text", text: "answer " + id }]);
  assert.deepEqual([...names], [["mcp__solomon__docs_read", "docs.read"]]);
  const handlers = (server.instance as any).server._requestHandlers;
  const { tools: [listed] } = await handlers.get("tools/list")({ method: "tools/list" }, {});
  assert.deepEqual({ ...listed.inputSchema, $schema: undefined }, { ...parameters, $schema: undefined });
  assert.equal(listed._meta["anthropic/maxResultSizeChars"], 500_000);
  assert.equal(listed._meta["anthropic/alwaysLoad"], true);
  const call = (extra: object) => handlers.get("tools/call")({ method: "tools/call", params: { name: "docs.read", arguments: { path: 1, other: true } } }, extra);
  assert.deepEqual((await call({ _meta: { "claudecode/toolUseId": "call-1" } })).content, [{ type: "text", text: "answer call-1" }]);
  assert.equal((await call({})).isError, true);
});

test("a prompt is delivered once Claude's transport asks for the next one", async () => {
  const input = new PromptInput();
  let delivered = false;
  const sent = input.push({ text: "one" }).then(() => { delivered = true; });
  assert.deepEqual(await input.next(), { value: { text: "one" }, done: false });
  assert.equal(delivered, false);
  const next = input.next();
  await sent;
  const late = input.push({ text: "two" });
  assert.deepEqual(await next, { value: { text: "two" }, done: false });
  input.end();
  await late;
  assert.equal((await input.next()).done, true);
});
