import assert from "node:assert/strict";
import { after, test } from "node:test";
import { existsSync, readFileSync } from "node:fs";
import { mkdtemp, rm } from "node:fs/promises";
import { join } from "node:path";
import { tmpdir } from "node:os";
import { fileURLToPath } from "node:url";
import { createServer } from "vite";
import { chromium } from "playwright-core";

const policy = readFileSync(new URL("../index.html", import.meta.url), "utf8").match(/http-equiv="Content-Security-Policy" content="([^"]+)"/)[1];
const fixture = `
import { createRoot } from "react-dom/client";
import { ResearchReportView } from "/src/research/ResearchReportView.tsx";
createRoot(document.getElementById("root")).render(<ResearchReportView project={{ id: "p" }} research={{ id: "r", title: "Report" }} />);
`;
const cacheDir = await mkdtemp(join(tmpdir(), "solomon-research-links-"));
const server = await createServer({
  root: fileURLToPath(new URL("..", import.meta.url)),
  cacheDir,
  configFile: false,
  esbuild: { jsx: "automatic" },
  server: { host: "127.0.0.1", port: 0, hmr: false },
  plugins: [{
    name: "research-links-fixture",
    resolveId: id => id === "/__research.tsx" ? id : undefined,
    load: id => id === "/__research.tsx" ? fixture : undefined,
    configureServer(dev) {
      dev.middlewares.use((request, response, next) => {
        if (request.url !== "/__research") return next();
        response.setHeader("Content-Type", "text/html");
        response.end(`<!doctype html><meta http-equiv="Content-Security-Policy" content="${policy}"><div id="root"></div><script type="module" src="/__research.tsx"></script>`);
      });
    },
  }],
});
await server.listen();
const browser = await chromium.launch({
  executablePath: process.env.SOLOMON_TEST_BROWSER || ["/usr/bin/chromium", "/usr/bin/google-chrome"].find(existsSync),
  headless: true,
  args: ["--no-sandbox"],
});
after(async () => {
  await browser.close();
  await server.close();
  await rm(cacheDir, { recursive: true, force: true });
});

test("links of a research report open outside the app or move inside the report", async () => {
  const context = await browser.newContext();
  await context.route("https://example.com/**", route => route.fulfill({ contentType: "text/html", body: "Source" }));
  const page = await context.newPage();
  page.setDefaultTimeout(15000);
  await page.route("**/research/r/report", route => route.fulfill({ contentType: "text/html", body: "<html><head></head><body><a href='https://example.com/source'>Source</a><a href='#note'>Note</a><div style='height:3000px'></div><p id='note'>Text</p></body></html>" }));
  await page.goto(server.resolvedUrls.local[0] + "__research");
  const frame = page.frameLocator(".research-report-frame");
  await frame.getByRole("link", { name: "Source" }).waitFor();
  const opened = context.waitForEvent("page");
  await frame.getByRole("link", { name: "Source" }).click();
  assert.equal((await opened).url(), "https://example.com/source");
  await frame.getByRole("link", { name: "Note" }).click();
  await page.waitForFunction(() => document.querySelector(".research-report-frame").contentWindow.scrollY > 1000);
  assert.equal(await frame.locator("#note").innerText(), "Text");
});
