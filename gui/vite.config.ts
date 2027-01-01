import { defineConfig } from "vite";
import { execFileSync } from "node:child_process";
import { existsSync, readdirSync, readFileSync, statSync } from "node:fs";
import { homedir } from "node:os";
import { join } from "node:path";
import { fileURLToPath } from "node:url";
import react from "@vitejs/plugin-react";
import type { Plugin } from "vite";
import { bundleBudgetsPlugin, largeVendorGroups } from "./bundleBudgets.ts";
import { hookRefreshPlugin } from "./hookRefreshPlugin.ts";
import { syntaxAssetsPlugin } from "./syntaxAssetsPlugin.ts";

const localIconPath = fileURLToPath(new URL("./icon.svg", import.meta.url));
const rootIconPath = existsSync(localIconPath) ? localIconPath : fileURLToPath(new URL("../icon.svg", import.meta.url));
const repositoryRoot = fileURLToPath(new URL("..", import.meta.url));

function iconIsCurrent(): boolean {
  try {
    const logo = join(repositoryRoot, "internal", "logo");
    const sources = [join(repositoryRoot, "scripts", "generate_icon.go"), ...readdirSync(logo).map((name) => join(logo, name))];
    const generated = statSync(rootIconPath).mtimeMs;
    return sources.every((source) => statSync(source).mtimeMs <= generated);
  } catch {
    return false;
  }
}

function rootIconPlugin(): Plugin {
  const iconContents = () => readFileSync(rootIconPath);
  return {
    name: "solomon-root-icon",
    config(_config, { command }) {
      // Exported customization sources include their own ready-to-serve icon.
      if (existsSync(localIconPath) || (command === "serve" && iconIsCurrent())) return;
      // The desktop server can invoke Vite directly, so generate the icon here
      // before either the dev server or production build reads it.
      try {
        execFileSync("go", ["run", "scripts/generate_icon.go"], {
          cwd: repositoryRoot,
          stdio: "inherit",
        });
      } catch (error) {
        // Desktop launchers can have a smaller PATH than the user's shell.
        // The tracked icon is ready to serve without a Go toolchain.
        if ((error as NodeJS.ErrnoException).code !== "ENOENT" || !existsSync(rootIconPath)) throw error;
      }
    },
    configureServer(server) {
      server.middlewares.use("/icon.svg", (_request, response) => {
        response.setHeader("Content-Type", "image/svg+xml; charset=utf-8");
        response.setHeader("Cache-Control", "no-cache");
        response.end(iconContents());
      });
    },
    generateBundle() {
      this.emitFile({ type: "asset", fileName: "icon.svg", source: iconContents() });
    },
  };
}

function localAllowedHosts(): string[] {
  const path = fileURLToPath(new URL("./allowed-hosts.local", import.meta.url));
  const listed = existsSync(path) ? readFileSync(path, "utf8").split(/\r?\n/) : [];
  const detected = (process.env.SOLOMON_VITE_ALLOWED_HOSTS ?? "").split(",");
  return [...new Set([...detected, ...listed].map((host) => host.replace(/#.*/, "").trim().toLowerCase().replace(/\.$/, "")).filter(Boolean))];
}

// A standalone dev server forwards every API call to the running daemon. The dev
// server of the daemon must not: it would hide who makes the call.
function daemonURL(): string {
  if (process.env.SOLOMON_VITE_MANAGED) return "";
  try {
    const home = process.env.SOLOMON_HOME?.trim() || join(homedir(), ".solomon");
    const url = JSON.parse(readFileSync(join(home, "run", "server", "state.json"), "utf8")).url;
    return typeof url === "string" ? url.trim().replace(/\/$/, "") : "";
  } catch {
    return "";
  }
}

const daemon = daemonURL();

// Browser integration tests use a private dependency cache alongside their daemon.
export default defineConfig({
  define: {
    __SOLOMON_GUI_BUILD_ID__: JSON.stringify(new Date().toISOString()),
    // StrictMode renders everything twice; the daemon turns it off for daily use.
    __SOLOMON_STRICT_MODE__: JSON.stringify(process.env.SOLOMON_GUI_STRICT_MODE !== "off"),
  },
  // Keep browser-test configurations from invalidating the live desktop's
  // optimized dependency URLs while tests run alongside the development app.
  cacheDir: process.env.SOLOMON_VITE_CACHE_DIR || "node_modules/.vite-solomon-dev",
  plugins: [{
    name: "solomon-vite-resume",
    apply: "serve",
    enforce: "post",
    transform(code, id) {
      const path = id.split("?", 1)[0];
      if (!/\/vite\/dist\/client\/(client|bundledDevClient)\.mjs$/.test(path)) return;
      const pingReload = /await waitForSuccessfulPing\(url\.href\);\s*location\.reload\(\);/;
      if (!pingReload.test(code) || !code.includes("let willUnload = false;")) return;
      return code
        .replace("let willUnload = false;", "let willUnload = false;\nconst solomonReload = (reason) => { try { sessionStorage.setItem(\"solomon.reload-reason\", reason); } catch {} location[\"reload\"](); };\nif (typeof document !== \"undefined\") { const solomonMarkHidden = () => { window.__solomonPageWasHidden = true; }; document.addEventListener(\"visibilitychange\", () => { if (document.hidden) solomonMarkHidden(); }); window.addEventListener(\"pagehide\", solomonMarkHidden); document.addEventListener(\"freeze\", solomonMarkHidden); }")
        .replace(pingReload, "const solomonKeepPage = document.hidden || window.__solomonPageWasHidden;\nwindow.__solomonPageWasHidden = false;\nconst solomonPingStarted = Date.now();\nawait waitForSuccessfulPing(url.href);\nif (solomonKeepPage || Date.now() - solomonPingStarted < 800) break;\nsolomonReload(\"vite-reconnect\");")
        .replace(/location\.reload\(\)/g, "solomonReload(\"vite-update\")");
    },
  }, {
    name: "solomon-bundled-logos",
    apply: "build",
    enforce: "pre",
    resolveId(source, importer) {
      if (source === "./logoURL/served" && importer?.replaceAll("\\", "/").endsWith("/src/home/logos.ts")) return fileURLToPath(new URL("./src/home/logoURL/bundled.ts", import.meta.url));
    },
  }, hookRefreshPlugin(), react(), rootIconPlugin(), syntaxAssetsPlugin(), bundleBudgetsPlugin()],
  optimizeDeps: {
    // Avoid scanning/prebundling every lazy syntax grammar on startup.
    // Prebundle the shared UI dependencies (including nested CommonJS), while
    // leaving the lazy syntax grammars as ESM loaded only when requested.
    noDiscovery: true,
    include: [
      "react", "react-dom/client", "react/jsx-runtime", "react/jsx-dev-runtime", "@xterm/xterm",
      "@codemirror/autocomplete", "@codemirror/commands", "@codemirror/language",
      "@codemirror/state", "@codemirror/view", "@xterm/addon-fit",
      "@shikijs/core", "@shikijs/engine-oniguruma", "@shikijs/engine-oniguruma/wasm-inlined",
      "react-markdown", "remark-gfm", "remark-math", "rehype-katex", "katex", "mermaid", "@mermaid-js/layout-elk", "@mermaid-js/plugin-math",
    ],
  },
  build: {
    // Hundreds of logos inlined in the first script would cost more than the few in use.
    assetsInlineLimit: (path) => path.includes("/assets/providers/") ? false : undefined,
    rolldownOptions: {
      output: {
        strictExecutionOrder: true,
        codeSplitting: {
          groups: [
            ...largeVendorGroups,
            // Keep the embedded manual in bounded chunks loaded with DocsViewer.
            { name: "docs", test: id => /[\\/]docs[\\/].*\.md\?raw$/.test(id), maxSize: 200_000, priority: 10, entriesAware: true, includeDependenciesRecursively: false },
            // One stylesheet keeps the cascade order of pageStyles.ts.
            { name: "styles", test: id => /[\\/](?:src|xterm|katex)[\\/].*\.css$/.test(id), priority: 20, includeDependenciesRecursively: false },
            // Let Vite preserve stylesheet import order (responsive overrides
            // must follow the base styles) independently of JavaScript groups.
            { name: "vendor", test: id => /node_modules/.test(id) && !/\.css(?:\?|$)/.test(id), minSize: 50_000, maxSize: 250_000, entriesAware: true, includeDependenciesRecursively: false },
            { name: "app", test: id => /[\\/]src[\\/]/.test(id) && !/\.css(?:\?|$)/.test(id), minSize: 50_000, maxSize: 250_000, entriesAware: true, includeDependenciesRecursively: false },
          ],
        },
      },
    },
  },
  server: {
    allowedHosts: localAllowedHosts(),
    proxy: daemon ? { "/__solomon": { target: daemon, ws: true } } : undefined,
    fs: {
      allow: [".."],
    },
    watch: {
      ignored: ["**/assets/frontend/**"],
    },
  },
});
