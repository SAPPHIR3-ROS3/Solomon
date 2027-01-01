import { drawEdgePath, readEdgePath, simplify, type Point } from "./edgePath";

type Axis = keyof Point;
type Box = Point & { width: number; height: number };
type Node = Box & { radius: number };
type Edge = { path: Element; markers: Element[]; label?: Box; points: Point[] };
type End = { edge: Edge; last: boolean };
type Side = { node: Node; axis: Axis; outward: number; ends: End[] };

const preferredGap = 16;
const closestGap = 5.5;
const sideMargin = 4;
const markerReach = 14;
const joinDistance = 14;
const touching = 0.5;
const clearance = 4;
const headWidth = 9;
const smallestHead = 0.55;

export function separateMergedEnds(svg: Document) {
  const nodes = [...svg.querySelectorAll("g.nodes g.node[transform]")].flatMap(node => readNode(node) ?? []);
  const labels = new Map([...svg.querySelectorAll(".edgeLabels .edgeLabel[data-id]")].flatMap(label => {
    const box = label.querySelector("rect");
    return box ? [[label.getAttribute("data-id"), readBox(box)] as const] : [];
  }));
  const edges = [...svg.querySelectorAll(".edgePaths > g[data-id]")].flatMap(group => {
    const path = group.querySelector(":scope > path:not(.marker)");
    const points = readEdgePath(path?.getAttribute("d") ?? "");
    return path && points ? [{ path, points, markers: [...group.querySelectorAll(":scope > .marker")], label: labels.get(group.getAttribute("data-id")) }] : [];
  });
  for (const side of collectSides(edges, nodes)) spreadSide(side, nodes);
}

function readBox(element: Element): Box {
  const value = (name: string) => Number(element.getAttribute(name));
  return { x: value("x"), y: value("y"), width: value("width"), height: value("height") };
}

function readNode(element: Element): Node | undefined {
  const position = /^translate\((-?[\d.]+)[, ]+(-?[\d.]+)\)$/.exec(element.getAttribute("transform") ?? "");
  const shape = element.querySelector(":scope > rect");
  if (!position || !shape) return undefined;
  const box = readBox(shape);
  return { ...box, x: box.x + Number(position[1]), y: box.y + Number(position[2]), radius: Number(shape.getAttribute("rx")) };
}

function other(axis: Axis): Axis {
  return axis === "x" ? "y" : "x";
}

function length(box: Box, axis: Axis) {
  return axis === "x" ? box.width : box.height;
}

function fromEnd({ edge, last }: End) {
  return last ? [...edge.points].reverse() : edge.points;
}

function collectSides(edges: Edge[], nodes: Node[]) {
  const sides = new Map<string, Side>();
  for (const edge of edges) for (const last of [false, true]) {
    const end = { edge, last };
    const [tip, bend] = fromEnd(end);
    const axis: Axis = Math.abs(tip.y - bend.y) < touching ? "x" : "y";
    const cross = other(axis);
    const outward = Math.sign(bend[axis] - tip[axis]);
    const index = nodes.findIndex(node => {
      if (tip[cross] < node[cross] || tip[cross] > node[cross] + length(node, cross)) return false;
      const gap = (tip[axis] - outline(node, axis, outward, tip[cross])) * outward;
      return gap > -1 && gap < markerReach;
    });
    if (index < 0) continue;
    const key = `${index} ${axis} ${outward}`;
    const side = sides.get(key) ?? { node: nodes[index], axis, outward, ends: [] };
    side.ends.push(end);
    sides.set(key, side);
  }
  return sides.values();
}

function border(node: Box, axis: Axis, outward: number) {
  return node[axis] + (outward > 0 ? length(node, axis) : 0);
}

function outline(node: Node, axis: Axis, outward: number, place: number) {
  const cross = other(axis);
  const depth = Math.max(0, node.radius - Math.min(place - node[cross], node[cross] + length(node, cross) - place));
  return border(node, axis, outward) - outward * (node.radius - Math.sqrt(Math.max(0, node.radius ** 2 - depth ** 2)));
}

function spreadSide(side: Side, nodes: Node[]) {
  const { node, axis, ends } = side;
  const cross = other(axis);
  const place = (end: End) => fromEnd(end)[0][cross];
  const order = new Map(ends.map(end => [end, approach(end, axis)]));
  const sorted = [...ends].sort((a, b) => Math.abs(place(a) - place(b)) >= touching ? place(a) - place(b) : order.get(a)! - order.get(b)!);
  if (!sorted.some((end, index) => index && place(end) - place(sorted[index - 1]) < touching)) return;
  const low = node[cross] + sideMargin;
  const high = node[cross] + length(node, cross) - sideMargin;
  const even = distribute(sorted.length, low, high, new Map());
  const least = Math.min(narrowest(even) / 2, closestGap);
  const pins = new Map<number, number>();
  const pin = (index: number, at: number | undefined) => {
    if (at === undefined || at - low < index * least || high - at < (sorted.length - 1 - index) * least) return;
    if ([...pins].every(([held, where]) => (at - where) * Math.sign(index - held) >= Math.abs(index - held) * least)) pins.set(index, at);
  };
  sorted.forEach((end, index) => pin(index, fixed(end, axis) ? place(end) : undefined));
  sorted.forEach((end, index) => pin(index, pins.has(index) ? undefined : straightened(end, axis)));
  const pinned = distribute(sorted.length, low, high, pins);
  const places = narrowest(pinned) >= least - 0.01 ? pinned : even;
  const scale = round(Math.min(1, Math.max(smallestHead, narrowest(places) / headWidth)));
  const moves = sorted.map((end, index) => ({ end, to: places[index], from: place(end) }));
  for (const { end, to, from } of moves) {
    const tip = { ...fromEnd(end)[0] };
    if (Math.abs(to - from) >= 0.05) moveEnd(end, side, to, nodes);
    resizeHead(end, side, tip, scale);
  }
}

function approach(end: End, axis: Axis) {
  const [tip, bend, next] = fromEnd(end);
  if (!next) return 0;
  const cross = other(axis);
  return Math.sign(next[cross] - bend[cross]) / Math.max(Math.abs(bend[axis] - tip[axis]), 1);
}

function fixed(end: End, axis: Axis) {
  const [tip, bend, next] = fromEnd(end);
  return !next || labelled(end.edge, tip, bend, axis);
}

function straightened(end: End, axis: Axis) {
  const [, , next, after] = fromEnd(end);
  return after && next[other(axis)];
}

function labelled({ label }: Edge, tip: Point, bend: Point, axis: Axis) {
  return Boolean(label && crosses(tip, bend, label, axis, 0));
}

function crosses(a: Point, b: Point, box: Box, axis: Axis, margin: number) {
  const cross = other(axis);
  return Math.max(a[axis], b[axis]) > box[axis] - margin && Math.min(a[axis], b[axis]) < box[axis] + length(box, axis) + margin &&
    a[cross] > box[cross] - margin && a[cross] < box[cross] + length(box, cross) + margin;
}

function narrowest(places: number[]) {
  return Math.min(...places.slice(1).map((place, index) => place - places[index]));
}

function distribute(count: number, low: number, high: number, pins: Map<number, number>) {
  if (!pins.size) {
    const gap = Math.min(preferredGap, (high - low) / (count - 1));
    return Array.from({ length: count }, (_, index) => (low + high) / 2 + (index - (count - 1) / 2) * gap);
  }
  const places = new Array<number>(count);
  const held = [...pins].sort(([a], [b]) => a - b);
  const [firstIndex, first] = held[0];
  const [lastIndex, last] = held.at(-1)!;
  const before = Math.min(preferredGap, (first - low) / Math.max(firstIndex, 1));
  const after = Math.min(preferredGap, (high - last) / Math.max(count - 1 - lastIndex, 1));
  for (let index = 0; index < firstIndex; index++) places[index] = first - (firstIndex - index) * before;
  for (let index = lastIndex + 1; index < count; index++) places[index] = last + (index - lastIndex) * after;
  held.forEach(([index, place], position) => {
    places[index] = place;
    const next = held[position + 1];
    if (next) for (let step = index + 1; step < next[0]; step++) places[step] = place + (next[1] - place) * (step - index) / (next[0] - index);
  });
  return places;
}

function moveEnd(end: End, { node, axis, outward }: Side, to: number, nodes: Node[]) {
  const { edge, last } = end;
  const cross = other(axis);
  const points = fromEnd(end).map(point => ({ ...point }));
  const [tip, bend, next] = points;
  const moved: Point = { ...tip, [cross]: to, [axis]: tip[axis] + outline(node, axis, outward, to) - outline(node, axis, outward, tip[cross]) };
  const shifted: Point = { ...bend, [cross]: to };
  const join = border(node, axis, outward) + outward * joinDistance;
  const keepsRun = !next || labelled(edge, tip, bend, axis) || nodes.some(box => box !== node && crosses(moved, shifted, box, axis, clearance));
  if (keepsRun) {
    if ((bend[axis] - join) * outward < joinDistance / 2) return;
    points.splice(0, 1, moved, { ...moved, [axis]: join }, { ...tip, [axis]: join });
  } else points.splice(0, 2, moved, shifted);
  const route = simplify(points);
  edge.points = last ? route.reverse() : route;
  edge.path.setAttribute("d", drawEdgePath(edge.points));
}

function resizeHead(end: End, { node, axis, outward }: Side, from: Point, scale: number) {
  const { edge, last } = end;
  const cross = other(axis);
  const markers = edge.markers.filter(marker => {
    const at = markerPoint(marker);
    return Math.hypot(at.x - from.x, at.y - from.y) < markerReach;
  });
  if (!markers.length) return;
  const tip = edge.points.at(last ? -1 : 0)!;
  const before: Point = { ...from, [axis]: outline(node, axis, outward, from[cross]) };
  const after: Point = { ...tip, [axis]: outline(node, axis, outward, tip[cross]) };
  const shift = { x: round(after.x - before.x * scale), y: round(after.y - before.y * scale) };
  for (const marker of markers) marker.setAttribute("transform", `translate(${shift.x},${shift.y}) scale(${scale})`);
  tip[axis] = after[axis] + (from[axis] - before[axis]) * scale;
  edge.path.setAttribute("d", drawEdgePath(edge.points));
}

function markerPoint(marker: Element): Point {
  const [x, y] = marker.localName === "path" ? (marker.getAttribute("d")?.match(/-?\d*\.?\d+/g) ?? []).map(Number) :
    [Number(marker.getAttribute("cx")), Number(marker.getAttribute("cy"))];
  return { x, y };
}

function round(value: number) {
  return Math.round(value * 100) / 100;
}
