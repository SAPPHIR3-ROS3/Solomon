import assert from "node:assert/strict";
import { after, test } from "node:test";
import { existsSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { preview } from "vite";
import { chromium } from "playwright-core";

const server = await preview({ root: fileURLToPath(new URL("..", import.meta.url)), configFile: false, preview: { host: "127.0.0.1", port: 0 } });
const executablePath = process.env.SOLOMON_TEST_BROWSER || ["/usr/bin/chromium", "/usr/bin/chromium-browser", "/usr/bin/google-chrome"].find(existsSync);
const browser = await chromium.launch({ executablePath, headless: true, args: ["--no-sandbox"] });
after(async () => { await browser.close(); await new Promise(resolve => server.httpServer.close(resolve)); });
const url = `http://127.0.0.1:${server.httpServer.address().port}`;

test("sidebar search finds an older chat and opens it", async () => {
  const page = await browser.newPage({ viewport: { width: 1920, height: 900 } });
  page.setDefaultTimeout(10000);
  const lastMessageAt = "2026-11-16T00:00:00Z";
  const recent = Array.from({ length: 30 }, (_, index) => ({ id: `recent-${index}`, title: `Recent ${index}`, lastMessageAt }));
  const older = { id: "older", title: "Archived discussion", lastMessageAt };
  const project = { id: "project", name: "Workspace", path: "/workspace", chatCount: 31 };
  await page.route("**/__solomon/**", route => {
    const request = new URL(route.request().url());
    if (request.pathname === "/__solomon/projects") {
      const chats = request.searchParams.get("chat_limit") === "31" ? [...recent, older] : recent;
      return route.fulfill({ json: { projects: [{ ...project, chats }] } });
    }
    return route.fulfill({ json: { id: older.id, title: older.title, messages: [{ id: "message", role: "user", content: "Older conversation content" }] } });
  });
  try {
    await page.goto(url);
    const expand = page.getByRole("button", { name: "Expand side panel", exact: true });
    if (await expand.isVisible()) await expand.click();
    await page.getByRole("button", { name: "Search", exact: true }).click();
    const search = page.getByRole("searchbox", { name: "Search threads" });
    await page.getByRole("dialog", { name: "Search threads" }).waitFor();
    await page.mouse.click(10, 100);
    await search.waitFor({ state: "hidden" });
    await page.getByRole("button", { name: "Search", exact: true }).click();
    await search.fill(" ARCHIVED ");
    await page.getByRole("button", { name: older.title, exact: true }).click();
    await page.getByText("Older conversation content", { exact: true }).waitFor();
    assert.equal(await search.count(), 0);
  } finally { await page.close(); }
});
