import { chromium } from "playwright-core";
import { serveBuild } from "./server.mjs";
import { steps } from "./steps.mjs";

// Lists the CSS selectors that cost the most in the steps matching --only.
const args = process.argv.slice(2);
const option = (key, fallback) => args.includes(key) ? args[args.indexOf(key) + 1] : fallback;
const only = new RegExp(option("--only", "."));
const chats = option("--chats", "").split("|").filter(Boolean).map(title => ({ title: title.replace(/^\*/, ""), files: title.startsWith("*") }));
const server = await serveBuild(option("--dist"), option("--daemon"));
const browser = await chromium.launch({ executablePath: process.env.SOLOMON_TEST_BROWSER || "/usr/bin/chromium", headless: true, args: ["--no-sandbox"] });
try {
  const page = await browser.newPage({ viewport: { width: 1440, height: 900 } });
  await page.goto(server.url);
  await page.waitForTimeout(1200);
  for (const step of steps(chats, option("--files", "").split("|").filter(Boolean))) {
    if (step.before) await step.before(page);
    const traced = only.test(step.name);
    if (traced) await browser.startTracing(page, { categories: ["disabled-by-default-blink.debug", "disabled-by-default-devtools.timeline.invalidationTracking", "devtools.timeline", "blink.debug"] });
    await step.act(page).catch(error => { if (!step.optional) throw error; });
    await page.waitForTimeout(400);
    if (traced) {
      const { traceEvents } = JSON.parse((await browser.stopTracing()).toString());
      const totals = new Map();
      for (const event of traceEvents) for (const timing of event.args?.selector_stats?.selector_timings ?? []) {
        const entry = totals.get(timing.selector) ?? { us: 0, attempts: 0, matches: 0 };
        entry.us += timing["elapsed (us)"]; entry.attempts += timing.match_attempts; entry.matches += timing.match_count;
        totals.set(timing.selector, entry);
      }
      const recalcs = traceEvents.filter(event => event.name === "UpdateLayoutTree" && event.dur).map(event => `${(event.dur / 1000).toFixed(1)}ms/${event.args.elementCount}`);
      console.log(`== ${step.name}: ${[...totals.values()].reduce((sum, entry) => sum + entry.us, 0) / 1000} ms in selectors; recalcs ${recalcs.filter(value => parseFloat(value) > 1).join(" ")}`);
      for (const [selector, entry] of [...totals].sort((a, b) => b[1].us - a[1].us).slice(0, Number(option("--top", "14")))) console.log(`  ${(entry.us / 1000).toFixed(2)}ms ${entry.attempts}/${entry.matches} ${selector.slice(0, 170)}`);
    }
    if (step.after) await step.after(page);
    if (option("--stop") && new RegExp(option("--stop")).test(step.name)) break;
  }
} finally { await browser.close(); server.close(); }
