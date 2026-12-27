import assert from "node:assert/strict";
import { test } from "node:test";
import { page, load } from "./composer/fixture.mjs";

const pages = {
  "0a0a0a01": `<style>#box{height:200px}</style><div id="box"><button id="a">A</button><button id="b">B</button><button id="grow">Grow</button><a href="https://example.com/doc">Doc</a><a href="#box">Top</a></div><form onsubmit="this.dataset.sent=1"><button id="submit">Go</button></form><output id="net"></output>
<script>
a.onclick=()=>solomon.reply("Option A"); b.onclick=()=>solomon.reply("Option B");
grow.onclick=()=>{box.style.height=box.style.height==="400px"?"200px":"400px"};
fetch("/__solomon/projects").then(()=>net.value="open",()=>net.value="blocked");
let isolated=false; try { parent.document.body } catch { isolated=true } document.body.dataset.isolated=isolated;
</script>`,
  "0a0a0a03": `<div style="height:3000px">Tall</div>`,
  "0a0a0a04": `<style>html,body{height:100%}body{padding:20px}</style>Full page`,
  "0a0a0a02": `<button id="leave" onclick="location.href='about:blank'">Leave</button>`,
};
const widgetRoute = /\/__solomon\/.*\/widgets\/[0-9a-f]{8}(?:\/0)?$/;
await page.route(widgetRoute, route => {
  const [, id, index] = route.request().url().match(/widgets\/([0-9a-f]{8})(\/0)?$/);
  if (index) return route.fulfill({ contentType: "text/html", body: pages[id] });
  return route.fulfill({ json: { id, type: "html", title: "Mockup", createdAt: "2026-12-22T10:00:00Z", valid: true, items: [{ name: "page.html", mime: "text/html", url: `/__solomon/projects/fixture/chats/c/widgets/${id}/0` }] } });
});

async function show(id) {
  await page.setViewportSize({ width: 1280, height: 900 });
  await load();
  await page.evaluate(() => Promise.all(["/src/theme/themes.css", "/src/typography.css"].map(path => import(path))));
  await page.evaluate(id => window.setTranscript([{ id: "a1", role: "assistant", content: "Pick one:\n\n```widget\n" + id + "\n```\n\nThen send." }]), id);
  await page.locator(".chat-widget iframe").waitFor();
  return page.frameLocator(".chat-widget iframe");
}
const frameHeight = () => page.locator(".chat-widget-page").evaluate(node => node.clientHeight);
const waitForHeight = async height => {
  await page.waitForFunction(value => Math.abs(document.querySelector(".chat-widget-page").clientHeight - value) <= 1, height);
  await page.evaluate(() => new Promise(resolve => {
    let top;
    let still = 0;
    const check = () => {
      const next = document.querySelector(".chat-widget-page").getBoundingClientRect().top;
      still = next === top ? still + 1 : 0;
      top = next;
      if (still >= 10) resolve();
      else requestAnimationFrame(check);
    };
    check();
  }));
};

test("an HTML widget runs isolated, follows its content height and fills the composer", async () => {
  const frame = await show("0a0a0a01");
  await frame.locator("#net", { hasText: "blocked" }).waitFor();
  assert.equal(await frame.locator("body").getAttribute("data-isolated"), "true");
  assert.equal(await frame.locator("body").evaluate(body => getComputedStyle(body).getPropertyValue("--color-accent")), "#3b8fd1");
  await page.waitForFunction(() => document.querySelector(".chat-widget-page").clientHeight < 300);
  const initial = await frameHeight();
  await frame.locator("#grow").click();
  await waitForHeight(initial + 200);
  await frame.locator("#grow").click();
  await waitForHeight(initial);
  assert.equal(await partial.count(), 0);

  const input = page.locator('textarea[aria-label="Message"]');
  await frame.locator("#a").click();
  await page.waitForFunction(() => document.querySelector('textarea[aria-label="Message"]').value === "Option A");
  await frame.locator("#b").click();
  await page.waitForFunction(() => document.querySelector('textarea[aria-label="Message"]').value === "Option B");
  await page.waitForFunction(() => document.activeElement?.getAttribute("aria-label") === "Message");
  assert.equal(await page.evaluate(() => window.lastSentMessage), undefined);
  await input.fill("");

  await frame.locator("#submit").click();
  await frame.locator("form[data-sent]").waitFor();
  await page.evaluate(() => { window.opened = []; window.runtime = { BrowserOpenURL: url => window.opened.push(url) }; });
  await frame.getByText("Doc").click();
  await page.waitForFunction(() => window.opened[0] === "https://example.com/doc");
  await frame.getByText("Top").click();
  assert.equal(await page.locator(".chat-widget iframe").count(), 1);
});

test("an HTML widget expands over the app without losing its state", async () => {
  const frame = await show("0a0a0a01");
  await frame.locator("body").evaluate(body => { body.dataset.kept = "yes"; });
  await page.getByRole("button", { name: "Expand widget" }).click();
  const box = await page.locator(".chat-widget").boundingBox();
  assert.deepEqual([box.x, box.y, box.width, box.height], [0, 0, page.viewportSize().width, page.viewportSize().height]);
  if (process.env.SOLOMON_WIDGET_SHOT) await page.screenshot({ path: `${process.env.SOLOMON_WIDGET_SHOT}/expanded.png` });
  await frame.locator("#a").focus();
  await page.keyboard.press("Escape");
  await page.getByRole("button", { name: "Expand widget" }).waitFor();
  assert.equal(await frame.locator("body").getAttribute("data-kept"), "yes");
  if (process.env.SOLOMON_WIDGET_SHOT) await page.screenshot({ path: `${process.env.SOLOMON_WIDGET_SHOT}/inline.png` });
});

test("an HTML widget that navigates away is closed", async () => {
  const frame = await show("0a0a0a02");
  await frame.locator("#leave").click();
  await page.getByText("tried to open another page").waitFor();
  assert.equal(await page.locator(".chat-widget iframe").count(), 0);
});

const partial = page.locator(".chat-widget-partial");
const scrollState = frame => frame.locator("html").evaluate(root => ({ overflow: root.scrollHeight - root.clientHeight, bar: innerWidth - root.clientWidth }));

test("a tall HTML widget shows all its content without a scrollbar and says it does not fit", async () => {
  const frame = await show("0a0a0a03");
  await waitForHeight(3000);
  await partial.waitFor();
  assert.deepEqual(await scrollState(frame), { overflow: 0, bar: 0 });
  await page.getByRole("button", { name: "Expand widget" }).click();
  await frame.locator("html[data-expanded]").waitFor();
  const expanded = await scrollState(frame);
  assert.ok(expanded.overflow > 0);
  assert.equal(expanded.bar, 0);
  await partial.waitFor();
  if (process.env.SOLOMON_WIDGET_SHOT) await page.screenshot({ path: `${process.env.SOLOMON_WIDGET_SHOT}/tall-expanded.png` });
  await page.mouse.move(600, 500);
  await page.mouse.wheel(0, 400);
  await frame.locator("html").evaluate(() => new Promise(resolve => { const check = () => scrollY > 0 ? resolve() : requestAnimationFrame(check); check(); }));
  await page.keyboard.press("Escape");
  await page.getByRole("button", { name: "Expand widget" }).waitFor();
  await waitForHeight(3000);
  assert.deepEqual(await scrollState(frame), { overflow: 0, bar: 0 });
});

test("an HTML widget sized from its viewport stops growing and hides its scrollbar", async () => {
  const frame = await show("0a0a0a04");
  await page.waitForTimeout(1500);
  const height = await frameHeight();
  assert.ok(height <= 900, String(height));
  await page.waitForTimeout(300);
  assert.equal(await frameHeight(), height);
  assert.equal((await scrollState(frame)).bar, 0);
});
