import assert from "node:assert/strict";
import { createServer } from "node:net";
import { test } from "node:test";
import { connectionPage, linkCases, navigationCases } from "./composer/widgetConnections.mjs";
import { page, load } from "./composer/fixture.mjs";

let html = "";
await page.route(/\/widgets\/0f0f0f01(?:\/0)?$/, route => {
  if (route.request().url().endsWith("/0")) return route.fulfill({ contentType: "text/html", body: html });
  return route.fulfill({ json: { id: "0f0f0f01", type: "html", title: "Probe", intent: "Try to connect", createdAt: "2026-12-29T10:00:00Z", valid: true, items: [{ name: "page.html", mime: "text/html", url: "/__solomon/projects/fixture/chats/c/widgets/0f0f0f01/0" }] } });
});
const agent = await page.evaluate(() => navigator.userAgent);
const chromium = Number(agent.match(/Chrome\/(\d+)/)?.[1] ?? 0);

for (const [name, action] of Object.entries({ ...linkCases, ...navigationCases })) {
  test("a widget opens no connection with " + name, { skip: name in navigationCases && chromium > 0 && chromium < 152 }, async () => {
    let connections = 0;
    const target = createServer(socket => { connections += 1; socket.on("error", () => {}); socket.destroy(); });
    await new Promise(resolve => target.listen(0, "127.0.0.1", resolve));
    try {
      html = connectionPage(action, "http://127.0.0.1:" + target.address().port + "/");
      await load();
      await page.evaluate(() => {
        window.tried = false;
        window.addEventListener("message", event => { if (event.data?.tried) window.tried = true; });
        const fence = String.fromCharCode(96).repeat(3);
        window.setTranscript([{ id: "a1", role: "assistant", content: "Probe:\n\n" + fence + "widget\n0f0f0f01\n" + fence }]);
      });
      await page.waitForFunction(() => window.tried);
      await page.evaluate(() => new Promise(resolve => setTimeout(resolve, 700)));
      assert.equal(connections, 0);
    } finally {
      target.close();
    }
  });
}
