import { mkdir, readFile, readdir, writeFile } from "node:fs/promises";
import { join } from "node:path";
import { chromium } from "playwright-core";

// Compares two censuses: cost per step and component, then what the user sees.
const [before, after, ...flags] = process.argv.slice(2);
if (!after) throw new Error("Usage: compare.mjs <before> <after>");
const load = async directory => JSON.parse(await readFile(join(directory, "census.json"), "utf8"));
const [old, now] = [await load(before), await load(after)];
const steps = Object.keys(old).filter(step => now[step]);
const cost = step => step.ScriptDuration + step.RecalcStyleDuration + step.LayoutDuration;
const percent = (from, to) => from ? `${Math.round((to / from - 1) * 100)}%` : "";
const row = (name, from, to) => `${name.padEnd(36)}${from.toFixed(1).padStart(9)}${to.toFixed(1).padStart(9)}${percent(from, to).padStart(7)}`;
const sum = (census, value) => steps.reduce((total, step) => total + value(census[step]), 0);

console.log("Total".padEnd(36), "  before    after");
for (const [name, value] of [["script + style + layout ms", cost], ["script ms", step => step.ScriptDuration], ["style ms", step => step.RecalcStyleDuration], ["layout ms", step => step.LayoutDuration], ["DOM elements (sum of steps)", step => step.elements]]) console.log(row(name, sum(old, value), sum(now, value)));
if (!flags.includes("--total")) {
  console.log("\nSteps");
  for (const step of steps) console.log(row(step, cost(old[step]), cost(now[step])), `nodes ${old[step].elements} > ${now[step].elements}`);
  console.log("\nComponents (React self ms, most nodes)");
  const totals = census => steps.reduce((map, step) => {
    for (const [name, value] of Object.entries(census[step].components)) {
      const entry = map.get(name) ?? { self: 0, nodes: 0 };
      map.set(name, { self: entry.self + value.self, nodes: Math.max(entry.nodes, value.nodes) });
    }
    return map;
  }, new Map());
  const [from, to] = [totals(old), totals(now)];
  for (const [name, value] of [...from].sort((a, b) => b[1].self - a[1].self).slice(0, 45)) console.log(row(name, value.self, to.get(name)?.self ?? 0), `nodes ${value.nodes} > ${to.get(name)?.nodes ?? 0}`);
}

const browser = await chromium.launch({ executablePath: process.env.SOLOMON_TEST_BROWSER || "/usr/bin/chromium", headless: true, args: ["--no-sandbox"] });
const page = await browser.newPage();
const diffs = join(after, "diffs");
await mkdir(diffs, { recursive: true });
const files = new Set(await readdir(join(after, "shots")));
const changed = [];
for (const file of (await readdir(join(before, "shots"))).filter(file => files.has(file))) {
  const images = await Promise.all([before, after].map(async directory => (await readFile(join(directory, "shots", file))).toString("base64")));
  const { pixels, picture, box } = await page.evaluate(async images => {
    const [first, second] = await Promise.all(images.map(async data => createImageBitmap(await (await fetch(`data:image/png;base64,${data}`)).blob())));
    const canvas = Object.assign(document.createElement("canvas"), { width: first.width, height: first.height });
    const context = canvas.getContext("2d", { willReadFrequently: true });
    const read = image => { context.drawImage(image, 0, 0); return context.getImageData(0, 0, first.width, first.height); };
    const [left, right] = [read(first), read(second)];
    let pixels = 0;
    const box = [first.width, first.height, 0, 0];
    for (let index = 0; index < left.data.length; index += 4) {
      if ([0, 1, 2].some(channel => Math.abs(left.data[index + channel] - right.data[index + channel]) > 12)) {
        const at = index / 4, x = at % first.width, y = Math.floor(at / first.width);
        box[0] = Math.min(box[0], x); box[1] = Math.min(box[1], y); box[2] = Math.max(box[2], x); box[3] = Math.max(box[3], y);
        right.data.set([255, 0, 80, 255], index);
        pixels++;
      }
    }
    context.putImageData(right, 0, 0);
    return { pixels, box, picture: canvas.toDataURL("image/png").split(",")[1] };
  }, images);
  if (!pixels) continue;
  changed.push(`${file} ${pixels} pixels in ${box.join(",")}`);
  await writeFile(join(diffs, file), Buffer.from(picture, "base64"));
}
await browser.close();
console.log(`\nScreens: ${changed.length ? `${changed.length} differ\n${changed.join("\n")}` : "identical"}`);
const normalize = text => (text ?? "").replace(/\s+/g, " ").trim();
const texts = steps.filter(step => normalize(old[step].text) !== normalize(now[step].text));
console.log(`Texts: ${texts.length ? `differ in ${texts.join(", ")}` : "identical"}`);
