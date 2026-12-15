import assert from "node:assert/strict";
import { after, test } from "node:test";
import { fileURLToPath } from "node:url";
import { createServer } from "vite";
const server = await createServer({ root: fileURLToPath(new URL("..", import.meta.url)), configFile: false, server: { middlewareMode: true, hmr: false } });
after(() => server.close());
const { usageWebSummary } = await server.ssrLoadModule("/src/chat/usageWebSummary.ts");

test("web commands collapse to main command and target", () => {
  assert.deepEqual(usageWebSummary({ command: `curl -s -H "Authorization: Bearer x" -d '{"a":1}' https://api.example.com/v1/items`, intent: "x" }), { command: "curl", targets: ["https://api.example.com/v1/items"] });
  assert.deepEqual(usageWebSummary({ command: "cd /tmp && sudo /usr/bin/wget http://10.0.0.5:8080/file.tar | tar x" }), { command: "wget", targets: ["http://10.0.0.5:8080/file.tar"] });
  assert.deepEqual(usageWebSummary({ command: "ping -c 3 192.168.1.20" }), { command: "ping", targets: ["192.168.1.20"] });
});

test("non web commands keep the raw arguments", () => {
  assert.equal(usageWebSummary({ command: "echo approved", trueshell: true }), null);
  assert.equal(usageWebSummary(undefined), null);
});
