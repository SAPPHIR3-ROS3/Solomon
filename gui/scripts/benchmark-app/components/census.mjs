import { mkdir, readFile, writeFile } from "node:fs/promises";
import { join } from "node:path";
import { chromium } from "playwright-core";
import { buildProfiled } from "./build.mjs";
import { serveBuild } from "./server.mjs";
import { steps } from "./steps.mjs";

const args = process.argv.slice(2);
const option = (key, fallback) => args.includes(key) ? args[args.indexOf(key) + 1] : fallback;
const out = option("--out");
const daemon = option("--daemon");
if (!out || !daemon) throw new Error("Pass --out <directory> and --daemon <url> of a disposable daemon");
const gui = option("--gui", process.cwd());
const repeats = Number(option("--repeats", "3"));
const chats = option("--chats", "").split("|").filter(Boolean).map(title => ({ title: title.replace(/^\*/, ""), files: title.startsWith("*") }));
const only = option("--only") && new RegExp(option("--only"));
const dist = join(out, "dist");
await mkdir(join(out, "shots"), { recursive: true });
if (!args.includes("--no-build")) await buildProfiled(gui, dist);

const probe = await readFile(new URL("probe.js", import.meta.url), "utf8");
const server = await serveBuild(dist, daemon);
const browser = await chromium.launch({ executablePath: process.env.SOLOMON_TEST_BROWSER || "/usr/bin/chromium", headless: true, args: ["--no-sandbox"] });
const median = values => [...values].sort((a, b) => a - b)[Math.floor(values.length / 2)];
const metricKeys = ["ScriptDuration", "LayoutDuration", "RecalcStyleDuration", "TaskDuration"];
const errors = new Set();
const runs = [];

async function run(index) {
  const context = await browser.newContext({ viewport: { width: 1440, height: 900 }, reducedMotion: "reduce" });
  const page = await context.newPage();
  page.setDefaultTimeout(8000);
  page.on("pageerror", error => errors.add(error.message));
  await page.route(/__solomon\/(update|helper)/, route => route.fulfill({ status: 503, json: { error: "disabled" } }));
  const cdp = await context.newCDPSession(page);
  await cdp.send("Performance.enable");
  await page.addInitScript(probe);
  const metrics = async () => Object.fromEntries((await cdp.send("Performance.getMetrics")).metrics.map(({ name, value }) => [name, value]));
  const settle = () => page.evaluate(() => new Promise(resolve => {
    let last = performance.now();
    const observer = new MutationObserver(() => { last = performance.now(); });
    observer.observe(document, { childList: true, subtree: true });
    const started = last;
    const check = () => performance.now() - last > 350 || performance.now() - started > 4000 ? (observer.disconnect(), resolve()) : setTimeout(check, 50);
    check();
  }));
  const results = {};
  const measure = async (step) => {
    if (step.before) { await step.before(page); await settle(); }
    await page.evaluate(() => window.__components?.reset());
    const start = await metrics();
    try { await step.act(page); } catch (error) {
      if (!step.optional) throw new Error(`${step.name}: ${error.message}`);
    }
    await settle();
    const end = await metrics();
    const read = await page.evaluate(() => window.__components.read());
    results[step.name] = { ...read, ...Object.fromEntries(metricKeys.map(key => [key, ((end[key] ?? 0) - (start[key] ?? 0)) * 1000])) };
    if (!index) {
      await page.screenshot({ path: join(out, "shots", `${step.name.replace(/[^\w-]+/g, "_")}.png`), animations: "disabled", caret: "hide" });
      results[step.name].text = await page.evaluate(() => document.body.innerText);
    }
    if (step.after) { await step.after(page); await settle(); }
  };
  await measure({ name: "home", act: async () => { await page.goto(server.url); await page.locator(".app-shell").waitFor(); } });
  for (const step of steps(chats, option("--files", "").split("|").filter(Boolean))) if (!only || only.test(step.name)) await measure(step);
  await context.close();
  return results;
}

try {
  for (let index = 0; index < repeats; index++) runs.push(await run(index));
} finally {
  await browser.close();
  server.close();
}
const summary = {};
for (const step of Object.keys(runs[0])) {
  const samples = runs.map(value => value[step]);
  const names = new Set(samples.flatMap(sample => Object.keys(sample.components)));
  const last = samples.at(-1);
  summary[step] = {
    ...Object.fromEntries(metricKeys.map(key => [key, median(samples.map(sample => sample[key]))])),
    elements: last.elements, commits: last.commits, text: runs[0][step].text,
    components: Object.fromEntries([...names].map(name => [name, {
      renders: median(samples.map(sample => sample.components[name]?.renders ?? 0)),
      self: median(samples.map(sample => sample.components[name]?.self ?? 0)),
      nodes: last.components[name]?.nodes ?? 0,
    }])),
  };
}
await writeFile(join(out, "census.json"), JSON.stringify(summary));
for (const [name, step] of Object.entries(summary)) {
  const top = Object.entries(step.components).sort((a, b) => b[1].self - a[1].self).slice(0, 4).map(([key, value]) => `${key} ${value.self.toFixed(1)}/${value.renders}`);
  console.log(`${name.padEnd(34)} task ${step.TaskDuration.toFixed(0).padStart(5)} script ${step.ScriptDuration.toFixed(0).padStart(5)} style ${step.RecalcStyleDuration.toFixed(0).padStart(4)} layout ${step.LayoutDuration.toFixed(0).padStart(4)} nodes ${String(step.elements).padStart(6)} commits ${String(step.commits).padStart(3)} | ${top.join(", ")}`);
}
if (errors.size) console.log("page errors:", [...errors]);
