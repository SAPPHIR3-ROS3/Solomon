import assert from "node:assert/strict";
import { test } from "node:test";
import { fileURLToPath } from "node:url";
import { createServer } from "../tests/support/vite.mjs";
import react from "@vitejs/plugin-react";
import { chromium } from "playwright-core";

const fixture = `import React from 'react';
import { createRoot } from 'react-dom/client';
import { NotificationToasts } from '/src/notifications/Notifications.tsx';
import { watchNotifications } from '/src/notifications/store.ts';
import '/src/styles.css';
import '/src/theme/themes.css';
createRoot(document.getElementById('root')).render(React.createElement(NotificationToasts));
watchNotifications();
`;
const fixturePlugin = {
  name: "problem-dialog-fixture",
  resolveId: (id) => id === "/problem-dialog-fixture.js" ? id : null,
  load: (id) => id === "/problem-dialog-fixture.js" ? fixture : null,
};

test("an unrepaired problem offers to send a report or cancel", async () => {
  const server = await createServer({ root: fileURLToPath(new URL("..", import.meta.url)), configFile: false, plugins: [react(), fixturePlugin], server: { host: "127.0.0.1", port: 0 } });
  await server.listen();
  const browser = await chromium.launch({ executablePath: "/usr/bin/chromium", headless: true, args: ["--no-sandbox"] });
  try {
    const page = await browser.newPage();
    page.setDefaultTimeout(5000);
    const errors = [];
    page.on("pageerror", (error) => errors.push(error.message));
    const reports = [];
    const direct = [];
    let reportStatus = 200;
    let saved = false;
    let directWorks = true;
    const problem = (id, message) => ({ id, createdAt: new Date().toISOString(), level: "error", message, action: "report" });
    let notifications = [problem("old", "Historical problem")];
    await page.route("**/__solomon/**", async (route) => {
      if (route.request().url().endsWith("/report")) {
        reports.push(route.request().postDataJSON());
        await route.fulfill({ status: reportStatus, json: reportStatus === 200 ? { ok: true, saved } : { error: "Report failed at /home/someone/secret/file" } });
        return;
      }
      await route.fulfill({ json: { entries: notifications, weekCount: notifications.length, next: "" } });
    });
    await page.route("https://solomon-reports.sapphir3ros3.workers.dev/**", async (route) => {
      if (!directWorks) return route.abort();
      if (route.request().method() === "POST") direct.push(route.request().postDataJSON());
      await route.fulfill({ status: 201, headers: { "access-control-allow-origin": "*", "access-control-allow-headers": "content-type" }, json: { id: "x" } });
    });
    await page.route("**/problem-fixture", (route) => route.fulfill({ contentType: "text/html", body: `<html><body><div id="root"></div><script type="module">
      import RefreshRuntime from '/@react-refresh';
      RefreshRuntime.injectIntoGlobalHook(window);
      window.$RefreshReg$ = () => {};
      window.$RefreshSig$ = () => (type) => type;
      window.__vite_plugin_react_preamble_installed__ = true;
    </script><script type="module" src="/problem-dialog-fixture.js"></script></body></html>` }));
    const loaded = page.waitForResponse((response) => response.url().endsWith("/notifications"));
    await page.goto(server.resolvedUrls.local[0] + "problem-fixture");
    await loaded;
    const dialog = page.getByRole("alertdialog", { name: "Something went wrong" });
    assert.equal(await dialog.count(), 0);

    notifications = [problem("second", "Second problem"), problem("first", "chatgpt.com cannot be found."), ...notifications];
    await dialog.getByText("chatgpt.com cannot be found.", { exact: true }).waitFor();
    assert.equal(await dialog.count(), 1);
    assert.deepEqual(await dialog.getByRole("button").allTextContents(), ["Cancel", "Send report"]);
    if (process.env.SOLOMON_PROBLEM_SCREENSHOT) await page.screenshot({ path: process.env.SOLOMON_PROBLEM_SCREENSHOT });
    await dialog.getByRole("button", { name: "Cancel" }).click();
    await dialog.waitFor({ state: "detached" });
    assert.equal(reports.length, 0);

    notifications = [problem("third", "Third problem"), ...notifications];
    await dialog.getByText("Third problem", { exact: true }).waitFor();
    const sendFor = async (id, message, toast) => {
      if (!(await dialog.count())) {
        notifications = [problem(id, message), ...notifications];
        await dialog.getByText(message, { exact: true }).waitFor();
      }
      await dialog.getByRole("button", { name: "Send report" }).click();
      await dialog.waitFor({ state: "detached" });
      await page.locator(".notification-toast").getByText(toast, { exact: true }).waitFor();
      await page.locator(".notification-toast").filter({ hasText: toast }).getByRole("button", { name: "Dismiss notification" }).click();
    };
    const pending = () => page.evaluate(() => JSON.parse(localStorage.getItem("solomon:pending-reports") ?? "[]").length);
    const sentMessage = "Report sent.";
    const savedMessage = "Report saved. Solomon will send it by itself as soon as the connection works.";
    await sendFor("third", "Third problem", sentMessage);
    assert.equal(reports.length, 1);
    assert.equal(reports[0].note, "Automatic diagnosis: Third problem");

    saved = true;
    await sendFor("fourth", "Fourth problem", savedMessage);
    assert.equal(await pending(), 0);
    assert.equal(direct.length, 0);

    await page.evaluate(() => { Date.now = ((now) => () => now() + 60_000)(Date.now); });
    reportStatus = 502;
    await sendFor("fifth", "Fifth problem", sentMessage);
    assert.equal(direct.length, 1);
    assert.equal(direct[0].note, "Automatic diagnosis: Fifth problem");
    assert.match(direct[0].logs, /Solomon failed/);
    assert.doesNotMatch(direct[0].logs, /someone/);

    await page.evaluate(() => { Date.now = ((now) => () => now() + 60_000)(Date.now); });
    directWorks = false;
    await sendFor("sixth", "Sixth problem", savedMessage);
    const before = reports.length;
    reportStatus = 200;
    await page.waitForFunction(() => !localStorage.getItem("solomon:pending-reports"));
    assert.ok(reports.length > before);
    assert.equal(reports.at(-1).note, "Automatic diagnosis: Sixth problem");
    assert.deepEqual(errors, []);
  } finally { await browser.close(); await server.close(); }
}, { timeout: 40000 });
