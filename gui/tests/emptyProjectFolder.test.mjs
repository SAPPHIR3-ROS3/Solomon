import assert from "node:assert/strict";
import { after, test } from "node:test";
import { fileURLToPath } from "node:url";
import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { createServer } from "./support/vite.mjs";

const root = fileURLToPath(new URL("..", import.meta.url));
const server = await createServer({ root, configFile: false, server: { middlewareMode: true, hmr: false }, esbuild: { jsx: "automatic" } });
after(() => server.close());
const { SidePanel } = await server.ssrLoadModule("/src/shell/SidePanel.tsx");
const { FolderIcon } = await server.ssrLoadModule("/src/shell/sidebar/elements.tsx");
const { fetchProjectSidebarData } = await server.ssrLoadModule("/src/projects/projects.ts");

test("keeps the folder closed for projects without chats", async (context) => {
  const chat = { id: "chat", title: "Build", lastMessageAt: "2026-11-16T00:00:00Z" };
  const projects = [
    { id: "empty", name: "Empty", path: "/empty", chatCount: 0, chats: [] },
    { id: "filled", name: "Filled", path: "/filled", chatCount: 1, chats: [chat] },
  ];
  const storage = { getItem: () => null, setItem: () => {}, removeItem: () => {} };
  globalThis.window = Object.assign(new EventTarget(), { location: new URL("http://127.0.0.1/"), localStorage: storage, sessionStorage: storage });
  context.after(() => { delete globalThis.window; });
  context.mock.method(globalThis, "fetch", async () => Response.json({ projects }));
  await fetchProjectSidebarData();
  const temporaryWorkspace = { id: "temporary", name: "Temporary", path: "/temporary", displayPath: "/temporary" };
  const markup = renderToStaticMarkup(createElement(SidePanel, { appUpdate: { status: null }, armedTerminalProjectIds: [], runningTerminalProjectIds: [], bottomInset: 0, focusedChatID: null, temporaryWorkspace, width: 280 }));
  const section = (path) => markup.split("<section").find((part) => part.includes(`title="${path}"`));
  const icon = (isOpen) => renderToStaticMarkup(createElement(FolderIcon, { isOpen }));

  assert.ok(section("/empty").includes(icon(false)));
  assert.match(section("/empty"), /aria-expanded="false"/);
  assert.doesNotMatch(section("/empty"), /side-panel-project-children/);
  assert.ok(section("/temporary").includes(icon(false)));
  assert.ok(section("/filled").includes(icon(true)));
  assert.match(section("/filled"), /aria-expanded="true"/);
  assert.match(section("/filled"), /side-panel-project-children/);
});
