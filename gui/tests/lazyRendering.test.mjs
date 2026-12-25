import assert from "node:assert/strict";
import { after, test } from "node:test";
import { fileURLToPath } from "node:url";
import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { createServer } from "./support/vite.mjs";

const server = await createServer({ root: fileURLToPath(new URL("..", import.meta.url)), configFile: false, server: { middlewareMode: true, hmr: false }, esbuild: { jsx: "automatic" } });
after(() => server.close());
const { ToolCallCard } = await server.ssrLoadModule("/src/chat/ChatToolActivity.tsx");
const { ToolsOpened } = await server.ssrLoadModule("/src/chat/tools/useOpenedOnce.ts");
const { reconcileHistoryWindow } = await server.ssrLoadModule("/src/chat/useChatHistoryWindow.ts");
const { visibleCommitRange, CommitGraph } = await server.ssrLoadModule("/src/shell/right-panel/CommitGraph.tsx");
const { MarkdownContent } = await server.ssrLoadModule("/src/chat/MarkdownContent.tsx");

test("a tool card renders its result only once it has been opened", () => {
  const tool = { id: "tool", name: "shell", intent: "List files", status: "success", result: { output: "needle.txt", status: "success" } };
  const card = createElement(ToolCallCard, { tool });
  const closed = renderToStaticMarkup(card);
  assert.match(closed, /List files/);
  assert.doesNotMatch(closed, /needle\.txt/);
  assert.match(renderToStaticMarkup(createElement(ToolsOpened.Provider, { value: true }, card)), /needle\.txt/);
});

test("an extended window survives a render without new messages", () => {
  const messages = Array.from({ length: 256 }, (_, index) => ({ id: `m-${index}`, role: index % 2 ? "assistant" : "user", content: "" }));
  const filled = { key: "chat", start: 230, length: 256, headID: "m-0", pinned: true, partial: false };
  assert.equal(reconcileHistoryWindow(filled, messages), filled);
  const opening = { key: "chat", start: 0, length: 0, headID: "", pinned: true, partial: true };
  const loaded = reconcileHistoryWindow(opening, messages.map(message => ({ ...message, content: "x".repeat(600) })));
  assert.equal(loaded.start, 252);
  assert.equal(loaded.partial, true);
});

test("the commit graph renders the rows around the visible part", () => {
  assert.deepEqual(visibleCommitRange(0, 220, 1000), { start: 0, end: 40 });
  assert.deepEqual(visibleCommitRange(11000, 220, 1000), { start: 470, end: 540 });
  assert.deepEqual(visibleCommitRange(99999, 220, 12), { start: 11, end: 12 });
  assert.deepEqual(visibleCommitRange(0, 220, 0), { start: 0, end: 0 });
  const commits = Array.from({ length: 500 }, (_, index) => ({ hash: `h${index}`, shortHash: `h${index}`, author: "A", authoredAt: "2026-01-01T00:00:00Z", subject: `Commit ${index}`, parents: index < 499 ? [`h${index + 1}`] : [], refs: [] }));
  const html = renderToStaticMarkup(createElement(CommitGraph, { branchesDisabled: false, commits, onSelectBranch() {} }));
  assert.match(html, /height:11000px/);
  assert.match(html, /Commit 0</);
  assert.ok(html.match(/<li/g).length <= 40);
});

test("Markdown extensions stay available to the messages that use them", () => {
  const render = content => renderToStaticMarkup(createElement(MarkdownContent, { content }));
  assert.match(render("~~gone~~"), /<del>gone<\/del>/);
  assert.match(render("see www.example.com"), /<a [^>]*href="http:\/\/www\.example\.com"/);
  assert.match(render("- [ ] task"), /type="checkbox"/);
  assert.match(render("| a |\n|---|\n| b |"), /<table/);
  assert.match(render("text[^1]\n\n[^1]: note"), /footnote/);
  assert.match(render("mail me@example.com"), /mailto:me@example\.com/);
  assert.match(render("$x^2$"), /class="katex"/);
});
