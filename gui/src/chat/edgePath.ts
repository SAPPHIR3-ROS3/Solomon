const radius = 5;
const epsilon = 0.05;

export type Point = { x: number; y: number };

export function readEdgePath(d: string): Point[] | undefined {
  const points: Point[] = [];
  let current: Point | undefined;
  for (const [, command, body] of d.matchAll(/([a-z])([^a-z]*)/gi)) {
    const values = (body.match(/-?\d*\.?\d+(?:e[-+]?\d+)?/gi) ?? []).map(Number);
    if (command === "M" && !points.length && values.length === 2) {
      current = { x: values[0], y: values[1] };
      points.push(current);
    } else if (command === "L" && current && values.length % 2 === 0) {
      for (let index = 0; index < values.length; index += 2) {
        current = { x: values[index], y: values[index + 1] };
        points.push(current);
      }
    } else if (command === "A" && current && values.length === 7) {
      const end = { x: values[5], y: values[6] };
      const from: Point = points.at(-1) === current ? points.at(-2) ?? current : points.at(-1)!;
      const horizontal = Math.abs(from.y - current.y) < epsilon;
      if (Math.abs(end.x - current.x) < epsilon || Math.abs(end.y - current.y) < epsilon) return undefined;
      const corner: Point = horizontal ? { x: end.x, y: current.y } : { x: current.x, y: end.y };
      if (points.at(-1) === current && points.length > 1) points[points.length - 1] = corner;
      else points.push(corner);
      current = end;
    } else return undefined;
  }
  if (current && points.at(-1) !== current) points.push(current);
  const route = simplify(points);
  return route.length > 1 && route.slice(1).every((point, index) => straight(route[index], point)) ? route : undefined;
}

export function drawEdgePath(route: Point[]) {
  const points = simplify(route);
  return points.map((point, index) => {
    if (!index) return `M${format(point)}`;
    const next = points[index + 1];
    if (!next) return `L${format(point)}`;
    const previous = points[index - 1];
    const turn = Math.min(radius, distance(previous, point) / 2, distance(point, next) / 2);
    const enter = towards(point, previous, turn);
    const leave = towards(point, next, turn);
    const clockwise = (point.x - previous.x) * (next.y - point.y) - (point.y - previous.y) * (next.x - point.x) > 0;
    return `L${format(enter)}A${round(turn)},${round(turn)} 0 0,${clockwise ? 1 : 0} ${format(leave)}`;
  }).join("");
}

export function simplify(points: Point[]) {
  const route: Point[] = [];
  for (const point of points) {
    const last = route.at(-1);
    if (last && distance(last, point) < epsilon) continue;
    const before = route.at(-2);
    if (last && before && (aligned(before, last, point, "x") || aligned(before, last, point, "y"))) route.pop();
    route.push({ ...point });
  }
  return route;
}

function aligned(a: Point, b: Point, c: Point, axis: keyof Point) {
  return Math.abs(a[axis] - b[axis]) < epsilon && Math.abs(b[axis] - c[axis]) < epsilon;
}

function straight(a: Point, b: Point) {
  return Math.abs(a.x - b.x) < epsilon || Math.abs(a.y - b.y) < epsilon;
}

function distance(a: Point, b: Point) {
  return Math.hypot(a.x - b.x, a.y - b.y);
}

function towards(from: Point, to: Point, length: number): Point {
  const ratio = length / distance(from, to);
  return { x: from.x + (to.x - from.x) * ratio, y: from.y + (to.y - from.y) * ratio };
}

function round(value: number) {
  return Math.round(value * 100) / 100;
}

function format({ x, y }: Point) {
  return `${round(x)},${round(y)}`;
}
