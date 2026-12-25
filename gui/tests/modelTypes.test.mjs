import assert from "node:assert/strict";
import { after, test } from "node:test";
import { fileURLToPath } from "node:url";
import { createServer } from "./support/vite.mjs";
import { renderToStaticMarkup } from "react-dom/server";
import { createElement } from "react";

const root = fileURLToPath(new URL("..", import.meta.url));
const server = await createServer({ root, server: { middlewareMode: true, hmr: false } });
after(() => server.close());
const { modelType, ModelTypeRail } = await server.ssrLoadModule("/src/home/modelTypes.tsx");

test("models without output metadata are text models", () => {
  assert.equal(modelType(undefined), "text");
  assert.equal(modelType({ context: 0, input: ["text"], output: 0 }), "text");
});

test("image and video outputs win over text, upcoming types do not", () => {
  assert.equal(modelType({ context: 0, input: [], output: 0, outputs: ["text", "image"] }), "image");
  assert.equal(modelType({ context: 0, input: [], output: 0, outputs: ["text", "audio"] }), "text");
  assert.equal(modelType({ context: 0, input: [], output: 0, outputs: ["decisions"] }), "decision");
});

test("types without models are disabled and upcoming types explain themselves", () => {
  const html = renderToStaticMarkup(createElement(ModelTypeRail, { active: "text", available: new Set(["text"]), onSelect: () => {} }));
  assert.match(html, /aria-label="Text" aria-pressed="true" class="is-active"/);
  assert.equal((html.match(/ disabled=""/g) ?? []).length, 2);
  assert.deepEqual([...html.matchAll(/aria-disabled="true" aria-label="([^"]+)"/g)].map((match) => match[1]), ["Audio, coming soon", "3D, coming soon", "Decision, coming soon"]);
  assert.match(html, /title="Audio models are not available yet\. They will arrive in a future update\."/);
});
