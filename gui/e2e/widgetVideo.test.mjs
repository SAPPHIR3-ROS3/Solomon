import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";
import { page, load } from "./composer/fixture.mjs";

const clip = process.env.SOLOMON_TEST_VIDEO ? readFileSync(process.env.SOLOMON_TEST_VIDEO) : Buffer.from("GkXfo59ChoEBQveBAULygQRC84EIQoKEd2VibUKHgQJChYECGFOAZwEAAAAAAAIyEU2bdLpNu4tTq4QVSalmU6yBoU27i1OrhBZUrmtTrIHWTbuMU6uEElTDZ1OsggEjTbuMU6uEHFO7a1OsggIc7AEAAAAAAABZAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAVSalmsCrXsYMPQkBNgIxMYXZmNjEuNy4xMDNXQYxMYXZmNjEuNy4xMDNEiYhAeQAAAAAAABZUrmvIrgEAAAAAAAA/14EBc8WIlfF41LfKZrGcgQAitZyDdW5kiIEAhoVWX1ZQOIOBASPjg4QL68IA4JCwgaC6gVqagQJVsIRVuYEBElTDZ/tzc59jwIBnyJlFo4dFTkNPREVSRIeMTGF2ZjYxLjcuMTAzc3PWY8CLY8WIlfF41LfKZrFnyKFFo4dFTkNPREVSRIeUTGF2YzYxLjE5LjEwMSBsaWJ2cHhnyKFFo4hEVVJBVElPTkSHkzAwOjAwOjAwLjQwMDAwMDAwMAAfQ7Z19OeBAKPVgQAAgDAGAJ0BKqAAWgAARwiFhYiFhIgCAgJ1qgP4A/oCBsqYd9+evRl4jnr0ZeI569GXiOevRl4jnr0ZeHoA/teV//LP2Dvbv+Whf/mudyERv/NBgKOYgQDIABECAAEQEAAYABhYL/QACICBAAAAHFO7a5G7j7OBALeK94EB8YIBo/CBAw==", "base64");
const mime = process.env.SOLOMON_TEST_VIDEO?.endsWith(".mp4") ? "video/mp4" : "video/webm";
const item = { name: "clip", mime, url: "/__solomon/projects/fixture/chats/c/widgets/0b0b0b01/0" };

await page.route(/\/__solomon\/.*\/widgets\/0b0b0b01(?:\/0)?$/, route => route.request().url().endsWith("/0")
  ? route.fulfill({ contentType: mime, body: clip })
  : route.fulfill({ json: { id: "0b0b0b01", type: "video", title: "Clip", createdAt: "2026-12-22T10:00:00Z", valid: true, items: [item] } }));

const playable = selector => page.waitForFunction(value => {
  const video = document.querySelector(value);
  return video && video.readyState >= 1 && video.videoWidth > 0 && video.controls;
}, selector);

test("a video plays in a widget and in the result of its tool call", async () => {
  await page.setViewportSize({ width: 1280, height: 900 });
  await load();
  await page.evaluate(() => Promise.all(["/src/theme/themes.css", "/src/typography.css"].map(path => import(path))));
  await page.evaluate(url => window.setTranscript([
    { id: "u1", role: "user", content: "Film a fox" },
    { id: "a1", role: "assistant", content: "Here it is:\n\n```widget\n0b0b0b01\n```", toolCalls: [{ id: "t1", name: "orchestrate", status: "success", defaultOpen: true, input: "package main", result: { status: "success", output: "done" }, images: [{ kind: "video", name: "clip", url }] }] },
  ]), item.url);
  await playable(".chat-widget.is-video video");
  assert.match(await page.locator(".chat-widget-header").innerText(), /Clip[\s\S]*1 video/i);
  assert.equal(await page.locator(".chat-widget img").count(), 0);
  if (process.env.SOLOMON_WIDGET_SHOT) await page.screenshot({ path: `${process.env.SOLOMON_WIDGET_SHOT}/video.png` });
  await page.evaluate(() => { for (const details of document.querySelectorAll(".chat-tool-card > details")) details.open = true; });
  await page.locator(".chat-code-mode-result-images video").waitFor({ state: "attached" });
  await page.evaluate(() => {
    const video = document.querySelector(".chat-code-mode-result-images video");
    for (let node = video.closest("details"); node; node = node.parentElement?.closest("details")) node.open = true;
    video.scrollIntoView({ block: "center" });
  });
  await playable(".chat-code-mode-result-images video");
  if (process.env.SOLOMON_WIDGET_SHOT) await page.screenshot({ path: `${process.env.SOLOMON_WIDGET_SHOT}/tool.png` });
});
