import assert from "node:assert/strict";
import { after, test } from "node:test";
import { existsSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { createServer } from "../tests/support/vite.mjs";
import { chromium } from "playwright-core";

const fixture = `import React from 'react';
import { createRoot } from 'react-dom/client';
import { useAppUpdate } from '/src/shell/useAppUpdate.ts';
import { ChatPanelToggle } from '/src/shell/ChatPanelToggle.tsx';
import '/src/styles.css';
import '/src/pulse.css';
import '/src/theme/themes.css';
function Fixture() {
  const appUpdate = useAppUpdate();
  const [open, setOpen] = React.useState(false);
  const [focused, setFocused] = React.useState(null);
  window.focusChat = setFocused;
  return <main className="app-shell"><ChatPanelToggle appUpdate={appUpdate} focusedChatID={focused} isOpen={open} onToggle={() => setOpen(value => !value)} /></main>;
}
createRoot(document.getElementById('root')).render(<Fixture />);`;
const server = await createServer({
  root: fileURLToPath(new URL("..", import.meta.url)), configFile: false,
  plugins: [{ name: "attention-fixture", resolveId: id => id === "/__attention.tsx" ? id : null, load: id => id === "/__attention.tsx" ? fixture : null }],
  server: { host: "127.0.0.1", port: 0, hmr: false }, esbuild: { jsx: "automatic" },
});
await server.listen();
after(() => server.close());
const browser = await chromium.launch({ executablePath: process.env.SOLOMON_TEST_BROWSER || ["/usr/bin/chromium", "/usr/bin/google-chrome"].find(existsSync), headless: true, args: ["--no-sandbox"] });
after(() => browser.close());

async function openFixture(state) {
  const page = await browser.newPage({ viewport: { width: 400, height: 200 } });
  page.setDefaultTimeout(10000);
  const posts = [];
  await page.route("**/__attention", route => route.fulfill({ contentType: "text/html", body: '<div id="root"></div><script type="module" src="/__attention.tsx"></script>' }));
  await page.route("**/__solomon/**", route => {
    const path = new URL(route.request().url()).pathname;
    if (route.request().method() === "POST") posts.push(path);
    if (path.endsWith("/active-agents")) return route.fulfill({ json: { projects: [], awaitingInput: state.waiting.map(chatID => ({ chatID, projectID: "p" })) } });
    if (path.endsWith("/helper-update")) return route.fulfill({ json: { phase: state.helper, auto_install: true } });
    return route.fulfill({ json: { current: "v1", phase: state.app } });
  });
  const polled = page.waitForResponse(response => response.url().endsWith("/active-agents"));
  await page.goto(`${server.resolvedUrls.local[0]}__attention`);
  await polled;
  return { page, posts, toggle: page.locator(".side-panel-toggle"), blinking: page.locator(".side-panel-toggle.needs-attention") };
}

const animation = locator => locator.locator("svg").evaluate(node => getComputedStyle(node).animationName);

test("the closed panel button blinks while another chat needs input", async () => {
  const state = { waiting: [], app: "idle", helper: "idle" };
  const { page, toggle, blinking } = await openFixture(state);
  assert.equal(await blinking.count(), 0);
  assert.equal(await animation(toggle), "none");
  state.waiting = ["a"];
  await blinking.waitFor();
  assert.equal(await animation(toggle), "chat-activity-pulse");
  assert.equal(await toggle.getAttribute("title"), "Expand side panel: a chat needs your input");
  if (process.env.SOLOMON_TEST_SCREENSHOT) await page.screenshot({ path: process.env.SOLOMON_TEST_SCREENSHOT });
  await page.evaluate(() => window.focusChat("a"));
  await blinking.waitFor({ state: "detached" });
  await page.evaluate(() => window.focusChat("b"));
  await blinking.waitFor();
  await page.getByRole("button", { name: "Expand side panel", exact: true }).click();
  await page.getByRole("button", { name: "Collapse side panel", exact: true }).waitFor();
  assert.equal(await blinking.count(), 0);
  await toggle.click();
  await blinking.waitFor();
  state.waiting = [];
  await blinking.waitFor({ state: "detached" });
  await page.close();
});

test("the closed panel button blinks for updates without installing them", async () => {
  for (const state of [{ waiting: [], app: "available", helper: "idle" }, { waiting: [], app: "ready", helper: "idle" }, { waiting: [], app: "idle", helper: "ready" }]) {
    const { page, posts, toggle, blinking } = await openFixture(state);
    await blinking.waitFor();
    assert.equal(await toggle.getAttribute("title"), "Expand side panel: an update is available");
    assert.deepEqual(posts, []);
    await page.close();
  }
  const { page, blinking } = await openFixture({ waiting: [], app: "downloading", helper: "idle" });
  assert.equal(await blinking.count(), 0);
  await page.close();
});

test("the button keeps a steady highlight with reduced motion", async () => {
  const { page, toggle, blinking } = await openFixture({ waiting: ["a"], app: "idle", helper: "idle" });
  await page.emulateMedia({ reducedMotion: "reduce" });
  await blinking.waitFor();
  assert.equal(await animation(toggle), "none");
  await page.close();
});
