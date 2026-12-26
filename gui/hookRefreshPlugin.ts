import type { Plugin } from "vite";

const hookDefinition = /\b(?:function|const|let)\s+use[A-Z]/;

export function hookRefreshPlugin(): Plugin {
  return {
    name: "solomon-hook-refresh",
    apply: "serve",
    enforce: "pre",
    transform(code, id) {
      const path = id.split("?", 1)[0];
      if (!path.endsWith(".ts") || path.includes("/node_modules/") || !hookDefinition.test(code)) return;
      return { code: `${code}\n// react/jsx-dev-runtime\n`, map: null };
    },
  };
}
