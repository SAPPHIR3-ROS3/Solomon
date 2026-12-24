import assert from "node:assert/strict";
import { after, before, test } from "node:test";
import { existsSync } from "node:fs";
import { mkdtemp, readFile, rm } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { fileURLToPath } from "node:url";
import { createServer } from "vite";
import { chromium } from "playwright-core";

let server, browser, page, cache, origin, projects;
const commands = [];
const screenshots = process.env.SOLOMON_TEST_SCREENSHOTS;

before(async () => {
  cache = await mkdtemp(join(tmpdir(), "solomon-licenses-"));
  server = await createServer({
    root: fileURLToPath(new URL("..", import.meta.url)), cacheDir: cache,
    server: { host: "127.0.0.1", port: 0, hmr: false },
  });
  await server.listen();
  origin = server.resolvedUrls.local[0];
  const executablePath = process.env.SOLOMON_TEST_BROWSER || ["/usr/bin/chromium", "/usr/bin/google-chrome"].find(existsSync);
  assert.ok(executablePath, "Install Chromium or set SOLOMON_TEST_BROWSER");
  browser = await chromium.launch({ executablePath, headless: true, args: ["--no-sandbox"] });
  page = await browser.newPage({ viewport: { width: 1280, height: 800 } });
  const catalog = await readFile(new URL("../../internal/licenses/catalog.json", import.meta.url), "utf8");
  projects = JSON.parse(catalog).entries.length;
  await page.route("**/__solomon/**", (route) => {
    const path = new URL(route.request().url()).pathname;
    if (path.endsWith("/licenses")) return route.fulfill({ contentType: "application/json", body: catalog });
    if (path.endsWith("/commands")) commands.push(route.request().postData());
    if (path.endsWith("/projects")) return route.fulfill({ json: { projects: [], reasoningEffort: "medium", fastMode: false, userName: "" } });
    return route.fulfill({ status: 503, json: { error: "unavailable" } });
  });
}, { timeout: 60000 });

after(async () => {
  await browser?.close();
  await server?.close();
  if (cache) await rm(cache, { recursive: true, force: true });
});

async function runCommand(text) {
  await page.goto(origin);
  const input = page.locator("textarea:not([readonly])").first();
  await input.fill(text);
  await input.press("Escape");
  await page.locator(".welcome-send:visible").first().click();
}

test("/license <name> opens the license of that project", async () => {
  await runCommand("/license headroom");
  const section = page.locator('section[aria-label="Licenses"]');
  await section.getByText("TERMS AND CONDITIONS FOR USE").waitFor();
  assert.equal(await section.locator("li").count(), 1);
  assert.equal(new URL(page.url()).pathname, "/settings");
  assert.deepEqual(commands, []);
  if (screenshots) await page.screenshot({ path: join(screenshots, "license.png") });
});

test("/license list opens every project with closed licenses", async () => {
  await runCommand("/license list");
  const section = page.locator('section[aria-label="Licenses"]');
  await section.getByRole("heading", { name: /npm packages/ }).waitFor();
  assert.equal(await section.locator("li").count(), projects);
  assert.equal(await section.locator("pre").count(), 0);
  if (screenshots) await page.screenshot({ path: join(screenshots, "list.png") });
  await section.getByRole("searchbox").fill("pdfium");
  await section.getByRole("button", { name: "Show license of github.com/klippa-app/go-pdfium" }).click();
  assert.match(await section.locator("pre").innerText(), /Permission is hereby granted/);
});

test("a license fits a phone screen", async () => {
  await page.setViewportSize({ width: 390, height: 780 });
  await runCommand("/licenses katex");
  const section = page.locator('section[aria-label="Licenses"]');
  await section.getByText("Khan Academy").first().waitFor();
  assert.equal(await section.evaluate((element) => element.scrollWidth <= element.clientWidth), true);
  if (screenshots) await page.screenshot({ path: join(screenshots, "phone.png") });
});
