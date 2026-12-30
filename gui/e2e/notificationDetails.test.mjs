import assert from "node:assert/strict";
import { test } from "node:test";
import { page, load } from "./composer/fixture.mjs";

test("notification details are visible without opening them", async () => {
  const createdAt = new Date(Date.now() - 60000).toISOString();
  await page.route("**/__solomon/notifications*", route => route.fulfill({ json: { weekCount: 1, next: "", entries: [
    { id: "n1", createdAt, level: "error", message: "provider cannot be used | err: OpenRouter: missing API key: none is saved for this provider; add it with /connect, provider: OpenRouter" },
  ] } }));
  await load();
  await page.evaluate(async () => (await import("/src/notifications/store.ts")).watchNotifications());
  await page.getByRole("button", { name: "Notifications", exact: true }).click();
  const details = page.locator(".notification-entry .notification-details");
  await details.waitFor();
  assert.match(await details.textContent(), /OpenRouter: missing API key: none is saved/);
  assert.equal(await page.locator(".notification-entry summary").count(), 0);
  if (process.env.SHOT) await page.screenshot({ path: process.env.SHOT });
});
