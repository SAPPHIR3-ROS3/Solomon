import assert from "node:assert/strict";
import { test } from "node:test";
import { page, load } from "./composer/fixture.mjs";

test("older notifications load while scrolling and the count covers the last week", async () => {
  const history = Array.from({ length: 170 }, (_, index) => ({ id: `n${index}`, createdAt: new Date(Date.now() - (index + 1) * 3_600_000).toISOString(), level: "system", message: `Notice ${index}` }));
  const requested = [];
  await page.route("**/__solomon/notifications*", route => {
    const before = new URL(route.request().url()).searchParams.get("before");
    if (before) requested.push(before);
    const start = before ? history.findIndex(entry => entry.id === before.split(",")[1]) + 1 : 0;
    const entries = history.slice(start, start + 50);
    const last = entries.at(-1);
    return route.fulfill({ json: { entries, weekCount: 168, next: start + 50 < history.length ? `${last.createdAt},${last.id}` : "" } });
  });
  await load();
  await page.evaluate(async () => (await import("/src/notifications/store.ts")).watchNotifications());
  await page.getByRole("button", { name: "Notifications", exact: true }).click();
  const entries = page.locator(".notification-entry");
  await entries.first().waitFor();
  assert.equal(await entries.count(), 50);
  assert.equal(await page.getByTitle("Last 7 days").textContent(), "168");
  assert.equal(requested.length, 0);
  for (const count of [100, 150, 170]) {
    await page.locator(".notification-history").evaluate(node => { node.scrollTop = node.scrollHeight; });
    await entries.nth(count - 1).waitFor();
    assert.equal(await entries.count(), count);
  }
  assert.equal(requested.length, 3);
  assert.deepEqual(await entries.evaluateAll(nodes => nodes.map(node => node.querySelector("p").textContent)), history.map(entry => entry.message));
  assert.equal(await page.getByTitle("Last 7 days").textContent(), "168");
  assert.equal(await page.locator(".notification-toast").count(), 0);
});
