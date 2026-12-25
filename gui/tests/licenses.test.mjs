import assert from "node:assert/strict";
import { after, test } from "node:test";
import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { fileURLToPath } from "node:url";
import { createServer } from "./support/vite.mjs";

const server = await createServer({ root: fileURLToPath(new URL("..", import.meta.url)), configFile: false, server: { middlewareMode: true, hmr: false } });
after(() => server.close());
const { filterLicenses, isNamed } = await server.ssrLoadModule("/src/settings/licenses/catalog.ts");
const { LicenseList } = await server.ssrLoadModule("/src/settings/licenses/LicensesPage.tsx");
const { licenseRequest } = await server.ssrLoadModule("/src/chat/slashCommands.ts");
const { forgetRequestedLicense, isSettingsPath, requestedLicense, showLicenses } = await server.ssrLoadModule("/src/settings/location.ts");

const catalog = {
  entries: [
    { name: "Headroom", group: "component", license: "Apache-2.0", link: "https://example.test/headroom", text: 0 },
    { name: "github.com/openai/openai-go/v2", group: "go", license: "Apache-2.0", text: 0 },
    { name: "@types/react", group: "npm", license: "MIT", text: 1 },
    { name: "react", group: "npm", license: "MIT", text: 1 },
  ],
  texts: ["Apache text", "MIT text"],
};
const names = (query) => filterLicenses(catalog.entries, query).map((entry) => entry.name);
const render = (filter, opened) => renderToStaticMarkup(createElement(LicenseList, { catalog, filter, opened }));

test("licenses are filtered by project and license", () => {
  assert.equal(names("").length, 4);
  assert.deepEqual(names("APACHE"), ["Headroom", "github.com/openai/openai-go/v2"]);
  assert.deepEqual(names("nothing"), []);
  assert.equal(isNamed(catalog.entries[1], "openai-go"), true);
  assert.equal(isNamed(catalog.entries[1], "openai"), false);
});

test("the list shows groups and keeps license texts closed", () => {
  const html = render("", "");
  assert.match(html, /Bundled components/);
  assert.match(html, /Go modules/);
  assert.match(html, /npm packages/);
  assert.match(html, /href="https:\/\/example\.test\/headroom"/);
  assert.doesNotMatch(html, /Apache text|MIT text/);
});

test("a requested project opens its license", () => {
  assert.match(render("headroom", "headroom"), /Apache text/);
  assert.match(render("openai-go", "openai-go"), /Apache text/);
  assert.match(render("nothing", "nothing"), /No matching licenses/);
});

test("the slash command selects a project or the whole list", () => {
  assert.equal(licenseRequest("/license headroom"), "headroom");
  assert.equal(licenseRequest(" /licenses \"VS Code grammars\" "), "VS Code grammars");
  assert.equal(licenseRequest("/license list"), "");
  assert.equal(licenseRequest("/license"), "");
  assert.equal(licenseRequest("/licensed"), null);
  assert.equal(licenseRequest("show /license list"), null);
});

test("a requested license opens settings once", () => {
  globalThis.window = {
    location: { pathname: "/", search: "" },
    history: {},
    dispatchEvent() { return true; },
  };
  const go = (_data, _title, url) => {
    const target = new URL(url, "http://localhost");
    window.location.pathname = target.pathname;
    window.location.search = target.search;
  };
  window.history.pushState = go;
  window.history.replaceState = go;
  showLicenses("@types/react & more");
  assert.equal(isSettingsPath(), true);
  assert.equal(requestedLicense(), "@types/react & more");
  forgetRequestedLicense();
  assert.equal(requestedLicense(), null);
  assert.equal(isSettingsPath(), true);
  showLicenses("");
  assert.equal(requestedLicense(), "");
  delete globalThis.window;
});
