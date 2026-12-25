import { spawn } from "node:child_process";
import { existsSync } from "node:fs";
import { readFile, writeFile } from "node:fs/promises";
import { join } from "node:path";
import { chromium } from "playwright-core";
import { startProxy } from "./proxy.mjs";

const args = process.argv.slice(2);
const option = (key, fallback) => args.includes(key) ? args[args.indexOf(key) + 1] : fallback;
const home = option("--home");
if (!home) throw new Error("Pass --home <SOLOMON_HOME> of a disposable daemon, never the live one");
const repeats = Number(option("--repeats", "5"));
const engine = option("--engine", "chromium");
const desktop = option("--desktop", "solomon-desktop");
const chats = option("--chats", "").split("|").filter(Boolean);
const bootOnly = args.includes("--boot-only") || !chats.length;
const statePath = join(home, "run", "server", "state.json");
const state = JSON.parse(await readFile(statePath, "utf8"));
const proxy = await startProxy(state.url);
const params = { bootOnly, chats, hover: Number(option("--hover", "0")), settle: Number(option("--settle", "250")) };

async function chromiumRunner() {
  const executablePath = process.env.SOLOMON_TEST_BROWSER || ["/usr/bin/chromium", "/usr/bin/google-chrome"].find(existsSync);
  const browser = await chromium.launch({ executablePath, headless: true, args: ["--no-sandbox"] });
  const context = await browser.newContext({ viewport: { width: 1280, height: 840 } });
  return {
    async run() {
      const page = await context.newPage();
      const result = proxy.expect(params);
      await page.goto(proxy.url, { waitUntil: "commit" });
      try { return await result; } finally { await page.close(); }
    },
    close: () => browser.close(),
  };
}

async function desktopRunner() {
  await writeFile(statePath, JSON.stringify({ ...state, url: proxy.url }));
  return {
    async run() {
      const result = proxy.expect(params);
      const launched = Date.now();
      const child = spawn("dbus-run-session", ["--", "xvfb-run", "-a", "-s", "-screen 0 1280x840x24", desktop], {
        detached: true, stdio: "ignore",
        env: { ...process.env, SOLOMON_HOME: home, HOME: option("--user-home", process.env.HOME), GDK_BACKEND: "x11", WAYLAND_DISPLAY: "", DBUS_SESSION_BUS_ADDRESS: "" },
      });
      try {
        const value = await result;
        if (value.boot) value.boot.navigation = Math.round(value.boot.started - launched);
        return value;
      } finally {
        process.kill(-child.pid, "SIGTERM");
        await new Promise(resolve => setTimeout(resolve, 1500));
      }
    },
    close: () => writeFile(statePath, JSON.stringify(state)),
  };
}

const median = values => [...values].sort((a, b) => a - b)[Math.floor(values.length / 2)];
const runner = await (engine === "desktop" ? desktopRunner() : chromiumRunner());
const runs = [];
try {
  for (let index = 0; index <= repeats; index++) {
    const result = await runner.run();
    if (result.error) throw new Error(`${result.error} after ${JSON.stringify(result.steps)}`);
    result.transferred = Math.round(proxy.requests.reduce((total, entry) => total + entry.bytes, 0) / 1024);
    result.slow = [...proxy.requests].sort((a, b) => b.ms - a.ms).slice(0, 8).map(entry => `${Math.round(entry.ms)}ms ${Math.round(entry.bytes / 1024)}KB ${entry.path}`);
    if (index) runs.push(result);
    else console.log(`first: ${JSON.stringify(result.boot)} ${result.transferred}KB`);
  }
} finally {
  await runner.close();
  proxy.close();
}
const summary = { engine, repeats, boot: {}, steps: {} };
for (const key of Object.keys(runs[0].boot).filter(key => key !== "started")) summary.boot[key] = median(runs.map(run => run.boot[key]));
summary.boot.transferredKB = median(runs.map(run => run.transferred));
for (const { name } of runs[0].steps) {
  const samples = runs.map(run => run.steps.find(step => step.name === name));
  summary.steps[name] = { ms: median(samples.map(step => step.ms)), max: Math.max(...samples.map(step => step.ms)), worstFrame: median(samples.map(step => step.worstFrame)) };
}
console.log("boot", summary.boot);
if (runs[0].steps.length) console.table(summary.steps);
if (args.includes("--requests")) console.log(runs.at(-1).slow.join("\n"));
const output = option("--output");
if (output) await writeFile(output, JSON.stringify({ ...summary, runs }, null, 2));
