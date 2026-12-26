import assert from "node:assert/strict";
import { after, test } from "node:test";
import { fileURLToPath } from "node:url";
import { createServer } from "./support/vite.mjs";
import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";
const server = await createServer({ root: fileURLToPath(new URL("..", import.meta.url)), configFile: false, plugins: [{ name: "mock-notification-control", enforce: "pre", resolveId(id) { if (id.endsWith("/notifications/Notifications")) return "virtual:notifications"; }, load(id) { if (id === "virtual:notifications") return "export const NotificationControl = () => null;"; } }], server: { middlewareMode: true, hmr: false }, esbuild: { jsx: "automatic" } });
after(() => server.close());
const { ChatView } = await server.ssrLoadModule("/src/chat/ChatView.tsx");
const first = { id: "user-first", role: "user", content: "First prompt" };
const props = { chat: { id: "chat-1", title: "Test", messages: [first], status: "running" }, isStreaming: true, onSend() {}, onDeleteMessage() {}, onRemoveQueuedMessage() {}, onSendQueuedMessageNow() {}, onStopTool() {}, onStopStreaming() {} };
function sections(html) {
  const dock = html.indexOf('class="welcome-composer-dock chat-composer-dock"');
  assert.ok(dock > 0);
  return [html.slice(0, dock), html.slice(dock)];
}
test("the first prompt stays in the transcript while the assistant starts", () => {
  const [transcript, composer] = sections(renderToStaticMarkup(createElement(ChatView, props)));
  assert.match(transcript, /First prompt/);
  assert.doesNotMatch(composer, /First prompt|chat-pending-message/);
});
test("queued prompts render in order above the composer and outside the transcript", () => {
  const queuedMessages = [
    { id: "user-second", role: "user", content: "Second prompt\r\nHidden second line" },
    {
      id: "user-third",
      role: "user",
      content: "[img-1: test.png]\n[img-2] Hidden attachment line",
      images: [
        { name: "test.png", tag: "[img-1: test.png]", url: "data:image/png;base64,AAAA" },
        { name: "paste.png", tag: "[img-2]", url: "data:image/png;base64,BBBB" },
      ],
    },
    { id: "user-fourth", role: "user", content: "", images: [{ name: "legacy.png", url: "data:image/png;base64,CCCC" }] },
  ];
  const [transcript, composer] = sections(renderToStaticMarkup(createElement(ChatView, { ...props, queuedMessages })));
  assert.match(transcript, /First prompt/);
  assert.doesNotMatch(transcript, /Second prompt|test.png/);
  assert.match(composer, /aria-label="Queued messages" aria-live="polite"/);
  assert.ok(composer.indexOf("Second prompt") < composer.indexOf("test.png"));
  assert.ok(composer.indexOf("test.png") < composer.indexOf('class="chat-composer"'));
  assert.doesNotMatch(composer, /Hidden second line|Hidden attachment line/);
  assert.match(composer, /class="composer-image-tag chat-image-tag">\[img-1: test\.png\]/);
  assert.match(composer, /class="composer-image-tag chat-image-tag">\[img-2\]/);
  assert.match(composer, /alt="Open preview of test\.png" src="data:image\/png;base64,AAAA"/);
  assert.match(composer, /alt="Open preview of paste\.png" src="data:image\/png;base64,BBBB"/);
  assert.match(composer, /alt="Open preview of legacy\.png" src="data:image\/png;base64,CCCC"/);
  assert.ok(composer.indexOf('alt="Open preview of test.png"') < composer.indexOf("[img-1: test.png]"));
  assert.equal([...composer.matchAll(/aria-label="Remove queued message [123]"/g)].length, 3);
  assert.equal([...composer.matchAll(/aria-label="Send queued message [123] now" aria-pressed="false"/g)].length, 3);
});
