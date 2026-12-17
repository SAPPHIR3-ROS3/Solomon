import assert from "node:assert/strict";
import { after, test } from "node:test";
import { fileURLToPath } from "node:url";
import { createServer } from "vite";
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

test("non-text outputs win over text output", () => {
  assert.equal(modelType({ context: 0, input: [], output: 0, outputs: ["text", "image"] }), "image");
  assert.equal(modelType({ context: 0, input: [], output: 0, outputs: ["text", "audio"] }), "audio");
  assert.equal(modelType({ context: 0, input: [], output: 0, outputs: ["decisions"] }), "decision");
});

test("types without models are disabled", () => {
  const html = renderToStaticMarkup(createElement(ModelTypeRail, { active: "text", available: new Set(["text"]), onSelect: () => {} }));
  assert.match(html, /aria-label="Text" aria-pressed="true" class="is-active"/);
  assert.equal((html.match(/disabled=""/g) ?? []).length, 5);
});
