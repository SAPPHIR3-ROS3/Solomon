import assert from "node:assert/strict";
import { test } from "node:test";
import { mkdir, mkdtemp, rm, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { createServer } from "vite";
import react from "@vitejs/plugin-react";
import { hookRefreshPlugin } from "../hookRefreshPlugin.ts";

test("editing the hooks of a TypeScript file changes the signature React Refresh compares", async () => {
  const root = await mkdtemp(join(tmpdir(), "solomon-hook-refresh-"));
  await mkdir(join(root, "src"));
  const hook = join(root, "src", "useValue.ts");
  await writeFile(hook, 'import { useState } from "react";\nexport function useValue() { const [value] = useState(1); return value; }\n');
  await writeFile(join(root, "src", "plain.ts"), "export const answer: number = 42;\n");
  const server = await createServer({
    root, configFile: false, logLevel: "silent", appType: "custom", cacheDir: join(root, "cache"),
    server: { middlewareMode: true, ws: false, watch: null }, optimizeDeps: { noDiscovery: true, include: [] },
    resolve: { alias: { react: join(import.meta.dirname, "../node_modules/react/index.js"), "/@react": "/@react" } },
    plugins: [hookRefreshPlugin(), react()],
  });
  const signature = async () => {
    const result = await server.transformRequest("/src/useValue.ts");
    return result.code.match(/_s\(useValue, "([^"]+)"/)?.[1];
  };
  try {
    const before = await signature();
    assert.ok(before, "the hook has no refresh signature");
    await writeFile(hook, 'import { useRef, useState } from "react";\nexport function useValue() { useRef(0); const [value] = useState(1); return value; }\n');
    server.moduleGraph.invalidateAll();
    const after = await signature();
    assert.ok(after);
    assert.notEqual(after, before);
    assert.doesNotMatch((await server.transformRequest("/src/plain.ts")).code, /RefreshSig/);
  } finally {
    await server.close();
    await rm(root, { recursive: true, force: true });
  }
});
