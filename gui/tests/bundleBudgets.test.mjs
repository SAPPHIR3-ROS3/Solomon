import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";
import { stripTypeScriptTypes } from "node:module";
import { test } from "node:test";

const source = await readFile(new URL("../bundleBudgets.ts", import.meta.url), "utf8");
const { bundleBudgetsPlugin } = await import(`data:text/javascript;base64,${Buffer.from(stripTypeScriptTypes(source)).toString("base64")}`);

function warningsFor(size, modules) {
  const warnings = [];
  bundleBudgetsPlugin().generateBundle.call({ warn: message => warnings.push(message) }, {}, {
    test: { type: "chunk", fileName: "test.js", code: "x".repeat(size), modules: Object.fromEntries(modules.map(id => [id, {}])) },
  });
  return warnings;
}

test("bundle budgets keep the 500 kB warning for application and unrelated vendor code", () => {
  for (const module of ["/src/App.tsx", "/node_modules/other/index.js"]) {
    assert.equal(warningsFor(500_000, [module]).length, 0);
    assert.match(warningsFor(500_001, [module])[0], /500 kB bundle budget/);
  }
});

test("only isolated Mermaid engines receive the larger budgets", () => {
  for (const [module, limit] of [
    ["/node_modules/elkjs/lib/elk-worker.min.js", 1_650_000],
    ["/node_modules/@mermaid-js/plugin-math/dist/engine.js", 1_900_000],
  ]) {
    assert.equal(warningsFor(limit, [module]).length, 0);
    assert.ok(warningsFor(limit + 1, [module])[0].includes(`${limit / 1000} kB bundle budget`));
    assert.match(warningsFor(600_000, [module, "/src/App.tsx"])[0], /500 kB bundle budget/);
  }
});

test("Vite warning limit follows the largest declared dependency budget", () => {
  assert.equal(bundleBudgetsPlugin().config().build.chunkSizeWarningLimit, 1900);
});
