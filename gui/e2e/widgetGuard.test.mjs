import assert from "node:assert/strict";
import { test } from "node:test";
import { page, load } from "./composer/fixture.mjs";
import { escapes, tools } from "./composer/widgetEscapes.mjs";

await page.route(/\/widgets\/0d0d0d0\d(?:\/0)?$/, route => {
  const [, id, index] = route.request().url().match(/widgets\/([0-9a-f]{8})(\/0)?$/);
  if (index) return route.fulfill({ contentType: "text/html", body: id === "0d0d0d01" ? escapes : tools });
  return route.fulfill({ json: { id, type: "html", title: "Probe", intent: "Check the guard", createdAt: "2026-12-26T10:00:00Z", valid: true, items: [{ name: "page.html", mime: "text/html", url: `/__solomon/projects/fixture/chats/c/widgets/${id}/0` }] } });
});

async function show(id) {
  await load();
  await page.evaluate(id => {
    window.probes = [];
    window.addEventListener("message", event => { if (event.data?.probe) window.probes.push(event.data); });
    const fence = String.fromCharCode(96).repeat(3);
    window.setTranscript([{ id: "a1", role: "assistant", content: "Probe:\n\n" + fence + "widget\n" + id + "\n" + fence }]);
  }, id);
}

test("no frame of a widget gets WebRTC or connection hints", async () => {
  await show("0d0d0d01");
  await page.waitForFunction(() => ["self", "links", "property", "attribute"].every(name => window.probes.some(probe => probe.probe === name)));
  await page.evaluate(() => new Promise(resolve => setTimeout(resolve, 1500)));
  const probes = await page.evaluate(() => window.probes);
  assert.deepEqual(probes.filter(probe => probe.rtc?.includes("function")), []);
  assert.equal(probes.find(probe => probe.probe === "links").count, 0);
});

test("ordinary scripts keep working inside the guard", async () => {
  await show("0d0d0d02");
  const frame = page.frameLocator(".chat-widget iframe");
  await frame.locator("#go").click();
  await frame.locator("#out", { hasText: "2" }).waitFor();
  await frame.getByText("bold").click();
  await frame.getByText("clicked").waitFor();
  await frame.getByText("written").waitFor();
  assert.equal(await frame.locator("body").getAttribute("data-added"), "yes");
  assert.equal(await frame.locator("linearGradient").count(), 1);
});
