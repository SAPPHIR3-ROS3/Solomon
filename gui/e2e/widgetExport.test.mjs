import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";
import { mkdtemp, rm, writeFile } from "node:fs/promises";
import { createServer } from "node:http";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { after, test } from "node:test";
import { fileURLToPath, pathToFileURL } from "node:url";
import { connectionPage, linkCases, navigationCases } from "./composer/widgetConnections.mjs";
import { escapes, tools } from "./composer/widgetEscapes.mjs";
import { page as chat } from "./composer/fixture.mjs";

const requests = [];
const target = createServer((request, response) => { requests.push(request.url); response.end(); });
await new Promise(resolve => target.listen(0, "127.0.0.1", resolve));
const out = "http://127.0.0.1:" + target.address().port + "/";
const resources = "for(const make of [()=>fetch(out),()=>solomon.fetch(out),()=>new WebSocket(out.replace('http','ws')),()=>navigator.sendBeacon(out),()=>{new Image().src=out},()=>import(out),()=>new EventSource(out)])try{Promise.resolve(make()).catch(()=>{})}catch{}";
const cases = { resources, ...linkCases, ...navigationCases };
const extra = ["<p>x</p><script>solomon.fetch('" + out + "').catch(error=>{document.querySelector('p').textContent=error.message})</script>", "<a href='" + out + "source'>Source</a>", escapes, tools];
const sources = [...Object.values(cases).map(action => connectionPage(action, out)), ...extra];
const root = fileURLToPath(new URL("../../", import.meta.url));
const files = JSON.parse(execFileSync("go", ["run", "gui/e2e/composer/exportPages.go"], { cwd: root, input: JSON.stringify(sources), maxBuffer: 1 << 28 }));
const folder = await mkdtemp(join(tmpdir(), "solomon-export-"));
const context = await chat.context().browser().newContext();
after(async () => { await context.close(); target.closeAllConnections(); target.close(); await rm(folder, { recursive: true, force: true }); });

async function open(index) {
  const path = join(folder, index + ".html");
  await writeFile(path, files[index]);
  const page = await context.newPage();
  await page.addInitScript(() => {
    window.messages = [];
    window.addEventListener("message", event => window.messages.push(event.data));
  });
  await page.goto(pathToFileURL(path).href);
  return page;
}

for (const [index, name] of Object.keys(cases).entries()) {
  test("an exported page sends no request with " + name, async () => {
    requests.length = 0;
    const page = await open(index);
    await page.waitForFunction(() => window.messages.some(data => data?.tried));
    await page.waitForTimeout(500);
    await page.close();
    assert.deepEqual(requests, []);
  });
}

const first = Object.keys(cases).length;

test("solomon.fetch fails with a reason in an exported page", async () => {
  const page = await open(first);
  await page.frameLocator("iframe").getByText("A saved page has no network access").waitFor();
  await page.close();
});

test("a link in an exported page shows its address before it opens", async () => {
  requests.length = 0;
  const page = await open(first + 1);
  await page.frameLocator("iframe").getByText("Source").click();
  const link = page.locator("#link a");
  await link.waitFor();
  assert.equal(await link.textContent(), out + "source");
  assert.deepEqual(requests, []);
  const [opened] = await Promise.all([context.waitForEvent("page"), link.click()]);
  await opened.waitForLoadState();
  assert.ok(requests.includes("/source"));
  await opened.close();
  await page.close();
});

test("no frame of an exported page gets WebRTC", async () => {
  const page = await open(first + 2);
  await page.waitForFunction(() => ["self", "links", "property", "attribute"].every(name => window.messages.some(data => data?.probe === name)));
  await page.waitForTimeout(1500);
  const probes = await page.evaluate(() => window.messages.filter(data => data?.probe));
  assert.deepEqual(probes.filter(probe => probe.rtc?.includes("function")), []);
  assert.equal(probes.find(probe => probe.probe === "links").count, 0);
  await page.close();
});

test("ordinary scripts keep working in an exported page", async () => {
  const page = await open(first + 3);
  const frame = page.frameLocator("iframe");
  await frame.locator("#go").click();
  await frame.locator("#out", { hasText: "2" }).waitFor();
  await frame.getByText("bold").click();
  await frame.getByText("clicked").waitFor();
  await page.close();
});
