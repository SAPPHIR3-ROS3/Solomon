import { mkdirSync, mkdtempSync, readdirSync, rmSync } from "node:fs";
import { join } from "node:path";
import { fileURLToPath } from "node:url";
import { createServer as createViteServer } from "vite";

const caches = fileURLToPath(new URL("../../node_modules/.vite-tests", import.meta.url));

function isRunning(pid) {
  try {
    process.kill(pid, 0);
    return true;
  } catch (error) {
    return error.code === "EPERM";
  }
}

function createCache() {
  mkdirSync(caches, { recursive: true });
  for (const name of readdirSync(caches)) {
    if (!isRunning(Number.parseInt(name, 10))) rmSync(join(caches, name), { recursive: true, force: true });
  }
  const cacheDir = mkdtempSync(join(caches, `${process.pid}-`));
  process.once("exit", () => rmSync(cacheDir, { recursive: true, force: true }));
  return cacheDir;
}

export function createServer(options = {}) {
  if (options.cacheDir) return createViteServer(options);
  const optimizeDeps = options.server?.middlewareMode ? { noDiscovery: true, ...options.optimizeDeps } : options.optimizeDeps;
  return createViteServer({ ...options, cacheDir: createCache(), optimizeDeps });
}
