import assert from "node:assert/strict";
import { test } from "node:test";
import { fileURLToPath } from "node:url";
import { createServer } from "../tests/support/vite.mjs";
import react from "@vitejs/plugin-react";
import { chromium } from "playwright-core";

const fixture = `import React from 'react';
import { createRoot } from 'react-dom/client';
import { ChatMessageGroups } from '/src/chat/ChatMessageGroups.tsx';
import { indexChatMessages } from '/src/chat/chatMessageUtils.ts';
import { applyLiveStreamEvent } from '/src/chat/chatClient.ts';
import '/src/styles.css';
import '/src/theme/themes.css';
import '/src/chat/chat.css';
const root = createRoot(document.getElementById('root'));
let chat = { id: 'chat', projectID: 'project', messages: [], source: 'daemon', status: 'running' };
window.emit = (event) => {
  chat = applyLiveStreamEvent(chat, { turn: 0, ts: new Date().toISOString(), ...event });
  root.render(React.createElement(ChatMessageGroups, { isWorking: chat.status === 'running', liveWorkedFor: 3, messages: indexChatMessages(chat.messages) }));
};
`;
const fixturePlugin = {
  name: "retry-notice-fixture",
  resolveId: (id) => id === "/retry-notice-fixture.js" ? id : null,
  load: (id) => id === "/retry-notice-fixture.js" ? fixture : null,
};

test("an interrupted answer shows the reconnection and is replaced", async () => {
  const server = await createServer({ root: fileURLToPath(new URL("..", import.meta.url)), configFile: false, plugins: [react(), fixturePlugin], server: { host: "127.0.0.1", port: 0 } });
  await server.listen();
  const browser = await chromium.launch({ executablePath: "/usr/bin/chromium", headless: true, args: ["--no-sandbox"] });
  try {
    const page = await browser.newPage({ viewport: { width: 700, height: 220 } });
    page.setDefaultTimeout(5000);
    const errors = [];
    page.on("pageerror", (error) => errors.push(error.message));
    await page.route("**/__solomon/**", (route) => route.fulfill({ json: {} }));
    await page.route("**/retry-fixture", (route) => route.fulfill({ contentType: "text/html", body: `<html><body><div id="root" class="app-shell"></div><script type="module">
      import RefreshRuntime from '/@react-refresh';
      RefreshRuntime.injectIntoGlobalHook(window);
      window.$RefreshReg$ = () => {};
      window.$RefreshSig$ = () => (type) => type;
      window.__vite_plugin_react_preamble_installed__ = true;
    </script><script type="module" src="/retry-notice-fixture.js"></script></body></html>` }));
    await page.goto(server.resolvedUrls.local[0] + "retry-fixture");
    await page.waitForFunction(() => window.emit);
    const emit = (event) => page.evaluate((value) => window.emit(value), event);
    await emit({ type: "assistant_start" });
    await emit({ type: "assistant_delta", channel: "content", delta: "Interrupted text" });
    await page.getByText("Interrupted text").waitFor();
    await emit({ type: "assistant_queued", position: 2, reasons: ["cpu", "memory"] });
    await page.getByText("in queue 2").waitFor();
    await page.getByText("CPU and memory above 80%").waitFor();
    if (process.env.SOLOMON_TEST_SCREENSHOT) await page.screenshot({ path: process.env.SOLOMON_TEST_SCREENSHOT.replace(".png", "-queue.png") });
    await emit({ type: "assistant_retry", attempt: 2, max_attempts: 6, offline: false, reason: "Claude sidecar is shutting down" });
    await page.getByText("reconnecting 2/6").waitFor();
    await page.getByText("Claude sidecar is shutting down").waitFor();
    assert.equal(await page.getByText("in queue").count(), 0);
    assert.equal(await page.getByText("Interrupted text").count(), 0);
    if (process.env.SOLOMON_TEST_SCREENSHOT) await page.screenshot({ path: process.env.SOLOMON_TEST_SCREENSHOT });
    await emit({ type: "assistant_retry", attempt: 6, max_attempts: 12, offline: true });
    await page.getByText("no internet, waiting").waitFor();
    await emit({ type: "assistant_delta", channel: "content", delta: "Complete answer" });
    await page.getByText("Complete answer").waitFor();
    assert.equal(await page.locator(".chat-retry").count(), 0);
    assert.deepEqual(errors, []);
  } finally {
    await browser.close();
    await server.close();
  }
});
