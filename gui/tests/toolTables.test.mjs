import assert from "node:assert/strict";
import { after, test } from "node:test";
import { fileURLToPath } from "node:url";
import { createServer } from "./support/vite.mjs";
import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";

const server = await createServer({ root: fileURLToPath(new URL("..", import.meta.url)), configFile: false, server: { middlewareMode: true, hmr: false }, esbuild: { jsx: "automatic" } });
after(() => server.close());
const { applyLiveStreamEvent } = await server.ssrLoadModule("/src/chat/events.ts");
const { ToolCallCard } = await server.ssrLoadModule("/src/chat/ChatToolActivity.tsx");
const { ToolsOpened } = await server.ssrLoadModule("/src/chat/tools/useOpenedOnce.ts");
const opened = (tool) => createElement(ToolsOpened.Provider, { value: true }, createElement(ToolCallCard, { tool }));
const { toolCallFromPayload } = await server.ssrLoadModule("/src/chat/payload.ts");
const { outputBlocks } = await server.ssrLoadModule("/src/chat/toolData.ts");
const render = (tool) => renderToStaticMarkup(opened(tool));

const args = { allProjects: true, intent: "Count chats", sql: "SELECT kind, count(*) AS n\nFROM chats GROUP BY 1" };
const rows = { columns: ["kind", "n"], rows: [["chat", 12], ["subagent", 3.123456], [null, 0]], truncated: "only the first 3 rows are shown" };

test("live and saved chat queries show SQL and a table instead of JSON", () => {
  const started = applyLiveStreamEvent({ messages: [] }, { type: "tool_start", id: "call", name: "queryChats", arguments: args });
  const live = applyLiveStreamEvent(started, { type: "tool_result", id: "call", result: rows }).messages[0].toolCalls[0];
  const saved = toolCallFromPayload({ id: "call", name: "queryChats", status: "success", input: JSON.stringify(args), intent: args.intent, result: rows }, 0);
  for (const tool of [live, saved]) {
    assert.equal(tool.input, `${args.sql}\nallProjects: true`);
    const html = render(tool);
    assert.match(html, /<th scope="col">kind<\/th>/);
    assert.match(html, /<td class="is-number">3\.1235<\/td>/);
    assert.match(html, /only the first 3 rows are shown/);
    assert.doesNotMatch(html, /[{}]|&quot;/);
  }
});

test("chat lists and matches become tables", () => {
  const chat = { chatId: "abc", title: "Database", messages: 4, models: ["a", "b"] };
  const list = render(toolCallFromPayload({ name: "listChats", result: { total: 9, chats: [chat] } }, 0));
  assert.match(list, /Database/);
  assert.match(list, /a, b/);
  assert.match(list, /1 of 9 chats/);
  const found = render(toolCallFromPayload({ name: "searchChats", result: { total: 1, matches: [{ ...chat, role: "user", stream: "main", index: 3, excerpt: "use SQLite" }] } }, 0));
  assert.match(found, /use SQLite/);
  assert.match(found, /1 of 1 matches/);
});

test("tables printed by an orchestrate script are rendered with the text around them", () => {
  const output = "Totals\nkind     | n | note\n-------- | - | ----\nchat     | 2 |\nsubagent | 1 | x\nDone";
  assert.deepEqual(outputBlocks(output), [
    { text: "Totals" },
    { table: { columns: ["kind", "n", "note"], rows: [["chat", "2", ""], ["subagent", "1", "x"]] } },
    { text: "Done" },
  ]);
  const html = render(toolCallFromPayload({ name: "orchestrate", result: { ok: true, output } }, 0));
  assert.equal(html.match(/<table>/g)?.length, 1);
  assert.equal(html.match(/<pre>/g)?.length, 2);
  assert.match(render(toolCallFromPayload({ name: "orchestrate", result: { ok: true, output: JSON.stringify(rows) } }, 0)), /<table>/);
});

test("ordinary output stays as it was printed", () => {
  for (const output of ["a | b\nc | d", "# title\n-----\ntext", '{"ok":true}', "{ broken"]) assert.deepEqual(outputBlocks(output), [{ text: output }]);
});
