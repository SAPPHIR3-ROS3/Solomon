import assert from "node:assert/strict";
import { after, test } from "node:test";
import { fileURLToPath } from "node:url";
import { createServer } from "./support/vite.mjs";

const root = fileURLToPath(new URL("..", import.meta.url));
const server = await createServer({ root, server: { middlewareMode: true, hmr: false } });
after(() => server.close());
const { modelLabel } = await server.ssrLoadModule("/src/projects/modelLabels.ts");
const { fetchModelCatalog, saveMediaModel } = await server.ssrLoadModule("/src/projects/models.ts");

test("a name from the catalog replaces the model id", () => {
  assert.equal(modelLabel("auto", "GPT Image 2"), "GPT Image 2");
  assert.equal(modelLabel("auto"), "auto");
});

test("the catalog keeps the model name and id apart", async (context) => {
  const originalWindow = globalThis.window;
  globalThis.window = { dispatchEvent() {}, localStorage: { getItem: () => null, setItem() {} }, location: { hostname: "localhost", protocol: "http:" } };
  context.after(() => { globalThis.window = originalWindow; });
  context.mock.method(globalThis, "fetch", async () => Response.json({
    current: { model: "gpt-5.5", provider: "ChatGPT Sub" },
    providers: [{ provider: "ChatGPT Sub", models: ["gpt-5.5", "auto"], metadata: { auto: { context: 0, input: ["text", "image"], output: 0, outputs: ["image"], name: "GPT Image 2" } } }],
    recent: [],
  }));
  const [provider] = (await fetchModelCatalog(true)).providers;
  assert.deepEqual(provider.models, ["gpt-5.5", "auto"]);
  assert.equal(modelLabel("auto", provider.metadata.auto.name), "GPT Image 2");
});

test("the default video model is read from the catalog and saved on its own route", async (context) => {
  const originalWindow = globalThis.window;
  globalThis.window = { dispatchEvent() {}, localStorage: { getItem: () => null, setItem() {} }, location: { hostname: "localhost", protocol: "http:" } };
  context.after(() => { globalThis.window = originalWindow; });
  const requests = [];
  context.mock.method(globalThis, "fetch", async (url, init) => {
    requests.push([String(url), init?.method]);
    if (init?.method === "PUT") return Response.json({ provider: "OpenRouter", model: "google/veo-3.1" });
    return Response.json({ current: { model: "gpt-5.5", provider: "ChatGPT Sub" }, video: { provider: "OpenRouter", model: "google/veo-3.1" }, providers: [], recent: [] });
  });
  const catalog = await fetchModelCatalog(true);
  assert.equal(catalog.video.model, "google/veo-3.1");
  assert.equal(catalog.image, undefined);
  await saveMediaModel("video", "OpenRouter", "google/veo-3.1");
  assert.ok(requests.some(([url, method]) => method === "PUT" && url.endsWith("/__solomon/video-model")));
});
