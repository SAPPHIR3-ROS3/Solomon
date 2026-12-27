export type PageMessage =
  | { type: "height"; value: number }
  | { type: "reply"; value: string }
  | { type: "open"; value: string }
  | { type: "overflow"; value: boolean }
  | { type: "fluid" }
  | { type: "escape" };

const MIN_PAGE_HEIGHT = 40;
const MAX_REPLY_LENGTH = 4000;

const POLICY = [
  "default-src 'none'",
  "script-src 'unsafe-inline' 'unsafe-eval'",
  "style-src 'unsafe-inline'",
  "img-src data: blob:",
  "font-src data:",
  "media-src data: blob:",
  "form-action 'none'",
  "base-uri 'none'",
].join("; ");

const TOKENS = ["canvas", "surface", "surface-raised", "border", "text", "text-muted", "accent", "accent-contrast", "danger", "success"];

const SCROLLBARS = [
  "::-webkit-scrollbar{width:10px;height:10px}",
  "::-webkit-scrollbar-track,::-webkit-scrollbar-corner{background:transparent}",
  "::-webkit-scrollbar-thumb{background-color:var(--color-border,#174875);background-clip:padding-box;border:3px solid transparent;border-radius:999px}",
  "::-webkit-scrollbar-thumb:hover{background-color:var(--color-surface-raised,#0d3566)}",
  "@supports not selector(::-webkit-scrollbar){*{scrollbar-color:var(--color-border,#174875) transparent;scrollbar-width:thin}}",
  ":root,:root body{scrollbar-width:none!important}",
  ":root::-webkit-scrollbar,:root body::-webkit-scrollbar{display:none!important}",
].join("");

const BRIDGE = `(() => {
  const post = (type, value) => parent.postMessage({ solomonWidget: type, value }, "*");
  const root = document.documentElement;
  let floor = 0;
  let last = 0;
  let viewport = innerHeight;
  let gap = 0;
  let growths = 0;
  let paused = false;
  let overflows = false;
  // Without a scrollbar the app has to say that part of the page is out of view.
  const reportOverflow = () => {
    const next = root.scrollHeight > root.clientHeight + 1;
    if (next !== overflows) post("overflow", overflows = next);
  };
  // A page sized from its viewport (100vh plus padding) grows with every resize of the frame.
  const isFluid = height => {
    if (innerHeight === viewport) return false;
    const next = height - innerHeight;
    growths = next > 0 && next >= gap ? growths + 1 : 0;
    gap = next;
    viewport = innerHeight;
    return growths >= 5;
  };
  const measure = () => {
    reportOverflow();
    if (paused) return;
    const flow = Math.ceil(root.getBoundingClientRect().height);
    if (root.scrollHeight > root.clientHeight && root.scrollHeight > flow + 1) floor = root.scrollHeight;
    const content = Math.max(flow, floor);
    if (!content) return;
    const height = content + innerHeight - root.clientHeight;
    if (isFluid(height)) {
      paused = true;
      post("fluid");
      return;
    }
    if (height !== last) post("height", last = height);
  };
  new ResizeObserver(measure).observe(root);
  addEventListener("load", measure);
  addEventListener("resize", measure);
  let fluid = false;
  addEventListener("message", event => {
    if (event.source !== parent || typeof event.data?.solomonExpanded !== "boolean") return;
    const expanded = event.data.solomonExpanded;
    if (expanded) fluid = paused;
    paused = true;
    root.toggleAttribute("data-expanded", expanded);
    if (!expanded && !fluid) setTimeout(() => { paused = root.hasAttribute("data-expanded"); viewport = innerHeight; last = 0; measure(); }, 100);
  });
  addEventListener("click", event => {
    const anchor = event.target instanceof Element ? event.target.closest("a[href]") : null;
    if (!anchor || event.defaultPrevented) return;
    event.preventDefault();
    const href = anchor.getAttribute("href");
    if (href.startsWith("#")) document.getElementById(href.slice(1))?.scrollIntoView({ block: "nearest" });
    else post("open", href);
  });
  addEventListener("submit", event => event.preventDefault());
  addEventListener("keydown", event => { if (event.key === "Escape" && !event.defaultPrevented) post("escape"); });
  Object.defineProperty(window, "solomon", { value: Object.freeze({ reply: text => post("reply", String(text)) }) });
})();`;

export function widgetDocument(page: string, token: (name: string) => string): string {
  const variables = TOKENS.map(name => [`--color-${name}`, token(`--color-${name}`).trim()]).filter(([, value]) => value).map(([name, value]) => `${name}:${value}`).join(";");
  const style = `:root{color-scheme:dark;${variables}}body{margin:0;background:transparent;color:var(--color-text,#e8e5df);font:14px/1.5 Geist,system-ui,sans-serif}${SCROLLBARS}`;
  return `<!doctype html><meta charset="utf-8"><meta http-equiv="Content-Security-Policy" content="${POLICY}"><meta name="viewport" content="width=device-width"><base target="_blank"><style>${style}</style><script>${BRIDGE}</script>${page}`;
}

export function pageMessage(data: unknown): PageMessage | null {
  if (!data || typeof data !== "object") return null;
  const { solomonWidget: type, value } = data as Record<string, unknown>;
  if (type === "escape" || type === "fluid") return { type };
  if (type === "overflow" && typeof value === "boolean") return { type, value };
  if (type === "height" && typeof value === "number" && Number.isFinite(value)) {
    return { type, value: Math.max(MIN_PAGE_HEIGHT, Math.ceil(value)) };
  }
  if (type === "reply" && typeof value === "string" && value.trim()) return { type, value: value.trim().slice(0, MAX_REPLY_LENGTH) };
  if (type === "open" && typeof value === "string" && /^(?:https?:\/\/|mailto:)/i.test(value)) return { type, value };
  return null;
}
