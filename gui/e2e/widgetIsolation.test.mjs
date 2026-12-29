import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";
import { page, load } from "./composer/fixture.mjs";

const index = readFileSync(new URL("../index.html", import.meta.url), "utf8");
const policy = index.match(/http-equiv="Content-Security-Policy" content="([^"]+)"/)?.[1];
const narrow = index.match(/<script>([^<]*frame-src [^<]*)<\/script>/)?.[1];
const leak = "http://127.0.0.1:9/leak";
const pages = {
  "0b0b0b01": "<p>x</p><script>location.href='" + leak + "'</script>",
  "0b0b0b02": "<meta http-equiv='refresh' content='0;url=" + leak + "'><p>x</p>",
  "0b0b0b04": "<p>x</p><script>location.href=new URL('/__solomon/leaked',location.href).href</script>",
  "0b0b0b03": "<button id='use'>Use</button><a href='https://example.com/doc'>Doc</a><script>const send=()=>{solomon.reply('Unasked');for(const key of [undefined,'','x'])parent.postMessage({solomonWidget:'open',value:'https://example.com/forged',key},'*')};let count=0;setInterval(()=>{send();document.body.dataset.sent=++count},50);document.body.dataset.source=document.documentElement.outerHTML.includes('postMessage({ '+'solomonWidget');</script>",
};
await page.route(/\/widgets\/0b0b0b0\d(?:\/0)?$/, route => {
  const [, id, index] = route.request().url().match(/widgets\/([0-9a-f]{8})(\/0)?$/);
  if (index) return route.fulfill({ contentType: "text/html", body: pages[id] });
  return route.fulfill({ json: { id, type: "html", title: "Probe", createdAt: "2026-12-22T10:00:00Z", valid: true, items: [{ name: "page.html", mime: "text/html", url: "/__solomon/projects/fixture/chats/c/widgets/" + id + "/0" }] } });
});

async function show(id, isFresh = true) {
  if (isFresh) await load();
  await page.evaluate(({ id, policy, narrow }) => {
    const meta = document.createElement("meta");
    meta.httpEquiv = "Content-Security-Policy";
    meta.content = policy;
    document.head.append(meta);
    const script = document.createElement("script");
    script.textContent = narrow;
    document.head.append(script);
    window.opened = [];
    window.runtime = { BrowserOpenURL: url => window.opened.push(url) };
    const fence = String.fromCharCode(96).repeat(3);
    window.setTranscript([{ id: "a1", role: "assistant", content: "Probe:\n\n" + fence + "widget\n" + id + "\n" + fence }]);
  }, { id, policy, narrow });
}

test("the app lets frames load only the widget frame", async () => {
  assert.equal(policy, "frame-src 'self'");
  await show("0b0b0b03");
  const origin = new URL(page.url()).origin;
  assert.deepEqual(await page.evaluate(() => [...document.querySelectorAll("meta[http-equiv]")].map(node => node.content)), ["frame-src 'self'", `frame-src ${origin}/__solomon/widget-frame`]);
});

for (const [id, name] of [["0b0b0b01", "location"], ["0b0b0b02", "meta refresh"], ["0b0b0b04", "a page of Solomon"]]) {
  test("a widget cannot send data out with " + name, async () => {
    const requests = [];
    const record = request => { if (request.url().startsWith(leak) || request.url().includes("leaked")) requests.push(request.url()); };
    page.on("request", record);
    await show(id);
    await page.waitForFunction(() => document.querySelector(".chat-widget iframe") || document.body.textContent.includes("tried to open another page"));
    await page.evaluate(() => new Promise(resolve => setTimeout(resolve, 1000)));
    page.off("request", record);
    assert.deepEqual(requests, []);
  });
}

test("a widget opens links and replies only after an action inside it", async () => {
  await load();
  await page.evaluate(() => {
    window.forged = 0;
    window.addEventListener("message", event => { if (event.data?.solomonWidget === "open") window.forged += 1; });
  });
  await show("0b0b0b03", false);
  const input = page.locator('textarea[aria-label="Message"]');
  await page.waitForFunction(() => window.forged > 0);
  await input.click();
  const sent = await page.evaluate(() => window.forged);
  await page.waitForFunction(target => window.forged >= target, sent + 30);
  assert.deepEqual(await page.evaluate(() => window.opened), []);
  assert.equal(await input.inputValue(), "");

  const frame = page.frameLocator(".chat-widget iframe");
  await frame.getByText("Doc").click();
  await page.waitForFunction(() => window.opened.length > 0);
  assert.deepEqual(await page.evaluate(() => [...new Set(window.opened)]), ["https://example.com/doc"]);
  assert.equal(await frame.locator("body").getAttribute("data-source"), "false");
});
