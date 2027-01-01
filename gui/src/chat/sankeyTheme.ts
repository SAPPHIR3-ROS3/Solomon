import { chartPalette } from "./chartTheme";
import { assignSankeyPaints, sankeyNeighbours, type SankeyNode, type SankeyPaint } from "./sankeyPaints";

const extraColors = ["#e8772e", "#7d55c7", "#4fd6d2", "#d85fa8"];
const svgNamespace = "http://www.w3.org/2000/svg";

export function themeSankey(svg: string) {
  const { series, text } = chartPalette();
  const documentSVG = new DOMParser().parseFromString(svg, "image/svg+xml");
  const rects = [...documentSVG.querySelectorAll(".nodes .node rect")];
  const nodes = rects.map(readNode);
  const originals = rects.map(rect => rect.getAttribute("fill") || "");
  const links = [...documentSVG.querySelectorAll(".links path")].flatMap(path => {
    const points = (path.getAttribute("d")?.match(/-?\d+(?:\.\d+)?(?:e-?\d+)?/gi) ?? []).map(Number);
    if (points.length < 4) return [];
    const source = nodeAt(nodes, "right", points[0], points[1]);
    const target = nodeAt(nodes, "left", points[points.length - 2], points[points.length - 1]);
    return source < 0 || target < 0 ? [] : [{ path, source, target }];
  });
  const paints = assignSankeyPaints(sankeyNeighbours(nodes, links), [...series, ...extraColors]);
  const fills = applyPaints(documentSVG, paints);
  rects.forEach((rect, index) => rect.setAttribute("fill", fills[index]));
  for (const { path, source, target } of links) {
    const stroke = path.getAttribute("stroke") || "";
    if (stroke.startsWith("url(") || stroke === originals[target]) path.setAttribute("stroke", fills[target]);
    else if (stroke === originals[source]) path.setAttribute("stroke", fills[source]);
  }
  documentSVG.querySelectorAll(".links linearGradient, style[data-solomon-sankey-theme]").forEach(element => element.remove());
  documentSVG.querySelectorAll(".node-labels").forEach(labels => labels.parentNode?.appendChild(labels));
  const style = documentSVG.createElementNS(svgNamespace, "style");
  style.setAttribute("data-solomon-sankey-theme", "2");
  style.textContent = `
    .links .link { mix-blend-mode: normal !important; stroke-opacity: .5 !important; }
    .links { stroke-opacity: 1 !important; }
    .node-labels text { fill: ${text} !important; }
  `;
  documentSVG.documentElement.appendChild(style);
  return new XMLSerializer().serializeToString(documentSVG.documentElement);
}

function readNode(rect: Element): SankeyNode {
  const [x = 0, y = 0] = (rect.parentElement?.getAttribute("transform")?.match(/-?\d+(?:\.\d+)?(?:e-?\d+)?/gi) ?? []).map(Number);
  return { left: x, right: x + Number(rect.getAttribute("width")), top: y, bottom: y + Number(rect.getAttribute("height")) };
}

function nodeAt(nodes: SankeyNode[], side: "left" | "right", x: number, y: number) {
  return nodes.findIndex(node => Math.abs(node[side] - x) < 1 && y >= node.top - 1 && y <= node.bottom + 1);
}

function applyPaints(documentSVG: Document, paints: SankeyPaint[]) {
  const root = documentSVG.documentElement;
  const definitions = documentSVG.createElementNS(svgNamespace, "defs");
  const fills = paints.map(({ base, stripe }, index) => {
    if (!stripe) return base;
    const pattern = documentSVG.createElementNS(svgNamespace, "pattern");
    const id = `${root.id || "sankey"}-stripes-${index}`;
    for (const [name, value] of Object.entries({ id, width: "16", height: "16", patternUnits: "userSpaceOnUse", patternTransform: "rotate(45)" })) pattern.setAttribute(name, value);
    for (const [width, fill] of [["16", base], ["5", stripe]]) {
      const band = documentSVG.createElementNS(svgNamespace, "rect");
      for (const [name, value] of Object.entries({ width, height: "16", fill })) band.setAttribute(name, value);
      pattern.appendChild(band);
    }
    definitions.appendChild(pattern);
    return `url(#${id})`;
  });
  if (definitions.childNodes.length) root.insertBefore(definitions, root.firstChild);
  return fills;
}
