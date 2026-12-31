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

const memory = (id, text, more = {}) => ({ id, kind: "decision", text, wing: "solomon", room: "database", roomId: "r1", project: "project", updated_at: "2026-12-30T10:00:00Z", ...more });

async function openPage(path = "/memory", width = 1100) {
  const page = await browser.newPage({ viewport: { width, height: 1000 } });
  page.setDefaultTimeout(10000);
  const project = { id: "project", name: "Workspace", path: "/workspace", chatCount: 1, chats: [{ id: "chat", title: "Storage chat", lastMessageAt: "2026-12-30T00:00:00Z" }] };
  const state = {
    calls: [],
    advanced: { "memory.capture": true, "memory.chats_per_hour": 2 },
    status: { enabled: true, read: 40, remaining: 120, skipped: 7, failed: 0, saved: 85, waiting: "pace", next_at: "2026-12-31T10:30:00Z", chats_per_hour: 2, hours_left: 60 },
    memories: [memory("d1", "Solomon keeps chats in SQLite"), memory("d2", "Backups run every night")],
    waiting: [memory("d3", "Always answer in Italian", { kind: "rule", pending: true, room: "style", roomId: "r2" })],
  };
  await page.route("**/__solomon/**", route => {
    const request = route.request();
    const { pathname, searchParams } = new URL(request.url());
    const method = request.method();
    const body = request.postDataJSON();
    if (pathname === "/__solomon/projects") return route.fulfill({ json: { projects: [project] } });
    if (pathname === "/__solomon/projects/project/chats/chat") return route.fulfill({ json: { id: "chat", title: "Storage chat", messages: [{ id: "message", role: "user", content: "Where do we keep the chats" }] } });
    if (pathname === "/__solomon/gui-settings") {
      if (method === "PATCH") { state.calls.push(body); Object.assign(state.advanced, body.advanced); }
      return route.fulfill({ json: { chat: { autoCloseToolCalls: false, startToolCallsCollapsed: false }, advanced: state.advanced } });
    }
    if (!pathname.startsWith("/__solomon/memories")) return route.fulfill({ json: { projects: [], providers: [], agents: [] } });
    if (method !== "GET") state.calls.push([method, pathname.replace("/__solomon/memories", ""), body]);
    const [id, action] = pathname.split("/").slice(3);
    if (id === "progress") {
      if (method === "POST") state.status = { ...state.status, urgent: body.read_now };
      return route.fulfill({ json: state.status });
    }
    if (!id) {
      const query = searchParams.get("query");
      const found = state.memories.filter(entry => entry.text.toLowerCase().includes(query));
      if (query) return route.fulfill({ json: { memories: found.map(entry => ({ ...entry, why: `matches ${query}` })) } });
      return route.fulfill({ json: { rooms: [{ id: "r1", wing: "solomon", name: "database", memories: state.memories.length }, { id: "r2", wing: "solomon", name: "style", memories: 1 }], waiting: state.waiting, latest: state.memories } });
    }
    if (id === "r1") return route.fulfill({ json: { room: { id: "r1", wing: "solomon", name: "database", memories: state.memories.length }, memories: state.memories } });
    if (action === "approve") { state.waiting = []; return route.fulfill({ json: {} }); }
    const entry = state.memories.find(candidate => candidate.id === id);
    if (!entry) return route.fulfill({ status: 400, json: { error: `${id} does not exist` } });
    if (method === "DELETE") { state.memories = state.memories.filter(candidate => candidate !== entry); return route.fulfill({ json: { ok: true } }); }
    if (method === "PATCH") Object.assign(entry, body, { updated_at: "2026-12-31T10:00:00Z" });
    if (action === "restore") Object.assign(entry, { text: "Solomon keeps chats in files", updated_at: "2026-12-31T11:00:00Z" });
    if (method !== "GET") return route.fulfill({ json: entry });
    return route.fulfill({ json: { memory: entry, sources: [{ project: "project", chat: "chat", title: "Storage chat" }],
      neighbors: [{ id: "d2", link: "l1", outgoing: true, why: "is saved by", text: "Backups run every night" }],
      versions: [{ position: 0, kind: "fact", text: "Solomon keeps chats in files", wing: "solomon", room: "database", replaced_at: "2026-12-29T10:00:00Z" }] } });
  });
  await page.goto(url + path);
  await page.getByRole("region", { name: "Memory", exact: true }).waitFor();
  if (process.env.SOLOMON_TEST_SHOTS) page.shot = name => page.screenshot({ path: `${process.env.SOLOMON_TEST_SHOTS}/${name}.png` });
  else page.shot = async () => {};
  return { page, state };
}

const button = (scope, name) => scope.getByRole("button", { name, exact: true });

test("the side panel opens Memory and closes it again", async () => {
  const { page } = await openPage("/memory", 1920);
  try {
    await button(page, "Expand side panel").click();
    const entry = button(page, "Memory");
    assert.equal(await entry.getAttribute("aria-pressed"), "true");
    await entry.click();
    await page.waitForURL(url + "/");
    await entry.click();
    await page.getByRole("region", { name: "Memory", exact: true }).waitFor();
    await button(page, "Active agents").click();
    await page.getByRole("region", { name: "Active agents", exact: true }).waitFor();
    assert.equal(await page.getByRole("region", { name: "Memory", exact: true }).count(), 0);
  } finally { await page.close(); }
});

test("rooms, memories, links and source chats can be browsed", async () => {
  const { page } = await openPage();
  try {
    await page.getByText("Always answer in Italian").waitFor();
    await page.shot("overview");
    await page.getByRole("navigation", { name: "Wings and rooms" }).getByRole("button", { name: /^database/ }).click();
    await page.waitForURL(url + "/memory?open=r1");
    await page.locator(".memory-row").filter({ hasText: "Solomon keeps chats in SQLite" }).click();
    const details = page.getByRole("article", { name: "Memory details" });
    await details.getByText("Workspace", { exact: true }).waitFor();
    await page.shot("details");
    await details.locator(".memory-row").filter({ hasText: "Backups run every night" }).click();
    await page.waitForURL(url + "/memory?open=d2");
    await page.goBack();
    await details.getByRole("heading", { name: "Solomon keeps chats in SQLite" }).waitFor();
    await page.reload();
    await details.getByRole("heading", { name: "Solomon keeps chats in SQLite" }).waitFor();
    await page.getByRole("searchbox", { name: "Search memories" }).fill("backups");
    await page.getByRole("region", { name: "Search results" }).getByText("matches backups").waitFor();
    await page.getByRole("searchbox", { name: "Search memories" }).fill("");
    await button(details, "Storage chat").click();
    await page.getByText("Where do we keep the chats", { exact: true }).waitFor();
  } finally { await page.close(); }
});

test("the search by meaning shows its state", async () => {
  const { page, state } = await openPage();
  try {
    const progress = page.getByRole("region", { name: "Reading progress" });
    await progress.waitFor();
    await progress.getByText(/Search by meaning is off.*310 MB/).waitFor();
    await progress.getByRole("combobox", { name: "Reading model" }).waitFor();
    for (const [meaning, text] of [
      [{ state: "downloading", percent: 45 }, "Search by meaning: downloading the model, 45%"],
      [{ state: "indexing", missing: 12 }, "Search by meaning: 12 memories to index"],
      [{ state: "ready" }, "Search by meaning is on"],
      [{ state: "failed", problem: "no space left" }, "Search by meaning is not available: no space left"],
    ]) {
      state.status = { ...state.status, search_by_meaning: meaning };
      await page.reload();
      await progress.getByText(text, { exact: true }).waitFor();
    }
    await page.goto(url + "/settings");
    await page.getByRole("navigation", { name: "Settings sections" }).getByRole("button", { name: "Chat" }).click();
    await page.getByRole("switch", { name: "Search memories by meaning", checked: false }).click();
    await page.getByRole("switch", { name: "Search memories by meaning", checked: true }).waitFor();
    assert.deepEqual(state.calls, [{ advanced: { "memory.search_by_meaning": true } }]);
  } finally { await page.close(); }
});

test("memories can be approved, edited, restored and deleted", async () => {
  const { page, state } = await openPage();
  try {
    await button(page, "Approve").click();
    await page.getByRole("region", { name: "Rules to approve" }).waitFor({ state: "detached" });
    assert.deepEqual(state.calls.shift(), ["POST", "/d3/approve", { text: "Always answer in Italian" }]);
    await page.locator(".memory-row").filter({ hasText: "Solomon keeps chats in SQLite" }).click();
    await button(page, "Edit").click();
    await page.getByRole("textbox", { name: "Text", exact: true }).fill("Solomon keeps everything in SQLite");
    await page.shot("edit");
    await button(page, "Save").click();
    await page.getByRole("heading", { name: "Solomon keeps everything in SQLite" }).waitFor();
    assert.deepEqual(state.calls.shift(), ["PATCH", "/d1", { kind: "decision", text: "Solomon keeps everything in SQLite", keywords: "", wing: "solomon", room: "database", everywhere: false }]);
    await button(page, "Restore").click();
    await page.getByRole("heading", { name: "Solomon keeps chats in files" }).waitFor();
    assert.deepEqual(state.calls.shift(), ["POST", "/d1/restore", { position: 0 }]);
    await button(page, "Delete").click();
    await button(page, "Cancel").click();
    assert.deepEqual(state.calls, []);
    await button(page, "Delete").click();
    await button(page, "Confirm").click();
    await page.waitForURL(url + "/memory?open=r1");
    await page.locator(".memory-main .memory-row").filter({ hasText: "Backups run every night" }).waitFor();
    assert.equal(await page.locator(".memory-main .memory-row").count(), 1);
    assert.deepEqual(state.calls.shift(), ["DELETE", "/d1", null]);
  } finally { await page.close(); }
});

test("the reading pace can be followed and changed", async () => {
  const { page, state } = await openPage();
  try {
    const progress = page.getByRole("region", { name: "Reading progress" });
    await progress.getByText("40 of 160 chats read").waitFor();
    await progress.getByText(/Next chat at .* about 60 hours left · 7 too short/).waitFor();
    await progress.getByRole("combobox", { name: "Chats per hour" }).click();
    await page.getByRole("option", { name: "10", exact: true }).click();
    await page.waitForFunction(() => document.querySelector(".memory-pace [role=combobox]")?.textContent?.includes("10"));
    await button(progress, "Read 10 now").click();
    await button(progress, "Stop reading now (10 left)").waitFor();
    await button(progress, "Pause").click();
    await button(progress, "Resume").waitFor();
    await progress.getByText(/^Paused/).waitFor();
    assert.deepEqual(state.calls, [{ advanced: { "memory.chats_per_hour": 10 } }, ["POST", "/progress", { read_now: 10 }], { advanced: { "memory.capture": false } }]);
  } finally { await page.close(); }
});

test("a missing memory shows the reason and a phone screen does not overflow", async () => {
  const { page } = await openPage("/memory?open=d9", 380);
  try {
    await page.getByRole("alert").filter({ hasText: "d9 does not exist" }).waitFor();
    await button(page, "All memories").click();
    await page.getByText("Always answer in Italian").waitFor();
    assert.equal(await page.getByRole("alert").count(), 0);
    await page.shot("phone");
    assert.equal(await page.locator(".memory-screen").evaluate(element => element.scrollWidth <= element.clientWidth), true);
  } finally { await page.close(); }
});
