import assert from "node:assert/strict";
import { after, test } from "node:test";
import { fileURLToPath } from "node:url";
import { createServer } from "./support/vite.mjs";
import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";

const server = await createServer({ root: fileURLToPath(new URL("..", import.meta.url)), configFile: false, server: { middlewareMode: true, hmr: false }, esbuild: { jsx: "automatic" } });
after(() => server.close());
const { ChatMessageGroups } = await server.ssrLoadModule("/src/chat/ChatMessageGroups.tsx");
const { indexChatMessages } = await server.ssrLoadModule("/src/chat/chatMessageUtils.ts");
const { applyLiveStreamEvent, liveChatFromPayload } = await server.ssrLoadModule("/src/chat/chatClient.ts");
const { dropDeliveredMessages, nextPostedMessage } = await server.ssrLoadModule("/src/chat/queue/posting.ts");

const base = () => liveChatFromPayload({ id: "chat", status: "running", messages: [
  { id: "u", role: "user", content: "check the CI" },
  { id: "a", role: "assistant", content: "" },
] }, "project");
const apply = (chat, events) => events.reduce((next, event) => applyLiveStreamEvent(next, event), chat);
const start = { type: "tool_start", id: "ci", name: "orchestrate", intent: "Watch the CI", arguments: { source: "package main", intent: "Watch the CI" } };
const moved = { type: "tool_result", id: "ci", name: "orchestrate", result: { ok: true, status: "running", runId: "run1", output_so_far: "step 1" } };
const done = { type: "tool_result", id: "ci", name: "orchestrate", result: { ok: true, runId: "run1", output: "all green", tool_calls: 1 } };
const tools = (chat) => chat.messages.flatMap((message) => message.toolCalls ?? []);
const render = (chat) => renderToStaticMarkup(createElement(ChatMessageGroups, { isWorking: true, messages: indexChatMessages(chat.messages) }));

test("a background script keeps one running card until its result arrives", () => {
  const foreground = apply(base(), [start]);
  assert.doesNotMatch(render(foreground), /ASYNC/);
  const running = apply(foreground, [moved]);
  assert.equal(tools(running)[0].status, "running");
  assert.match(render(running), /is-running[^]*ASYNC<\/span><span class="chat-code-mode-label">CODE/);
  const finished = apply(running, [done]);
  assert.equal(tools(finished)[0].status, "success");
  assert.equal(tools(finished)[0].result.output, "all green");
  assert.match(render(finished), /is-success[^]*ASYNC/);
});

test("run controls never add a card", () => {
  const events = ["activeRuns", "runLogs"].flatMap((name) => [
    { type: "tool_start", id: name, name, intent: name, arguments: { runId: "run1" } },
    { type: "tool_result", id: name, name, result: { count: 1 } },
  ]);
  const chat = apply(base(), [start, moved, ...events, { type: "assistant_end", tool_calls: [{ id: "ci", name: "orchestrate", arguments: {} }, { id: "w", name: "activeRuns", arguments: {} }] }]);
  assert.deepEqual(tools(chat).map((tool) => tool.id), ["ci"]);
  const saved = liveChatFromPayload({ id: "chat", messages: [{ id: "a", role: "assistant", content: "", toolCalls: [{ id: "ci", name: "orchestrate", async: true, status: "running", result: { status: "success", subagentStatus: "running", runId: "run1" } }, { id: "w", name: "runLogs" }] }] }, "project");
  assert.deepEqual(tools(saved).map(({ id, status, async }) => ({ id, status, async })), [{ id: "ci", status: "running", async: true }]);
});

test("a message written during a background script is posted once and leaves the queue when delivered", () => {
  const question = { id: "user-1", role: "user", content: "how is it going?" };
  assert.equal(nextPostedMessage(apply(base(), [start]), [question], new Map()), undefined);
  const running = apply(base(), [start, moved]);
  assert.equal(nextPostedMessage(running, [question], new Map()), question);
  assert.equal(nextPostedMessage(running, [question], new Map([["user-1", "ci"]])), undefined);
  assert.equal(nextPostedMessage(running, [{ ...question, content: "/compact" }, question], new Map()), undefined);
  assert.equal(nextPostedMessage(apply(running, [done]), [question], new Map()), undefined);
  const event = { type: "user_message", user: { id: "stream-user-user-1", requestId: "user-1", role: "user", content: question.content } };
  const delivered = apply(running, [event, event]);
  assert.equal(delivered.messages.filter((message) => message.requestID === "user-1").length, 1);
  assert.deepEqual(dropDeliveredMessages(delivered, [question]), []);
  const answered = apply(delivered, [{ type: "assistant_start", turn: 3 }, { type: "assistant_delta", turn: 3, channel: "content", delta: "step 1 is done" }, done]);
  assert.equal(tools(answered)[0].status, "success");
  assert.equal(answered.messages.at(-1).content, "step 1 is done");
});
