const maxDepth = 16;

export function svgVariables(root: Element) {
  const values = new Map<string, string>();
  for (const [name, value] of declarations(root.getAttribute("style") ?? "")) values.set(name, value);
  const resolve = (value: string, depth = 0): string => {
    const start = value.indexOf("var(");
    if (start < 0 || depth > maxDepth) return value;
    const end = closing(value, start + 3);
    if (end < 0) return value;
    const inner = value.slice(start + 4, end);
    const comma = inner.indexOf(",");
    const name = (comma < 0 ? inner : inner.slice(0, comma)).trim();
    const next = values.get(name) ?? (comma < 0 ? undefined : inner.slice(comma + 1).trim());
    if (next === undefined) return value;
    return resolve(value.slice(0, start) + resolve(next, depth + 1) + value.slice(end + 1), depth + 1);
  };
  return resolve;
}

function declarations(style: string) {
  const found: [string, string][] = [];
  for (const part of style.split(";")) {
    const colon = part.indexOf(":");
    const name = part.slice(0, colon).trim();
    if (colon > 0 && name.startsWith("--")) found.push([name, part.slice(colon + 1).trim()]);
  }
  return found;
}

function closing(value: string, open: number) {
  let depth = 0;
  for (let index = open; index < value.length; index++) {
    if (value[index] === "(") depth++;
    else if (value[index] === ")" && --depth === 0) return index;
  }
  return -1;
}
