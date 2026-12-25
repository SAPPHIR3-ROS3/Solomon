import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";
import { test } from "node:test";
import { page as fixturePage } from "./composer/fixture.mjs";

const assets = new URL("../../internal/widgets/pages/assets/", import.meta.url);
const [baseStyle, style, base, script] = await Promise.all(["base.css", "chart.css", "base.js", "chart.js"].map(file => readFile(new URL(file, assets), "utf8")));
const browser = fixturePage.context().browser();
const show = async data => {
  const page = await browser.newPage({ viewport: { width: 900, height: 700 } });
  await page.setContent(`<style>${baseStyle}${style}</style><main id="app"></main><script type="application/json" id="data">${JSON.stringify(data)}</script><script>(() => {${base}${script}})();</script>`);
  return page;
};

test("a chart builds its data table once, when it is opened", async () => {
  const page = await show({ type: "line", unit: "ms", labels: ["a", "b", "c"], series: [{ name: "one", values: [1, 2, 3.5] }] });
  assert.equal(await page.locator("table").count(), 0);
  for (let toggles = 0; toggles < 3; toggles += 1) await page.locator("summary").click();
  await page.locator("table").waitFor();
  assert.equal(await page.locator("table").count(), 1);
  assert.deepEqual(await page.locator("tbody tr").allTextContents(), ["a1 ms", "b2 ms", "c3.5 ms"]);
  await page.close();
});

test("a chart follows its width and raises only the scatter point under the pointer", async () => {
  const page = await show({ type: "scatter", series: [{ name: "one", points: [[0, 0], [5, 5], [10, 10]] }] });
  await page.setViewportSize({ width: 600, height: 700 });
  await page.waitForFunction(() => document.querySelector(".plot svg").viewBox.baseVal.width === document.querySelector(".plot").clientWidth && innerWidth === 600);
  const waitForSizes = expected => page.waitForFunction(sizes => [...document.querySelectorAll("circle.dot")].map(dot => dot.getAttribute("r")).join() === sizes, expected.join(), { timeout: 3000 });
  for (const index of [0, 2]) {
    await page.locator("circle.dot").nth(index).hover();
    await waitForSizes([0, 1, 2].map(other => other === index ? 7 : 5));
  }
  await page.locator("summary").hover();
  await waitForSizes([5, 5, 5]);
  await page.close();
});
