import assert from "node:assert/strict";
import { after, before, test } from "node:test";
import { existsSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { createServer } from "../tests/support/vite.mjs";
import { chromium } from "playwright-core";

let server;
let browser;
let page;

before(async () => {
  server = await createServer({ root: fileURLToPath(new URL("..", import.meta.url)), configFile: false, plugins: [{
    name: "surfaces-test-entry",
    configureServer(server) {
      server.middlewares.use("/surfaces-test.html", (_request, response) => {
        response.setHeader("Content-Type", "text/html");
        response.end('<!doctype html><div id="root"></div><script type="module" src="/surfaces-test-entry.js"></script>');
      });
    },
    resolveId(id) { if (id === "/surfaces-test-entry.js") return "\0surfaces-test-entry.js"; },
    load(id) {
      if (id === "\0surfaces-test-entry.js") return `
        import React from 'react';
        import {createRoot} from 'react-dom/client';
        import '/src/styles.css';
        import '/src/theme/themes.css';
        import '/src/typography.css';
        import {Surfaces} from '/src/shell/surfaces/index.tsx';
        import {AtMentionInput} from '/src/home/AtMentionInput.tsx';
        import '/src/home/welcome.css';
        import {confirmDialog, promptDialog} from '/src/shell/surfaces/store.ts';
        const h = React.createElement;
        window.ask = (kind, options) => { window.answer = undefined; void (kind === 'confirm' ? confirmDialog : promptDialog)(options).then(value => { window.answer = { value }; }); };
        const noClips = [];
        function Images() {
          const [value, setValue] = React.useState('');
          const [images, setImages] = React.useState([]);
          window.attach = async () => {
            const canvas = Object.assign(document.createElement('canvas'), { width: 300, height: 200 });
            const blob = await new Promise(resolve => canvas.toBlob(resolve));
            setImages([{ id: 0, kind: 'image', name: 'picture.png', tag: '[img-0]', blob, url: URL.createObjectURL(blob) }]);
            setValue('[img-0] ');
          };
          return h('div', { className: 'app-shell', style: { minHeight: 0 } }, h(AtMentionInput, { 'aria-label': 'Message', clips: noClips, value, onChange: setValue, images, onImagesChange: setImages, placeholder: '' }));
        }
        createRoot(document.getElementById('root')).render(h(React.Fragment, null,
          h('main', { style: { padding: 60, display: 'grid', gap: 16, justifyItems: 'start' } },
            h('div', { title: 'Outer hint' }, h('button', { id: 'hinted', title: 'Inner hint' }, 'Hover')),
            h('form', { onSubmit: event => event.preventDefault() }, h('input', { 'aria-label': 'Required field', required: true }), h('input', { required: true }), h('button', null, 'Submit')),
            h('textarea', { 'aria-label': 'Notes', defaultValue: 'alpha beta' }),
            h('p', { id: 'copy' }, 'Selectable paragraph'),
            h('div', { id: 'blank', style: { width: 80, height: 40 } }),
            h('div', null, ...['checkbox', 'radio'].flatMap(type => [h('input', { key: type, type, defaultChecked: true }), h('input', { key: type + '-off', type })])),
            h('input', { type: 'file' }), h(Images)),
          h(Surfaces)));
      `;
    },
  }], server: { host: "127.0.0.1", port: 0 } });
  await server.listen();
  const executablePath = process.env.SOLOMON_TEST_BROWSER || ["/usr/bin/chromium", "/usr/bin/chromium-browser", "/usr/bin/google-chrome"].find(existsSync);
  assert.ok(executablePath, "Chromium is required");
  browser = await chromium.launch({ executablePath, headless: true, args: ["--no-sandbox"] });
  page = await browser.newPage({ viewport: { width: 900, height: 700 } });
  page.setDefaultTimeout(4000);
  page.on("pageerror", error => console.error(error.stack));
  page.on("dialog", () => assert.fail("native dialogs must not open"));
  await page.addInitScript(() => {
    window.clipboard = "pasted";
    window.runtime = {
      Environment: async () => ({ platform: "linux" }),
      BrowserOpenURL: () => {},
      ClipboardGetText: async () => window.clipboard,
      ClipboardSetText: async text => { window.clipboard = text; return true; },
    };
    window.addEventListener("contextmenu", event => { window.nativeMenu = !event.defaultPrevented; });
  });
  await page.goto(`${server.resolvedUrls.local[0]}surfaces-test.html`);
  await page.waitForFunction(() => typeof window.ask === "function");
  await page.locator("#hinted").waitFor();
});

after(async () => {
  await browser?.close();
  await server?.close();
});

const answer = async () => { await page.waitForFunction(() => window.answer); return page.evaluate(() => window.answer.value); };
const ask = (kind, options) => page.evaluate(([kind, options]) => window.ask(kind, options), [kind, options]);

test("confirmations use the app dialog and keep keyboard events inside it", async () => {
  const options = { title: "Remove it?", message: "It is gone afterwards.", confirmLabel: "Remove", danger: true };
  await page.evaluate(() => { window.escapes = 0; window.addEventListener("keydown", event => { if (event.key === "Escape") window.escapes++; }); });
  await ask("confirm", options);
  const dialog = page.getByRole("alertdialog", { name: "Remove it?" });
  await dialog.waitFor();
  assert.equal(await page.evaluate(() => document.activeElement.textContent), "Cancel");
  await page.keyboard.press("Escape");
  assert.equal(await answer(), false);
  assert.equal(await page.evaluate(() => window.escapes), 0);
  await ask("confirm", options);
  await dialog.waitFor();
  await page.keyboard.press("ArrowRight");
  await page.keyboard.press("Enter");
  assert.equal(await answer(), true);
  await ask("confirm", options);
  await page.mouse.click(5, 5);
  assert.equal(await answer(), false);
});

test("prompts return the edited text or null", async () => {
  const options = { title: "Rename thread", label: "Thread name", value: "Old", confirmLabel: "Rename" };
  await ask("prompt", options);
  await page.getByRole("dialog", { name: "Rename thread" }).waitFor();
  await page.keyboard.type("New");
  await page.keyboard.press("Enter");
  assert.equal(await answer(), "New");
  await ask("prompt", options);
  await page.getByLabel("Thread name").fill(" ");
  assert.equal(await page.getByRole("button", { name: "Rename", exact: true }).isDisabled(), true);
  await page.getByRole("button", { name: "Cancel" }).click();
  assert.equal(await answer(), null);
});

test("image text is typed in the app dialog without closing the editor", async () => {
  await page.evaluate(() => window.attach());
  await page.getByAltText("Open preview of picture.png").click();
  const editor = page.getByRole("dialog", { name: "Image preview: picture.png" });
  await editor.waitFor();
  await page.getByRole("button", { name: "Text", exact: true }).click();
  const canvas = page.getByLabel("Image editing canvas");
  const dialog = page.getByRole("dialog", { name: "Add text" });
  await canvas.click();
  await dialog.waitFor();
  await page.keyboard.press("Escape");
  await dialog.waitFor({ state: "detached" });
  assert.equal(await editor.count(), 1);
  assert.equal(await page.getByRole("button", { name: "Undo" }).isDisabled(), true);
  await canvas.click();
  await dialog.waitFor();
  await page.keyboard.type("Label");
  await page.keyboard.press("Enter");
  await page.waitForFunction(() => document.querySelector('[aria-label="Undo"]')?.disabled === false);
  await page.keyboard.press("Escape");
  await editor.waitFor({ state: "detached" });
});

test("desktop tooltips replace the native ones and restore titles", async () => {
  await page.locator("#hinted").hover();
  await page.getByRole("tooltip").waitFor();
  assert.equal(await page.getByRole("tooltip").innerText(), "Inner hint");
  assert.equal(await page.locator('[title="Outer hint"], [title="Inner hint"]').count(), 0);
  await page.locator("#blank").hover();
  await page.getByRole("tooltip").waitFor({ state: "detached" });
  assert.equal(await page.locator('[title="Outer hint"], [title="Inner hint"]').count(), 2);
});

test("form validation shows one app hint on the first invalid field", async () => {
  await page.getByRole("button", { name: "Submit" }).click();
  const hint = page.locator(".surface-hint.is-invalid");
  await hint.waitFor();
  assert.ok(await hint.innerText());
  assert.equal(await page.evaluate(() => document.activeElement.getAttribute("aria-label")), "Required field");
  await page.keyboard.type("x");
  await hint.waitFor({ state: "detached" });
});

test("the desktop text menu edits fields and copies selected text", async () => {
  const notes = page.getByLabel("Notes");
  const item = name => page.getByRole("menuitem", { name, exact: true });
  await notes.click({ button: "right" });
  await item("Select all").click();
  await notes.click({ button: "right", position: { x: 20, y: 12 } });
  assert.equal(await page.evaluate(() => window.nativeMenu), false);
  await item("Paste").click();
  await page.waitForFunction(() => document.querySelector("textarea").value.includes("pasted"));
  await page.evaluate(() => getSelection().selectAllChildren(document.getElementById("copy")));
  await page.locator("#copy").dispatchEvent("contextmenu", { bubbles: true, cancelable: true, clientX: 80, clientY: 200 });
  assert.equal(await item("Paste").count(), 0);
  await item("Copy").click();
  assert.equal(await page.evaluate(() => window.clipboard), "Selectable paragraph");
  await page.evaluate(() => getSelection().removeAllRanges());
  await page.locator("#blank").click({ button: "right" });
  assert.equal(await page.getByRole("menu").count(), 0);
  assert.equal(await page.evaluate(() => window.nativeMenu), false);
});
