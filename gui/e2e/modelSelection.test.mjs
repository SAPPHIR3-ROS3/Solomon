import assert from "node:assert/strict";
import { test } from "node:test";
import { page, load } from "./composer/fixture.mjs";

const levels = { A: "high", B: "low" };
let config = { model: "A" };
let gate = null;
let failSaves = false;

await page.route("**/__solomon/**", async (route) => {
  const request = route.request();
  const path = new URL(request.url()).pathname;
  const snapshot = { model: config.model, effort: levels[config.model] };
  if (request.method() === "PUT" && failSaves) return route.fulfill({ status: 500, json: { error: "failed" } });
  if (path.endsWith("/current-model")) {
    config = { model: request.postDataJSON().model };
    return route.fulfill({ json: { provider: "X", model: config.model, reasoningEffort: levels[config.model], fastMode: false } });
  }
  if (path.endsWith("/reasoning-effort")) {
    levels[config.model] = request.postDataJSON().reasoningEffort;
    return route.fulfill({ json: { reasoningEffort: levels[config.model] } });
  }
  if (path.endsWith("/models")) {
    await gate?.promise;
    return route.fulfill({ json: { current: { provider: "X", model: snapshot.model }, providers: [{ provider: "X", models: ["A", "B"], complete: true }], recent: [{ provider: "X", model: "A" }, { provider: "X", model: "B" }] } });
  }
  if (path.endsWith("/projects")) {
    await gate?.promise;
    return route.fulfill({ json: { projects: [], reasoningEffort: snapshot.effort, fastMode: false, userName: "" } });
  }
  return route.fallback();
});

const shown = (id) => page.evaluate((id) => {
  const composer = document.querySelector(id);
  return [composer.querySelector(".welcome-model-trigger > span:not(.welcome-model-provider-icon)").textContent, composer.querySelector(".welcome-reasoning-value-text").textContent];
}, id);

async function expectShown(id, expected) {
  await page.waitForFunction(([id, model, effort]) => {
    const composer = document.querySelector(id);
    return composer?.querySelector(".welcome-model-trigger > span:not(.welcome-model-provider-icon)")?.textContent === model
      && composer.querySelector(".welcome-reasoning-value-text")?.textContent === effort;
  }, [id, ...expected]).catch(async () => assert.deepEqual(await shown(id), expected));
}

async function start() {
  await load();
  await page.evaluate(() => window.showKeptAliveComposers());
  await expectShown("#active-composer", ["A", "High"]);
  await expectShown("#inactive-composer", ["A", "High"]);
}

async function pick(model) {
  await page.click("#active-composer .welcome-model-trigger");
  await page.locator("#active-composer .welcome-model-list button", { has: page.locator(`strong[title="${model}"]`) }).click();
}

function closeGate() {
  gate = {};
  gate.promise = new Promise((resolve) => { gate.open = () => { gate = null; resolve(); }; });
  return gate;
}

test("a selection made while the catalog loads reaches every composer", async () => {
  await start();
  const { open } = closeGate();
  await pick("B");
  await expectShown("#active-composer", ["B", "Low"]);
  await expectShown("#inactive-composer", ["B", "Low"]);
  open();
  await page.waitForLoadState("networkidle");
  await expectShown("#active-composer", ["B", "Low"]);
  await expectShown("#inactive-composer", ["B", "Low"]);

  await page.evaluate(() => window.hideComposer());
  await page.waitForFunction(() => !document.querySelector("textarea"));
  await page.evaluate(() => window.showKeptAliveComposers());
  await expectShown("#active-composer", ["B", "Low"]);
});

test("the last reasoning level wins and reaches every composer", async () => {
  await pick("A");
  await expectShown("#inactive-composer", ["A", "High"]);
  await page.click("#active-composer .welcome-reasoning-label");
  const slider = page.locator("#active-composer input[type=range]");
  await slider.press("ArrowLeft");
  await slider.press("ArrowLeft");
  await expectShown("#active-composer", ["A", "Low"]);
  await expectShown("#inactive-composer", ["A", "Low"]);
  assert.equal(levels.A, "low");
  await slider.press("Escape");
  await slider.waitFor({ state: "detached" });
});

test("a failed save returns to the saved model", async () => {
  failSaves = true;
  await pick("B");
  await expectShown("#active-composer", ["A", "Low"]);
  await expectShown("#inactive-composer", ["A", "Low"]);
  failSaves = false;
  assert.equal(config.model, "A");
});

test("reasoning changed outside the composer is reloaded", async () => {
  levels.A = "max";
  await page.evaluate(() => window.dispatchEvent(new CustomEvent("solomon:projects-changed")));
  await expectShown("#active-composer", ["A", "Max"]);
  await expectShown("#inactive-composer", ["A", "Max"]);
});

test("a model picked in a chat stays in that chat", async () => {
  const saved = [];
  levels.A = "high";
  config = { model: "A" };
  await page.route("**/chats/*/model", async (route) => {
    const choice = route.request().postDataJSON();
    saved.push([new URL(route.request().url()).pathname.split("/").at(-2), choice.model]);
    return route.fulfill({ json: { ...choice, reasoningEffort: levels[choice.model], fastMode: false } });
  });
  await load();
  await page.evaluate(() => window.showStoredChat("chat-one", { provider: "X", model: "A", reasoningEffort: "max", fastMode: false }));
  await expectShown("#chat-composer-fixture", ["A", "Max"]);
  await page.click("#chat-composer-fixture .welcome-model-trigger");
  await page.locator("#chat-composer-fixture .welcome-model-list button", { has: page.locator('strong[title="B"]') }).click();
  await expectShown("#chat-composer-fixture", ["B", "Low"]);
  assert.deepEqual(saved, [["chat-one", "B"]]);
  assert.equal(config.model, "A");

  await page.evaluate(() => window.showStoredChat("chat-two"));
  await expectShown("#chat-composer-fixture", ["A", "High"]);
  await page.evaluate(() => window.showStoredChat("chat-three", { provider: "X", model: "B", reasoningEffort: "medium", fastMode: false }));
  await expectShown("#chat-composer-fixture", ["B", "Medium"]);
});

test("a rejected chat model returns to the previous one", async () => {
  await page.route("**/chats/*/model", (route) => route.fulfill({ status: 500, json: { error: "failed" } }));
  await page.click("#chat-composer-fixture .welcome-model-trigger");
  await page.locator("#chat-composer-fixture .welcome-model-list button", { has: page.locator('strong[title="A"]') }).click();
  await expectShown("#chat-composer-fixture", ["B", "Medium"]);
});
