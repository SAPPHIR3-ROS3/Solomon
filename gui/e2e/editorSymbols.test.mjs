import assert from "node:assert/strict";
import { after, before, beforeEach, test } from "node:test";
import { existsSync } from "node:fs";
import { mkdir, mkdtemp, readFile, realpath, rm, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { createServer } from "vite";
import react from "@vitejs/plugin-react";
import { chromium } from "playwright-core";
import { startDaemon } from "../tests/support/daemon.mjs";

const guiRoot = fileURLToPath(new URL("..", import.meta.url));
const languageServer = fileURLToPath(new URL("../tests/support/languageServer.mjs", import.meta.url));
const executablePath = process.env.SOLOMON_TEST_BROWSER || ["/usr/bin/chromium", "/usr/bin/chromium-browser", "/usr/bin/google-chrome"].find(existsSync);
const sources = {
  "shop.py": `${"# filler\n".repeat(80)}def sell(item):\n    return item\n`,
  "use.py": "from shop import sell\nprint('é', sell(1), sell(2))\n",
  "go.go": "package a\n\nfunc Buy() {}\n\nfunc run() { Buy() }\n",
};
let fixture, workspace, cacheDir, daemon, server, browser, project;

before(async () => {
  fixture = await realpath(await mkdtemp(path.join(tmpdir(), "solomon-editor-symbols-")));
  cacheDir = path.join(fixture, "vite");
  workspace = path.join(fixture, "workspace");
  const home = path.join(fixture, "home");
  await mkdir(workspace);
  await mkdir(home);
  project = { id: "a".repeat(64), name: "Project", path: workspace, chats: [], chatCount: 0 };
  await writeFile(path.join(home, "projectsId.json"), JSON.stringify({ [workspace]: project.id }));
  daemon = await startDaemon(home);
  for (const language of [{ id: "python", name: "Python", mode: "custom", command: [process.execPath, languageServer] }, { id: "go", name: "Go", mode: "fallback" }]) {
    const response = await fetch(`${daemon.url}/__solomon/programming-languages`, { method: "PATCH", headers: { "Content-Type": "application/json" }, body: JSON.stringify(language) });
    assert.equal(response.status, 200, await response.text());
  }
  const entry = `import React from 'react';import { createRoot } from 'react-dom/client';import { EditorPage } from '/src/editor/EditorPage.tsx';
    import '/src/styles.css';import '/src/theme/themes.css';import '/src/editor/editor.css';
    createRoot(document.getElementById('root')).render(<EditorPage project={${JSON.stringify(project)}} bottomInset={0} onHome={() => {}} />);`;
  server = await createServer({ root: guiRoot, cacheDir, configFile: false, plugins: [react(), {
    name: "symbols-fixture", resolveId: id => id === "/__symbols.jsx" ? id : null, load: id => id === "/__symbols.jsx" ? entry : null,
    configureServer: vite => {
      vite.middlewares.use("/symbols-check", (_request, response) => {
        response.setHeader("Content-Type", "text/html");
        response.end('<!doctype html><div id="root" class="app-shell" data-active-view="editor"></div><script type="module" src="/__symbols.jsx"></script>');
      });
    },
  }], server: { host: "127.0.0.1", port: 0, hmr: false, proxy: daemon.proxy } });
  await server.listen();
  browser = await chromium.launch({ executablePath, headless: true, args: ["--no-sandbox"] });
});

after(async () => {
  await browser?.close();
  await server?.close();
  await daemon?.stop();
  if (fixture) await rm(fixture, { recursive: true, force: true });
});

beforeEach(async () => { for (const [name, text] of Object.entries(sources)) await writeFile(path.join(workspace, name), text); });

async function openEditor(t, name, status) {
  const context = await browser.newContext({ viewport: { width: 1200, height: 800 } });
  t.after(() => context.close());
  const page = await context.newPage();
  page.setDefaultTimeout(10000);
  page.on("pageerror", error => console.error("Editor symbols page error:", error.message));
  await page.goto(`http://127.0.0.1:${server.httpServer.address().port}/symbols-check`);
  await page.locator(`#editor-files button[title="${name}"]`).click();
  await page.locator(`.editor-language-status[title*="${status}"]`).waitFor({ timeout: 5000 }).catch(async error => { throw new Error(`${await page.locator(".editor-language-status").getAttribute("title")}: ${error.message}`); });
  return page;
}

const cursor = page => page.locator(".editor-status span", { hasText: /^Ln / }).textContent();
const activeTab = page => page.locator(".editor-tab.active .editor-tab-trigger span").textContent();
const disk = name => readFile(path.join(workspace, name), "utf8");
async function placeCursor(page, line, column) {
  await page.locator(".cm-line").nth(line - 1).click();
  await page.keyboard.press("Home");
  for (let step = 1; step < column; step++) await page.keyboard.press("ArrowRight");
}

test("definition opens the declaring file and references are listed", async t => {
  const page = await openEditor(t, "use.py", "LSP:");
  await placeCursor(page, 2, 13);
  await page.keyboard.press("F12");
  await page.waitForFunction(() => document.querySelector(".editor-tab.active .editor-tab-trigger span")?.textContent === "shop.py");
  await page.waitForFunction(() => [...document.querySelectorAll(".editor-status span")].some(span => span.textContent === "Ln 81, Col 5"));
  assert.ok(await page.locator(".cm-line", { hasText: "def sell(item):" }).isVisible());
  assert.equal(await page.locator(".symbol-panel").count(), 0);

  await page.keyboard.press("Shift+F12");
  const panel = page.getByRole("region", { name: "References to sell" });
  await panel.locator(".symbol-panel-item").nth(3).waitFor();
  assert.equal(await panel.getByRole("status").textContent(), "4 references in 2 files");
  assert.deepEqual(await panel.locator(".symbol-panel-file").allTextContents(), ["shop.py", "use.py"]);
  assert.equal(await panel.locator(".symbol-panel-badge").count(), 0);
  const [code, box] = [await page.locator(".editor-code").boundingBox(), await panel.boundingBox()];
  assert.ok(code.y + code.height <= box.y + 1);
  await panel.locator(".symbol-panel-item").nth(3).click();
  await page.waitForFunction(() => [...document.querySelectorAll(".editor-status span")].some(span => span.textContent === "Ln 2, Col 21"));
  assert.equal(await activeTab(page), "use.py");
  await panel.waitFor();
  await panel.getByRole("button", { name: "Close symbol panel" }).click();
  await panel.waitFor({ state: "detached" });

  const [x, y] = await page.locator(".cm-line").nth(0).evaluate(line => {
    const range = document.createRange(), walker = document.createTreeWalker(line, NodeFilter.SHOW_TEXT);
    let node;
    while ((node = walker.nextNode())) if (node.textContent.includes("sell")) break;
    const start = node.textContent.indexOf("sell");
    range.setStart(node, start + 1); range.setEnd(node, start + 2);
    const bounds = range.getBoundingClientRect();
    return [bounds.x + 1, bounds.y + bounds.height / 2];
  });
  await page.keyboard.down("Control");
  await page.mouse.click(x, y);
  await page.keyboard.up("Control");
  await page.waitForFunction(() => document.querySelector(".editor-tab.active .editor-tab-trigger span")?.textContent === "shop.py");
});

test("rename is previewed, uses text that was just typed, and updates open files", async t => {
  const page = await openEditor(t, "use.py", "LSP:");
  await placeCursor(page, 2, 1);
  await page.keyboard.insertText("sell(0)\n");
  await placeCursor(page, 2, 2);
  await page.keyboard.press("F2");
  const input = page.getByRole("textbox", { name: "New name" });
  await input.waitFor();
  assert.equal(await input.inputValue(), "sell");
  assert.equal(await input.evaluate(element => element === document.activeElement), true);
  await input.fill("trade");
  await input.press("Enter");
  const apply = page.getByRole("button", { name: "Rename 5 occurrences" });
  await apply.waitFor();
  assert.equal(await disk("shop.py"), sources["shop.py"]);
  assert.equal(await page.locator(".symbol-panel-item").first().locator("code").textContent(), "sell → trade");
  await input.press("Enter");
  await page.getByText("Renamed to trade: 5 occurrences in 2 files").waitFor();
  assert.equal(await disk("shop.py"), sources["shop.py"].replace("sell", "trade"));
  assert.equal(await disk("use.py"), "from shop import trade\ntrade(0)\nprint('é', trade(1), trade(2))\n");
  await page.waitForFunction(() => document.querySelector(".cm-content").textContent.includes("trade(0)"));
  assert.match(await cursor(page), /^Ln 2, /);
  assert.equal(await page.locator(".editor-tab.active i").count(), 0);
  await page.keyboard.press("F12");
  await page.waitForFunction(() => document.querySelector(".editor-tab.active .editor-tab-trigger span")?.textContent === "shop.py");
});

test("without a server results are marked and a rename cannot be applied", async t => {
  const page = await openEditor(t, "go.go", "Internal fallback");
  await placeCursor(page, 5, 15);
  await page.keyboard.press("Shift+F12");
  await page.getByText("2 references in 1 file").waitFor();
  await page.getByText("Text search", { exact: true }).waitFor();
  await page.keyboard.press("Escape");
  await page.locator(".symbol-panel").waitFor({ state: "detached" });
  await page.keyboard.press("Shift+F12");
  await page.getByText("2 references in 1 file").waitFor();
  await page.keyboard.press("F2");
  const input = page.getByRole("textbox", { name: "New name" });
  await input.fill("Trade");
  await input.press("Enter");
  await page.getByText("Check and edit each one").waitFor();
  assert.deepEqual(await page.locator(".symbol-panel-kind").allTextContents(), ["declaration", "code"]);
  assert.equal(await page.getByRole("button", { name: "Preview" }).isDisabled(), true);
  await input.press("Enter");
  await input.press("Escape");
  await page.locator(".symbol-panel").waitFor({ state: "detached" });
  assert.equal(await disk("go.go"), sources["go.go"]);
});

test("the same operations answer a plain request from the terminal", async () => {
  const response = await fetch(`${daemon.url}/__solomon/language?project=${project.id}`, { method: "POST", body: JSON.stringify({ action: "definition", path: "use.py", line: 1, symbol: "sell" }) });
  const result = await response.json();
  assert.deepEqual([result.items[0].path, result.items[0].line, result.server], ["shop.py", 81, path.basename(process.execPath)]);
});
