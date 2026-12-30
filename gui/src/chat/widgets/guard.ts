import guard from "./isolation.js?raw";

const BLOCKED = /<(\/?(?:[^\s<>\/:]*:)?)(i?frame|link)(?=[\s\/>]|$)/gi;
const SHADOW_MODE = /shadowrootmode/gi;
const OPEN_SHADOW = "shadowrootmode=open x-mode";

// Exported pages use the same guard: see internal/widgets/standalone.
export const GUARD = guard;

export function withoutEscapes(page: string): string {
  return page.replace(BLOCKED, "<$1x-$2").replace(SHADOW_MODE, OPEN_SHADOW);
}
