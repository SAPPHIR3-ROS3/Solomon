import assert from "node:assert/strict";
import { test } from "node:test";
import { page, load } from "./composer/fixture.mjs";

const html = `<output id="out"></output><script>
const show = text => { const line = document.createElement("p"); line.textContent = text; out.append(line); };
(async () => {
  const response = await solomon.fetch("https://api.example.com/builds?page=1");
  show("status " + response.status + " " + (await response.json()).state);
  for (const attempt of [1, 2]) await solomon.fetch("https://api.example.com/private/" + attempt).catch(error => show("refused " + attempt + " " + error.message));
})();
</script>`;
const asked = [];
await page.route(/\/widgets\/0e0e0e01(?:\/0|\/fetch)?$/, route => {
  const url = route.request().url();
  if (url.endsWith("/0")) return route.fulfill({ contentType: "text/html", body: html });
  if (url.endsWith("/fetch")) {
    const address = route.request().postDataJSON().url;
    asked.push(address);
    if (address.includes("/private/")) return route.fulfill({ json: { error: "web request denied", denied: "https://api.example.com/private/*" } });
    return route.fulfill({ json: { status: 200, type: "application/json", body: Buffer.from('{"state":"città ok"}').toString("base64") } });
  }
  return route.fulfill({ json: { id: "0e0e0e01", type: "html", title: "Builds", intent: "Follow the builds", network: [{ url: "https://api.example.com/builds", intent: "Read the build state" }], createdAt: "2026-12-26T10:00:00Z", valid: true, items: [{ name: "page.html", mime: "text/html", url: "/__solomon/projects/fixture/chats/c/widgets/0e0e0e01/0" }] } });
});

test("a widget reads live data through the daemon and is not asked again after a denial", async () => {
  await load();
  await page.evaluate(() => {
    const fence = String.fromCharCode(96).repeat(3);
    window.setTranscript([{ id: "a1", role: "assistant", content: "Live:\n\n" + fence + "widget\n0e0e0e01\n" + fence }]);
  });
  const frame = page.frameLocator(".chat-widget iframe");
  await frame.getByText("status 200 città ok").waitFor();
  await frame.getByText("refused 1 web request denied").waitFor();
  await frame.getByText("refused 2 The user denied this address").waitFor();
  assert.deepEqual(asked, ["https://api.example.com/builds?page=1", "https://api.example.com/private/1"]);
  assert.equal(await page.getByText("Live data").getAttribute("title"), "https://api.example.com/builds: Read the build state");
  assert.equal(await page.locator(".chat-widget-header b").getAttribute("title"), "Follow the builds");
});
