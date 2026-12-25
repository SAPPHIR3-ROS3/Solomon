import { chromium } from "playwright-core";
import { serveBuild } from "./server.mjs";
import { steps } from "./steps.mjs";

// Adds up the CPU time of every function over the steps matching --only.
const args = process.argv.slice(2);
const option = (key, fallback) => args.includes(key) ? args[args.indexOf(key) + 1] : fallback;
const only = new RegExp(option("--only", "."));
const chats = option("--chats", "").split("|").filter(Boolean).map(title => ({ title: title.replace(/^\*/, ""), files: title.startsWith("*") }));
const server = await serveBuild(option("--dist"), option("--daemon"));
const browser = await chromium.launch({ executablePath: process.env.SOLOMON_TEST_BROWSER || "/usr/bin/chromium", headless: true, args: ["--no-sandbox"] });
const self = new Map(), inclusive = new Map();
try {
  const page = await browser.newPage({ viewport: { width: 1440, height: 900 } });
  const cdp = await page.context().newCDPSession(page);
  await cdp.send("Profiler.enable");
  await cdp.send("Profiler.setSamplingInterval", { interval: 100 });
  const record = async act => {
    await cdp.send("Profiler.start");
    await act();
    const { profile } = await cdp.send("Profiler.stop");
    const nodes = new Map(profile.nodes.map(node => [node.id, node]));
    const parents = new Map(profile.nodes.flatMap(node => (node.children ?? []).map(child => [child, node.id])));
    const label = ({ callFrame }) => `${callFrame.functionName || "(anonymous)"} ${callFrame.url.split("/").pop()}:${callFrame.lineNumber + 1}`;
    profile.samples.forEach((id, index) => {
      const ms = profile.timeDeltas[index] / 1000;
      const own = label(nodes.get(id));
      self.set(own, (self.get(own) ?? 0) + ms);
      const seen = new Set();
      for (let at = id; at; at = parents.get(at)) {
        const name = label(nodes.get(at));
        if (!seen.has(name)) { seen.add(name); inclusive.set(name, (inclusive.get(name) ?? 0) + ms); }
      }
    });
  };
  const open = async () => { await page.goto(server.url); await page.waitForTimeout(1200); };
  await (only.test("home") ? record(open) : open());
  for (const step of steps(chats, option("--files", "").split("|").filter(Boolean))) {
    if (step.before) await step.before(page);
    const act = async () => { await step.act(page).catch(error => { if (!step.optional) throw error; }); await page.waitForTimeout(400); };
    await (only.test(step.name) ? record(act) : act());
    if (step.after) await step.after(page);
    if (option("--stop") && new RegExp(option("--stop")).test(step.name)) break;
  }
} finally { await browser.close(); server.close(); }
const print = (title, map, count) => console.log(`${title}\n${[...map].filter(([name]) => !/^\((idle|root)\)/.test(name)).sort((a, b) => b[1] - a[1]).slice(0, count).map(([name, ms]) => `  ${ms.toFixed(1)} ${name}`).join("\n")}`);
print("self", self, Number(option("--top", "30")));
print("inclusive", inclusive, Number(option("--top", "30")) * 2);
