export type SankeyPaint = { base: string; stripe?: string };
export type SankeyNode = { left: number; right: number; top: number; bottom: number };
export type SankeyLink = { source: number; target: number };

export function sankeyNeighbours(nodes: SankeyNode[], links: SankeyLink[]) {
  const neighbours = nodes.map(() => new Set<number>());
  const connect = (a: number, b: number) => {
    if (a === b) return;
    neighbours[a].add(b);
    neighbours[b].add(a);
  };
  for (const { source, target } of links) {
    connect(source, target);
    for (const other of links) {
      if (other.source === source) connect(target, other.target);
      if (other.target === target) connect(source, other.source);
    }
  }
  const columns = new Map<number, number[]>();
  nodes.forEach((node, index) => {
    const column = Math.round(node.left);
    columns.set(column, [...columns.get(column) ?? [], index]);
  });
  for (const column of columns.values()) {
    column.sort((a, b) => nodes[a].top - nodes[b].top);
    column.slice(1).forEach((node, index) => connect(column[index], node));
  }
  return neighbours;
}

export function assignSankeyPaints(neighbours: Set<number>[], palette: string[]) {
  const colors = [...new Set(palette)];
  const variants: SankeyPaint[] = colors.flatMap(base => colors.filter(stripe => stripe !== base).map(stripe => ({ base, stripe })));
  const paints: SankeyPaint[] = [];
  neighbours.forEach((around, index) => {
    if (index < colors.length || !variants.length) {
      paints.push({ base: colors[index % colors.length] });
      return;
    }
    const near = [...around].flatMap(neighbour => paints[neighbour] ?? []);
    const count = (items: SankeyPaint[], matches: (paint: SankeyPaint) => boolean) => items.filter(matches).length;
    const cost = ({ base, stripe }: SankeyPaint) => [
      count(paints, paint => paint.base === base && paint.stripe === stripe),
      count(near, paint => paint.base === base),
      count(paints, paint => paint.base === stripe && paint.stripe === base),
      count(near, paint => paint.base === stripe || paint.stripe === base || paint.stripe === stripe),
      count(paints, paint => paint.base === base),
      count(paints, paint => paint.stripe === stripe),
    ];
    paints.push(variants.map(variant => ({ variant, cost: cost(variant) })).reduce((best, next) => lower(next.cost, best.cost) ? next : best).variant);
  });
  return paints;
}

function lower(a: number[], b: number[]) {
  const index = a.findIndex((value, position) => value !== b[position]);
  return index >= 0 && a[index] < b[index];
}
