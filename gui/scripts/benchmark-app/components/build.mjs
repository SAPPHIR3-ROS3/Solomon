import { pathToFileURL } from "node:url";
import { join } from "node:path";
import { createRequire } from "node:module";

// Builds a GUI tree with the React profiler and readable component names.
export async function buildProfiled(gui, outDir) {
  const { build, mergeConfig, loadConfigFromFile } = await import(pathToFileURL(createRequire(join(gui, "package.json")).resolve("vite")));
  const cwd = process.cwd();
  process.chdir(gui);
  try {
    const { config } = await loadConfigFromFile({ command: "build", mode: "production" }, join(gui, "vite.config.ts"));
    await build(mergeConfig(config, {
      root: gui, configFile: false, logLevel: "error",
      resolve: { alias: [{ find: /^react-dom\/client$/, replacement: "react-dom/profiling" }], preserveSymlinks: true },
      build: { outDir, emptyOutDir: true, minify: false, reportCompressedSize: false },
    }));
  } finally {
    process.chdir(cwd);
  }
}
