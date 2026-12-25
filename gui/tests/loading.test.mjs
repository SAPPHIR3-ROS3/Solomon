import assert from "node:assert/strict";
import { after, afterEach, test } from "node:test";
import { fileURLToPath } from "node:url";
import { readFileSync, readdirSync } from "node:fs";
import { dirname, join, relative } from "node:path";
import { createServer } from "./support/vite.mjs";

const root = fileURLToPath(new URL("..", import.meta.url));
const server = await createServer({ root, configFile: false, server: { middlewareMode: true, hmr: false } });
globalThis.window ??= { location: new URL("http://localhost/") };
const chats = await server.ssrLoadModule("/src/chat/chatClient.ts");
const versions = await server.ssrLoadModule("/src/chat/snapshotVersions.ts");
const history = await server.ssrLoadModule("/src/chat/useChatHistoryWindow.ts");
const realFetch = globalThis.fetch;
afterEach(() => { globalThis.fetch = realFetch; });
after(() => server.close());

const styledElsewhere = [
  "editor/pdf.css", "settings/licenses/licenses.css", "settings/models/types.css", "settings/provider-actions.css",
  "shell/appErrorBoundary.css", "shell/surfaces/style.css",
];

test("page styles list every stylesheet, so lazy pages cannot reorder the cascade", () => {
  const source = join(root, "src");
  const imported = new Map();
  for (const file of readdirSync(source, { recursive: true }).filter((file) => /\.tsx?$/.test(file))) {
    for (const [, path] of readFileSync(join(source, file), "utf8").matchAll(/^import "([^"]+\.css)";/gm)) {
      const style = path.startsWith(".") ? relative(source, join(source, dirname(file), path)).replaceAll("\\", "/") : path;
      imported.set(style, [...(imported.get(style) ?? []), file.replaceAll("\\", "/")]);
    }
  }
  const missing = [...imported].filter(([, files]) => !files.some((file) => file === "pageStyles.ts" || file === "main.tsx")).map(([style]) => style);
  assert.deepEqual(missing.sort(), styledElsewhere);
});

test("a known version is sent and an unchanged chat is not transferred", async () => {
  const requests = [];
  globalThis.fetch = async (url) => {
    requests.push(String(url));
    if (String(url).includes("known=")) return new Response(null, { status: 204 });
    return Response.json({ id: "chat", title: "Chat", messages: [], version: "v/1" });
  };
  const chat = await chats.fetchLiveChat("project", "chat");
  assert.equal(versions.snapshotVersion(chat), "v/1");
  assert.equal(await chats.fetchChangedLiveChat("project", "chat", versions.snapshotVersion(chat)), null);
  assert.match(requests.at(-1), /\?known=v%2F1$/);
  assert.equal(versions.snapshotVersion({ ...chat }), undefined);
});

test("the first paint covers the newest turns and keeps a turn whole", () => {
  const messages = Array.from({ length: 200 }, (_, index) => ({ id: String(index), role: index % 10 === 0 ? "user" : "assistant", content: "x".repeat(1000) }));
  assert.equal(history.firstPaintStart(messages), 190);
  assert.equal(history.firstPaintStart(messages.slice(0, 3)), 0);
  assert.equal(history.firstPaintStart([]), 0);
  const short = messages.map((message) => ({ ...message, role: "user", content: "" }));
  assert.equal(history.firstPaintStart(short), history.tailHistoryStart(short));
});
