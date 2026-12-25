import assert from "node:assert/strict";
import { after, test } from "node:test";
import { fileURLToPath } from "node:url";
import { createServer } from "./support/vite.mjs";

const server = await createServer({ root: fileURLToPath(new URL("..", import.meta.url)), configFile: false, server: { middlewareMode: true, hmr: false } });
after(() => server.close());
const { applyLiveStreamEvent } = await server.ssrLoadModule("/src/chat/chatClient.ts");
const { collapseArchive, prependHistory } = await server.ssrLoadModule("/src/chat/archive.ts");
const { chatPresentationKey } = await server.ssrLoadModule("/src/chat/chatPresentationKey.ts");
const { historyRangeAround, reconcileHistoryWindow } = await server.ssrLoadModule("/src/chat/useChatHistoryWindow.ts");

const start = (messages) => ({ id: "chat", projectID: "project", title: "Chat", source: "daemon", status: "running", messages });
const user = (id, content, checkpointSeq) => ({ id, role: "user", content, checkpointSeq });
const reply = (id, content, checkpointSeq) => ({ id, role: "assistant", content, checkpointSeq });
const card = (number, extra) => ({ id: `compaction-${number}`, role: "assistant", kind: "compaction", content: "", summary: `Summary ${number}`, historyAvailable: true, ...extra });
const snapshot = (chat, messages, replay = false) => applyLiveStreamEvent(chat, { type: "chat_snapshot", chat: { id: "chat", messages } }, "", replay);
const shown = (chat) => chat.messages.map((message) => message.summary ?? message.content);
const uniqueKeys = (chat) => {
  const keys = chat.messages.map(chatPresentationKey);
  assert.equal(new Set(keys).size, keys.length, keys.join("\n"));
  return keys;
};

test("the first compaction keeps the open transcript above its card without remounting it", () => {
  const before = start([user("m-0", "one", 0), reply("m-1", "first", 1), user("user-9", "pending")]);
  const keys = before.messages.map(chatPresentationKey);
  let chat = snapshot(before, [card(0), user("m-1", "pending", 0)]);
  assert.deepEqual(shown(chat), ["one", "first", "Summary 0", "pending"]);
  assert.deepEqual(uniqueKeys(chat).filter((_, index) => index !== 2), keys);
  assert.equal(chat.messages[2].historyAvailable, false);
  const afterKeys = uniqueKeys(chat);
  chat = snapshot(chat, [card(0), user("m-1", "pending", 0), reply("m-2", "second", 1)]);
  assert.deepEqual(shown(chat), ["one", "first", "Summary 0", "pending", "second"]);
  assert.deepEqual(uniqueKeys(chat).slice(0, 4), afterKeys);
});

test("leaving the chat hides the retained messages and offers the server history", () => {
  let chat = snapshot(start([user("m-0", "one", 0), reply("m-1", "first", 1)]), [card(0)]);
  chat = collapseArchive(chat);
  assert.deepEqual(shown(chat), ["Summary 0"]);
  assert.equal(chat.messages[0].historyAvailable, true);
  assert.deepEqual(shown(snapshot(chat, [card(0)])), ["Summary 0"]);
  const loaded = start([user("m-archive-0-0", "loaded"), card(0, { historyAvailable: false })]);
  assert.equal(collapseArchive(loaded), loaded);
});

test("replaying a compaction that was already loaded does not bring its messages back", () => {
  let chat = start([card(0), user("m-1", "pending", 0)]);
  chat = applyLiveStreamEvent(chat, { type: "chat_start", chat: { id: "chat", messages: [user("m-0", "one", 0)] } }, "", true);
  assert.deepEqual(shown(snapshot(chat, [card(0), user("m-1", "pending", 0)], true)), ["Summary 0", "pending"]);
});

test("older archives load above messages retained by a later compaction", () => {
  let chat = snapshot(start([card(0), user("m-1", "two", 0), reply("m-2", "second", 1)]), [card(1)]);
  assert.deepEqual(shown(chat), ["two", "second", "Summary 1"]);
  assert.equal(chat.messages.at(-1).historyAvailable, true);
  chat = snapshot(chat, [card(1), user("m-1", "three", 0)]);
  assert.equal(chat.messages[2].historyAvailable, true);
  const earlier = [user("m-archive-0-0", "one", 0), reply("m-archive-0-1", "first", 1), user("m-archive-1-0", "two", 0), reply("m-archive-1-1", "second", 1)];
  chat = prependHistory(chat, earlier);
  assert.deepEqual(shown(chat), ["one", "first", "two", "second", "Summary 1", "three"]);
  uniqueKeys(chat);
  assert.equal(prependHistory(chat, earlier), chat);
});

test("a compaction does not move the rendered window", () => {
  const messages = Array.from({ length: 130 }, (_, index) => index % 2 ? reply(`m-${index}`, `r${index}`, index) : user(`m-${index}`, `p${index}`, index));
  const opened = { key: "chat", start: 10, length: messages.length, headID: "m-0", pinned: true };
  assert.equal(reconcileHistoryWindow(opened, snapshot(start(messages), [card(0)]).messages).start, 10);
});

test("a distant jump renders whole turns around the target", () => {
  const messages = Array.from({ length: 1000 }, (_, index) => index % 5 ? reply(`m-${index}`, "r") : user(`m-${index}`, "p"));
  assert.deepEqual(historyRangeAround(messages, 500), { start: 480, end: 560 });
  assert.deepEqual(historyRangeAround(messages, 0), { start: 0, end: 60 });
  assert.deepEqual(historyRangeAround(messages, 995), { start: 940 });
  const window = { key: "chat", start: 480, end: 560, length: 1000, headID: "m-0", pinned: false };
  assert.equal(reconcileHistoryWindow(window, [...messages, user("m-1000", "p")]).end, 560);
  assert.equal(reconcileHistoryWindow(window, messages.slice(0, 550)).end, undefined);
});
