import assert from "node:assert/strict";
import { test, after } from "node:test";
import { fileURLToPath } from "node:url";
import { createServer } from "./support/vite.mjs";

const root = fileURLToPath(new URL("..", import.meta.url));
const loader = await createServer({ root, configFile: false, server: { middlewareMode: true, hmr: false } });
const { sameCustomizationCatalog } = await loader.ssrLoadModule("/src/customization/rules.ts");
after(() => loader.close());

test("catalog polling detects externally changed MCP status", () => {
  const item = { id: "one", title: "one", detail: "test" };
  assert.equal(sameCustomizationCatalog([item], [{ ...item, disabled: false }]), true);
  assert.equal(sameCustomizationCatalog([item], [{ ...item, disabled: true }]), false);
});
