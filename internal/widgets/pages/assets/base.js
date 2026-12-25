const data = JSON.parse(document.getElementById("data").textContent);
const app = document.getElementById("app");

function build(node, props, children) {
  for (const [key, value] of Object.entries(props ?? {})) {
    if (value === undefined || value === null || value === false) continue;
    if (key.startsWith("on")) node.addEventListener(key.slice(2), value);
    else if (key === "style") node.style.cssText = value;
    else node.setAttribute(key, value === true ? "" : value);
  }
  node.append(...children.flat().filter(child => child !== undefined && child !== null && child !== false && child !== ""));
  return node;
}

const el = (tag, props, ...children) => build(document.createElement(tag), props, children);
const svg = (tag, props, ...children) => build(document.createElementNS("http://www.w3.org/2000/svg", tag), props, children);
const reply = text => window.solomon?.reply(text);
const lead = () => data.description ? el("p", { class: "lead" }, data.description) : null;

function withUnit(text, unit) {
  if (!unit) return text;
  return unit === "%" || unit === "°" ? text + unit : `${text} ${unit}`;
}

const formats = new Map();

function formatNumber(value, decimals = 2, compact = false) {
  const kind = compact ? "compact" : decimals;
  if (!formats.has(kind)) formats.set(kind, new Intl.NumberFormat(undefined, { maximumFractionDigits: compact ? 1 : decimals, notation: compact ? "compact" : "standard" }));
  return formats.get(kind).format(value);
}

function frame(html, css, title) {
  const style = getComputedStyle(document.documentElement);
  const tokens = ["canvas", "surface", "surface-raised", "border", "text", "text-muted", "accent", "accent-contrast", "danger", "success"]
    .map(name => `--color-${name}:${style.getPropertyValue(`--color-${name}`)}`).join(";");
  const theme = `:root{color-scheme:dark;${tokens}}body{margin:0;background:var(--color-canvas);color:var(--color-text);font:14px/1.5 Geist,system-ui,sans-serif}`;
  const bridge = "const send=()=>parent.postMessage({frameHeight:Math.ceil(document.documentElement.getBoundingClientRect().height)},'*');new ResizeObserver(send).observe(document.documentElement);addEventListener('load',send);addEventListener('submit',e=>e.preventDefault());addEventListener('click',e=>{if(e.target instanceof Element&&e.target.closest('a[href]'))e.preventDefault()});";
  const node = el("iframe", { class: "frame", title, sandbox: "allow-scripts allow-forms", style: "height:120px" });
  node.srcdoc = `<!doctype html><meta charset="utf-8"><meta name="viewport" content="width=device-width"><style>${theme}</style><style>${css ?? ""}</style><script>${bridge}<\/script>${html}`;
  addEventListener("message", event => {
    if (event.source !== node.contentWindow || !(event.data?.frameHeight > 0)) return;
    node.style.height = `${event.data.frameHeight}px`;
    node.dispatchEvent(new Event("resized"));
  });
  return node;
}
