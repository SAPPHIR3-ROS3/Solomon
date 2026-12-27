import assert from "node:assert/strict";
import { after, test } from "node:test";
import { existsSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { createServer } from "../tests/support/vite.mjs";
import { chromium } from "playwright-core";

const fixture = `
import { Terminal } from '@xterm/xterm';
import '@xterm/xterm/css/xterm.css';
import { installTerminalClipboard } from '/src/terminal-panel/clipboard.ts';
const host = document.getElementById('root');
const term = new Terminal();
term.open(host);
installTerminalClipboard(term, host);
window.sent = [];
term.onData(data => window.sent.push(data));
term.write('hello world', () => { window.term = term; term.focus(); });
`;
const server = await createServer({
  root: fileURLToPath(new URL("..", import.meta.url)), configFile: false,
  plugins: [{
    name: "terminal-clipboard-fixture", enforce: "pre",
    resolveId: (id) => id === "/__clipboard_fixture.ts" ? id : undefined,
    load: (id) => id === "/__clipboard_fixture.ts" ? fixture : undefined,
  }],
  server: { host: "127.0.0.1", port: 0, hmr: false },
});
await server.listen();
after(() => server.close());
const executablePath = process.env.SOLOMON_TEST_BROWSER || ["/usr/bin/chromium", "/usr/bin/google-chrome"].find(existsSync);
assert.ok(executablePath, "Install Chromium or set SOLOMON_TEST_BROWSER");
const browser = await chromium.launch({ executablePath, headless: true, args: ["--no-sandbox"] });
after(() => browser.close());

for (const surface of ["web", "desktop"]) {
  for (const os of ["Linux x86_64", "Macintosh; Intel Mac OS X 10_15_7"]) {
    test(`terminal clipboard shortcuts on ${surface} (${os})`, async () => {
      const context = await browser.newContext({ userAgent: `Mozilla/5.0 (${os})`, permissions: ["clipboard-read", "clipboard-write"] });
      try {
        const page = await context.newPage();
        page.setDefaultTimeout(10000);
        if (surface === "desktop") await page.addInitScript(() => {
          let value = "";
          window.runtime = {
            ClipboardGetText: async () => value,
            ClipboardSetText: async (text) => { value = text; return true; },
          };
        });
        await page.route("**/__clipboard_fixture", route => route.fulfill({ contentType: "text/html", body: '<div id="root"></div><script type="module" src="/__clipboard_fixture.ts"></script>' }));
        await page.goto(`${server.resolvedUrls.local[0]}__clipboard_fixture`);
        await page.waitForFunction(() => window.term);
        const setClipboard = (text) => page.evaluate(value => window.runtime?.ClipboardSetText ? window.runtime.ClipboardSetText(value) : navigator.clipboard.writeText(value), text);
        const clipboardIs = (text) => page.waitForFunction(async expected => await (window.runtime?.ClipboardGetText ? window.runtime.ClipboardGetText() : navigator.clipboard.readText()) === expected, text);
        const sentIs = async (expected) => {
          await page.waitForFunction(count => window.sent.join("").length >= count, expected.length);
          assert.equal(await page.evaluate(() => window.sent.splice(0).join("")), expected);
        };
        const select = () => page.evaluate(() => window.term.select(0, 0, 5));

        await page.keyboard.press("Control+c");
        await sentIs("\x03");
        await setClipboard("pasted");
        await select();
        await page.keyboard.press("Control+c");
        if (os.startsWith("Mac")) {
          await sentIs("\x03");
          await page.keyboard.press("Control+v");
          await sentIs("\x16");
          return;
        }
        await clipboardIs("hello");
        assert.equal(await page.evaluate(() => window.term.hasSelection()), false);
        await page.keyboard.press("Control+c");
        await sentIs("\x03");

        await setClipboard("other");
        await select();
        await page.keyboard.press("Control+Shift+c");
        await clipboardIs("hello");
        await page.keyboard.press("Control+v");
        await sentIs("hello");
        await page.keyboard.press("Control+Shift+v");
        await sentIs("hello");

        if (surface === "desktop") {
          await setClipboard("");
          await page.keyboard.press("Control+v");
          await sentIs("\x16");
        } else {
          await page.evaluate(async () => {
            const canvas = Object.assign(document.createElement("canvas"), { width: 1, height: 1 });
            const blob = await new Promise(resolve => canvas.toBlob(resolve));
            await navigator.clipboard.write([new ClipboardItem({ "image/png": blob })]);
          });
          await page.keyboard.press("Control+v");
          await sentIs("\x16");
        }
      } finally { await context.close(); }
    });
  }
}
