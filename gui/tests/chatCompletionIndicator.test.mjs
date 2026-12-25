import assert from "node:assert/strict";
import { test } from "node:test";
import { readFile } from "node:fs/promises";
import { fileURLToPath } from "node:url";
import { createServer } from "./support/vite.mjs";
import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";

const root = fileURLToPath(new URL("..", import.meta.url));
const server = await createServer({ root, configFile: false, server: { middlewareMode: true, hmr: false }, esbuild: { jsx: "automatic" } });
const { markChatCompletionRead, markChatCompletionUnread, shouldMarkChatCompletionUnread } = await server.ssrLoadModule("/src/chat/unreadCompletion.ts");
const { activeAgentsSnapshotFromPayload } = await server.ssrLoadModule("/src/shell/ActiveAgentsPage.tsx");
const { awaitingInputMarkers } = await server.ssrLoadModule("/src/shell/sidebar/awaitingInput.ts");
const { ChatListButton } = await server.ssrLoadModule("/src/shell/SidePanel.tsx");

const base = { chatID: "chat-1", currentCursor: 8, eventSequence: 9, eventType: "run_end", isReplay: false, selectedChatID: null };

test("marks a new live completion unread only when its chat is not selected", () => {
  assert.equal(shouldMarkChatCompletionUnread(base), true);
  assert.equal(shouldMarkChatCompletionUnread({ ...base, selectedChatID: "chat-1" }), false);
  assert.equal(shouldMarkChatCompletionUnread({ ...base, eventType: "assistant_end" }), false);
});

test("accepts a replayed completion only when its sequence is newer than the stored cursor", () => {
  assert.equal(shouldMarkChatCompletionUnread({ ...base, isReplay: true }), true);
  assert.equal(shouldMarkChatCompletionUnread({ ...base, isReplay: true, eventSequence: 8 }), false);
  for (const eventSequence of [7, 0, -1, Infinity, -Infinity, NaN]) {
    assert.equal(shouldMarkChatCompletionUnread({ ...base, isReplay: true, eventSequence }), false);
  }
  assert.equal(shouldMarkChatCompletionUnread({ ...base, isReplay: true, eventSequence: undefined }), false);
});

test("unread and read transitions are immutable and idempotent", () => {
  const initial = new Set(["other"]);
  assert.equal(markChatCompletionUnread(initial, ""), initial);
  const unread = markChatCompletionUnread(initial, "chat-1");
  assert.deepEqual([...unread], ["other", "chat-1"]);
  assert.equal(initial.has("chat-1"), false);
  assert.equal(markChatCompletionUnread(unread, "chat-1"), unread);
  const read = markChatCompletionRead(unread, "chat-1");
  assert.equal(unread.has("chat-1"), true);
  assert.equal(read.has("chat-1"), false);
  assert.deepEqual([...read], ["other"]);
  assert.equal(markChatCompletionRead(read, "chat-1"), read);
});

test("renders a steady green indicator for completed unread chats but keeps active work blue", () => {
  const props = { chatID: "chat-1", dateTime: "2026-01-01T00:00:00Z", isUnreadCompleted: true, onClick: () => {}, onContextMenu: () => {}, onContextMenuKey: () => {}, timeLabel: "now", title: "Build" };
  const unread = renderToStaticMarkup(createElement(ChatListButton, props));
  assert.match(unread, /side-panel-chat is-unread-completed/);
  assert.match(unread, /side-panel-chat-working-dot is-completed/);
  assert.match(unread, /completed, unread/);
  const active = renderToStaticMarkup(createElement(ChatListButton, { ...props, isWorking: true }));
  assert.match(active, /side-panel-chat is-working/);
  assert.match(active, /side-panel-chat-working-dot"/);
  assert.doesNotMatch(active, /is-completed/);
});

test("activity pulse excludes completed sidebar indicators", async () => {
  const pulseCSS = await readFile(new URL("../src/pulse.css", import.meta.url), "utf8");
  const stylesCSS = await readFile(new URL("../src/styles/chats.css", import.meta.url), "utf8");
  assert.match(pulseCSS, /\.app-shell \.side-panel-chat-working-dot:not\(\.is-completed\),/);
  assert.doesNotMatch(pulseCSS, /\.app-shell \.side-panel-chat-working-dot\s*[,\{]/);
  assert.match(stylesCSS, /\.side-panel-chat-working-dot\.is-completed\s*\{[^}]*animation: none;[^}]*opacity: 1;/);
});

test("marks a chat that needs input alongside its working state", async () => {
  const props = { chatID: "chat-1", isWorking: true, onClick: () => {}, onContextMenu: () => {}, onContextMenuKey: () => {}, timeLabel: "now", title: "Build" };
  const waiting = renderToStaticMarkup(createElement(ChatListButton, { ...props, isAwaitingInput: true }));
  assert.match(waiting, /side-panel-chat is-working is-awaiting-input/);
  assert.match(waiting, /Build, input required/);
  assert.doesNotMatch(renderToStaticMarkup(createElement(ChatListButton, props)), /is-awaiting-input|input required/);
  const pulseCSS = await readFile(new URL("../src/pulse.css", import.meta.url), "utf8");
  assert.equal(pulseCSS.match(/\.app-shell \.is-awaiting-input::after,/g)?.length, 2);
});

test("reads chats awaiting input and tolerates daemons that do not report them", () => {
  const waiting = { chatID: "chat-1", projectID: "project" };
  assert.deepEqual(activeAgentsSnapshotFromPayload({ projects: [], awaitingInput: [waiting, "chat-2", null] }).awaitingInput, [waiting]);
  assert.deepEqual(activeAgentsSnapshotFromPayload({ projects: [] }).awaitingInput, []);
  assert.deepEqual(activeAgentsSnapshotFromPayload(null).projects, []);
});

test("moves the input marker to the closest visible row", () => {
  const base = { awaitingInput: [{ chatID: "a", projectID: "p" }], focusedChatID: null, hasMoreChats: true, isProjectOpen: true, projectID: "p", visibleChatIDs: ["a"] };
  const markers = (change) => {
    const { chatIDs, folder, showMore } = awaitingInputMarkers({ ...base, ...change });
    return { chats: [...chatIDs], folder, showMore };
  };
  assert.deepEqual(markers({}), { chats: ["a"], folder: false, showMore: false });
  assert.deepEqual(markers({ visibleChatIDs: ["b"] }), { chats: [], folder: false, showMore: true });
  assert.deepEqual(markers({ visibleChatIDs: ["b"], hasMoreChats: false }), { chats: [], folder: true, showMore: false });
  assert.deepEqual(markers({ isProjectOpen: false }), { chats: [], folder: true, showMore: false });
  assert.deepEqual(markers({ isProjectOpen: false, focusedChatID: "a" }), { chats: [], folder: false, showMore: false });
  assert.deepEqual(markers({ isProjectOpen: false, projectID: "other" }), { chats: [], folder: false, showMore: false });
  const both = [...base.awaitingInput, { chatID: "c", projectID: "p" }];
  assert.deepEqual(markers({ awaitingInput: both }), { chats: ["a"], folder: false, showMore: true });
});

await server.close();
