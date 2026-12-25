import assert from "node:assert/strict";
import { after, test } from "node:test";
import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { fileURLToPath } from "node:url";
import { createServer } from "./support/vite.mjs";

globalThis.window = { location: { protocol: "http:", hostname: "localhost" }, addEventListener() {}, removeEventListener() {} };
const server = await createServer({ root: fileURLToPath(new URL("..", import.meta.url)), configFile: false, server: { middlewareMode: true, hmr: false } });
after(() => server.close());
const { GeneralSettings } = await server.ssrLoadModule("/src/settings/GeneralSettings.tsx");
const render = query => renderToStaticMarkup(createElement(GeneralSettings, { query }));

test("general settings contain the update channel and automatic update switches", () => {
  const html = render("");
  assert.match(html, /id="update-channel"/);
  assert.match(html, /id="auto-update-label"/);
  assert.match(html, /id="auto-upgrade-label"/);
});

test("update settings are searchable on their own", () => {
  const html = render("nightly");
  assert.match(html, /id="update-channel"/);
  assert.doesNotMatch(html, /id="user-name"/);
  assert.doesNotMatch(html, /id="auto-upgrade-label"/);
});
