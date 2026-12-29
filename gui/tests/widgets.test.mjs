import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { after, test } from "node:test";
import { fileURLToPath } from "node:url";
import { runInNewContext } from "node:vm";
import { createServer } from "./support/vite.mjs";
import { renderToStaticMarkup } from "react-dom/server";
import { createElement } from "react";

const root = fileURLToPath(new URL("..", import.meta.url));
const server = await createServer({ root, server: { middlewareMode: true, hmr: false } });
after(() => server.close());
const { isWidgetID, widgetFromPayload } = await server.ssrLoadModule("/src/chat/widgets/client.ts");
const { MarkdownContent } = await server.ssrLoadModule("/src/chat/MarkdownContent.tsx");
const { pageMessage, widgetDocument } = await server.ssrLoadModule("/src/chat/widgets/page.ts");
const { mergeReply } = await server.ssrLoadModule("/src/chat/widgets/reply.ts");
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

test("a widget block written with single backticks still renders", () => {
  const html = render("`widget\n7f3a91c2\n`\n\nDone.", { projectID: "p", chatID: "c" });
  assert.match(html, /chat-widget is-loading/);
  assert.match(html, /Done\./);
});

test("malformed widget IDs show a notice once the reply is complete", () => {
  assert.match(render("```widget\nnot-an-id\n```\n", { projectID: "p", chatID: "c" }), /not a valid widget ID/);
  assert.match(render("```widget\n7f3a91c2\n```\n", null), /only available inside its chat/);
});

test("widget pages are wrapped with the policy, theme and bridge before their own markup", () => {
  const html = widgetDocument("<!doctype html><html><head><title>Mine</title></head></html>", name => name === "--color-accent" ? " #123456" : "");
  assert.match(html, /^<!doctype html>/);
  assert.match(html, /default-src 'none'/);
  assert.match(html, /webrtc 'block'/);
  assert.match(html, /--color-accent:#123456/);
  assert.match(html, /:root,:root body\{scrollbar-width:none!important\}/);
  assert.ok(html.indexOf("Content-Security-Policy") < html.indexOf("solomonWidget"));
  assert.ok(html.indexOf("solomonWidget") < html.indexOf("<title>Mine"));
});

test("the interface limits frames to the widget frame where the policy can name the address", () => {
  const script = readFileSync(new URL("../index.html", import.meta.url), "utf8").match(/<script>([^<]*frame-src [^<]*)<\/script>/)[1];
  const policies = (protocol, host) => {
    const added = [];
    runInNewContext(script, { location: { protocol, host }, document: { createElement: () => ({}), head: { append: node => added.push(node.content) } } });
    return added;
  };
  assert.deepEqual(policies("http:", "127.0.0.1:64000"), ["frame-src http://127.0.0.1:64000/__solomon/widget-frame"]);
  assert.deepEqual(policies("wails:", "wails"), ["frame-src wails://wails/__solomon/widget-frame"]);
  assert.deepEqual(policies("http:", "[::1]:64000"), []);
});

test("widget page messages are validated", () => {
  assert.deepEqual(pageMessage({ solomonWidget: "height", value: 1200.4 }), { type: "height", value: 1201 });
  assert.deepEqual(pageMessage({ solomonWidget: "height", value: 1 }), { type: "height", value: 40 });
  assert.equal(pageMessage({ solomonWidget: "height", value: "12" }), null);
  assert.equal(pageMessage({ solomonWidget: "reply", value: "  " }), null);
  assert.deepEqual(pageMessage({ solomonWidget: "reply", value: " Option B " }), { type: "reply", value: "Option B" });
  assert.equal(pageMessage({ solomonWidget: "open", value: "javascript:alert(1)" }), null);
  assert.deepEqual(pageMessage({ solomonWidget: "open", value: "https://example.com" }), { type: "open", value: "https://example.com" });
  assert.equal(pageMessage(null), null);
});

test("a widget reply replaces its previous one and keeps the rest of the draft", () => {
  assert.equal(mergeReply("", "", "A"), "A");
  assert.equal(mergeReply("A", "A", "B"), "B");
  assert.equal(mergeReply("My note", "", "A"), "My note\nA");
  assert.equal(mergeReply("My note\nA", "A", "B"), "My note\nB");
});
