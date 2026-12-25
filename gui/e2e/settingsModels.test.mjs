import assert from "node:assert/strict";
import { existsSync } from "node:fs";
import { test } from "node:test";
import { fileURLToPath } from "node:url";
import { chromium } from "playwright-core";
import { createServer } from "../tests/support/vite.mjs";

const info = (...outputs) => ({ context: 0, input: ["text", "image"], output: 0, outputs });
const catalog = {
  current: { provider: "OpenRouter", model: "lab/chat" },
  image: { provider: "Cursor Sub", model: "cursor-image" },
  recent: [],
  providers: [
    { provider: "OpenRouter", complete: true, disabled: ["lab/clip-old"], models: ["lab/both", "lab/chat", "lab/clip", "lab/clip-old", "lab/paint", "lab/voice"],
      metadata: { "lab/both": info("text", "image"), "lab/chat": info("text"), "lab/clip": info("video"), "lab/clip-old": info("video"), "lab/paint": info("image"), "lab/voice": info("audio") } },
    { provider: "Cursor Sub", complete: true, disabled: [], models: ["composer", "cursor-image"], metadata: { "cursor-image": { ...info("image"), name: "Grok Imagine" } } },
  ],
};

test("settings split the models by output type and save each type's default", async (context) => {
  const executablePath = process.env.SOLOMON_TEST_BROWSER || ["/usr/bin/chromium", "/usr/bin/google-chrome"].find(existsSync);
  const server = await createServer({ root: fileURLToPath(new URL("..", import.meta.url)), configFile: false, esbuild: { jsx: "automatic" }, plugins: [{
    name: "settings-models-entry",
    configureServer(server) {
      server.middlewares.use("/settings-models.html", (_request, response) => {
        response.setHeader("Content-Type", "text/html");
        response.end('<!doctype html><div id="root"></div><script type="module" src="/settings-models-entry.js"></script>');
      });
    },
    resolveId(id) { if (id === "/settings-models-entry.js") return "\0settings-models-entry.js"; },
    load(id) {
      if (id === "\0settings-models-entry.js") return `
        import { Fragment, createElement } from "react";
        import { createRoot } from "react-dom/client";
        import "/src/theme/themes.css";
        import "/src/typography.css";
        import "/src/styles.css";
        import { ModelControl } from "/src/home/ModelControl.tsx";
        import { ModelsPage } from "/src/settings/ModelsPage.tsx";
        createRoot(document.getElementById("root")).render(createElement(Fragment, null, createElement(ModelsPage), createElement("div", { style: { padding: "420px 0 0 40px", width: "max-content" } }, createElement(ModelControl))));
      `;
    },
  }], server: { host: "127.0.0.1", port: 0, hmr: false } });
  context.after(() => server.close());
  await server.listen();
  const browser = await chromium.launch({ executablePath, headless: true, args: ["--no-sandbox"] });
  context.after(() => browser.close());
  const page = await browser.newPage({ viewport: { width: 1000, height: 1100 } });
  page.setDefaultTimeout(8000);
  const saved = [];
  await page.route("**/__solomon/**", route => {
    const request = route.request();
    const path = new URL(request.url()).pathname;
    if (request.method() === "PUT") {
      saved.push([path, request.postDataJSON()]);
      return route.fulfill({ json: request.postDataJSON() });
    }
    return route.fulfill({ json: path.endsWith("/provider-quotas") ? { providers: [] } : catalog });
  });
  await page.goto(`${server.resolvedUrls.local[0]}settings-models.html`);

  const types = page.getByRole("group", { name: "Model output types" });
  const type = name => types.getByRole("button", { name });
  const names = () => page.locator(".settings-model-row strong").allInnerTexts();
  const current = () => page.locator(".settings-model-row.is-current strong").allInnerTexts();
  await type("Text").waitFor();
  assert.deepEqual((await types.getByRole("button").allInnerTexts()).map(text => text.replace(/\s+/g, " ").trim()), ["Text 3", "Image 3", "Video 2", "Audio", "3D", "Decision"]);
  assert.deepEqual([await names(), await current()], [["lab/both", "lab/chat", "composer"], ["lab/chat"]]);

  await type("Image").click();
  assert.deepEqual([await names(), await current()], [["lab/both", "lab/paint", "Grok Imagine"], ["Grok Imagine"]]);
  if (process.env.SOLOMON_WIDGET_SHOT) await page.screenshot({ path: `${process.env.SOLOMON_WIDGET_SHOT}/settings.png` });
  await page.getByRole("button", { name: /^lab\/paint/ }).click();
  await page.waitForFunction(() => document.querySelector(".settings-model-row.is-current strong")?.textContent === "lab/paint");

  await type("Video").click();
  assert.deepEqual([await names(), await current()], [["lab/clip", "lab/clip-old"], []]);
  await page.getByRole("button", { name: /^lab\/clip Text/ }).click();
  await page.waitForFunction(() => document.querySelector(".settings-model-row.is-current strong")?.textContent === "lab/clip");
  assert.deepEqual(saved, [
    ["/__solomon/image-model", { provider: "OpenRouter", model: "lab/paint" }],
    ["/__solomon/video-model", { provider: "OpenRouter", model: "lab/clip" }],
  ]);

  await type("Audio").click({ force: true });
  await page.getByText("Audio models are not available yet. They will arrive in a future update.").waitFor();
  assert.deepEqual(await names(), ["lab/clip", "lab/clip-old"]);
  if (process.env.SOLOMON_WIDGET_SHOT) await page.screenshot({ path: `${process.env.SOLOMON_WIDGET_SHOT}/settings.png` });
  await page.getByLabel("Search models").fill("composer");
  assert.deepEqual(await names(), ["composer"]);
  assert.equal(await type("Video").isDisabled(), true);

  await page.getByRole("button", { name: "Select model" }).click();
  const picker = page.getByRole("dialog", { name: "Models configured in Solomon Home" });
  assert.deepEqual(await picker.locator(".welcome-type-rail button:not(:disabled):not([aria-disabled])").evaluateAll(nodes => nodes.map(node => node.title)), ["Text", "Image", "Video"]);
  const decision = picker.getByRole("button", { name: "Decision, coming soon" });
  assert.equal(await decision.getAttribute("title"), "Decision models are not available yet. They will arrive in a future update.");
  await decision.click({ force: true });
  assert.equal(await picker.getByRole("button", { name: "Text", exact: true }).getAttribute("aria-pressed"), "true");
  if (process.env.SOLOMON_WIDGET_SHOT) await page.screenshot({ path: `${process.env.SOLOMON_WIDGET_SHOT}/picker.png` });
  await picker.getByRole("button", { name: "Image", exact: true }).click();
  assert.equal(await picker.getByRole("button", { name: "Image", exact: true }).getAttribute("aria-pressed"), "true");
});
