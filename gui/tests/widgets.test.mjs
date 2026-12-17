import assert from "node:assert/strict";
import { after, test } from "node:test";
import { fileURLToPath } from "node:url";
import { createServer } from "vite";
import { renderToStaticMarkup } from "react-dom/server";
import { createElement } from "react";

const root = fileURLToPath(new URL("..", import.meta.url));
const server = await createServer({ root, server: { middlewareMode: true, hmr: false } });
after(() => server.close());
const { isWidgetID, widgetFromPayload } = await server.ssrLoadModule("/src/chat/widgets/client.ts");
const { MarkdownContent } = await server.ssrLoadModule("/src/chat/MarkdownContent.tsx");
const { WidgetScopeContext } = await server.ssrLoadModule("/src/chat/widgets/scope.ts");

test("widget IDs are eight lowercase hex digits", () => {
  assert.equal(isWidgetID("7f3a91c2"), true);
  assert.equal(isWidgetID("7f3a91c"), false);
  assert.equal(isWidgetID("7F3A91C2"), false);
  assert.equal(isWidgetID("w7f3a91c"), false);
});

test("widget payload item URLs resolve against the daemon origin", () => {
  const widget = widgetFromPayload({ id: "7f3a91c2", type: "gallery", title: "Foxes", createdAt: "2026-12-17T15:42:00Z", valid: true, items: [{ name: "fox.png", mime: "image/png", width: 2, height: 2, url: "/__solomon/projects/p/chats/c/widgets/7f3a91c2/0" }] }, "http://127.0.0.1:9000");
  assert.equal(widget.items[0].url, "http://127.0.0.1:9000/__solomon/projects/p/chats/c/widgets/7f3a91c2/0");
  assert.equal(widget.valid, true);
  assert.equal(widget.createdAt, Date.parse("2026-12-17T15:42:00Z"));
});

function render(content, scope) {
  return renderToStaticMarkup(createElement(WidgetScopeContext.Provider, { value: scope }, createElement(MarkdownContent, { content })));
}

test("a widget fence renders a widget instead of a code block", () => {
  const html = render("Here:\n\n```widget\n7f3a91c2\n```\n", { projectID: "p", chatID: "c" });
  assert.match(html, /chat-widget is-loading/);
  assert.doesNotMatch(html, /chat-code-block/);
});

test("malformed widget IDs show a notice once the reply is complete", () => {
  assert.match(render("```widget\nnot-an-id\n```\n", { projectID: "p", chatID: "c" }), /not a valid widget ID/);
  assert.match(render("```widget\n7f3a91c2\n```\n", null), /only available inside its chat/);
});
