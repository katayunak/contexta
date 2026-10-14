import type { LinkView as Link } from '../../../api/types';

/**
 * Deterministic layered layout for the context map.
 *
 * Every relation points from a dependent item to the item it builds on, so
 * items are placed in columns by dependency depth: items that build on
 * nothing sit in the leftmost column, and each item sits one column to the
 * right of the deepest item it builds on. Rows inside a column are ordered to
 * reduce edge crossings, grouped by capability as a tie-breaker.
 */

export interface MapNodeInput {
  id: string;
  capability: string;
}

export interface Geometry {
  nodeWidth: number;
  nodeHeight: number;
  rowGap: number;
  minColumnGap: number;
  maxColumnGap: number;
  padding: number;
}

export const defaultGeometry: Geometry = {
  nodeWidth: 156,
  nodeHeight: 60,
  rowGap: 14,
  minColumnGap: 44,
  maxColumnGap: 120,
  padding: 24,
};

export interface PlacedNode {
  id: string;
  x: number;
  y: number;
  column: number;
}

export interface PlacedEdge {
  key: string;
  link: Link;
  path: string;
}

export interface MapLayout {
  nodes: Map<string, PlacedNode>;
  edges: PlacedEdge[];
  width: number;
  height: number;
  geometry: Geometry;
}

export const linkKey = (l: Link) => `${l.from}|${l.type}|${l.to}`;

/** Longest-path depth of every node. Cycles are broken rather than looping. */
export function assignColumns(ids: string[], links: Link[]): Map<string, number> {
  const upstream = new Map<string, string[]>(ids.map((id) => [id, []]));
  for (const l of links) upstream.get(l.from)?.push(l.to);

  const depth = new Map<string, number>();
  const visiting = new Set<string>();
  const visit = (id: string): number => {
    const known = depth.get(id);
    if (known !== undefined) return known;
    if (visiting.has(id)) return -1; // cycle: ignore this edge
    visiting.add(id);
    let d = 0;
    for (const target of upstream.get(id) ?? []) d = Math.max(d, visit(target) + 1);
    visiting.delete(id);
    depth.set(id, d);
    return d;
  };
  ids.forEach(visit);
  return depth;
}

/** Orders rows within columns using alternating barycenter sweeps. */
export function orderColumns(columns: string[][], links: Link[], rank: (id: string) => number): string[][] {
  const upstream = new Map<string, string[]>();
  const downstream = new Map<string, string[]>();
  for (const l of links) {
    upstream.set(l.from, [...(upstream.get(l.from) ?? []), l.to]);
    downstream.set(l.to, [...(downstream.get(l.to) ?? []), l.from]);
  }

  const ordered = columns.map((col) => [...col].sort((a, b) => rank(a) - rank(b) || a.localeCompare(b)));
  const position = new Map<string, number>();
  const record = (col: string[]) => col.forEach((id, i) => position.set(id, (i + 0.5) / col.length));
  ordered.forEach(record);

  const sweep = (col: string[], neighbours: Map<string, string[]>) => {
    const score = new Map<string, number>();
    for (const id of col) {
      const placed = (neighbours.get(id) ?? []).filter((n) => position.has(n));
      score.set(
        id,
        placed.length ? placed.reduce((sum, n) => sum + position.get(n)!, 0) / placed.length : position.get(id)!,
      );
    }
    col.sort((a, b) => score.get(a)! - score.get(b)! || rank(a) - rank(b) || a.localeCompare(b));
    record(col);
  };

  for (let pass = 0; pass < 4; pass++) {
    if (pass % 2 === 0) {
      for (let c = 1; c < ordered.length; c++) sweep(ordered[c]!, upstream);
    } else {
      for (let c = ordered.length - 2; c >= 0; c--) sweep(ordered[c]!, downstream);
    }
  }
  return ordered;
}

export function layoutContextMap(
  nodes: MapNodeInput[],
  links: Link[],
  availableWidth: number,
  capabilityOrder: string[],
  g: Geometry = defaultGeometry,
): MapLayout {
  const ids = nodes.map((n) => n.id);
  const known = new Set(ids);
  const usable = links.filter((l) => known.has(l.from) && known.has(l.to) && l.from !== l.to);

  const depth = assignColumns(ids, usable);
  const columnCount = ids.length ? Math.max(...ids.map((id) => depth.get(id)!)) + 1 : 1;
  const columns: string[][] = Array.from({ length: columnCount }, () => []);
  for (const id of ids) columns[depth.get(id)!]!.push(id);

  const capabilityRank = new Map(capabilityOrder.map((c, i) => [c, i]));
  const capabilityOf = new Map(nodes.map((n) => [n.id, n.capability]));
  const rank = (id: string) => capabilityRank.get(capabilityOf.get(id)!) ?? capabilityOrder.length;
  const ordered = orderColumns(columns, usable, rank);

  const maxRows = Math.max(1, ...ordered.map((c) => c.length));
  const contentHeight = maxRows * g.nodeHeight + (maxRows - 1) * g.rowGap;
  const spare = availableWidth - 2 * g.padding - columnCount * g.nodeWidth;
  const columnGap = columnCount > 1 ? clamp(spare / (columnCount - 1), g.minColumnGap, g.maxColumnGap) : 0;
  const naturalWidth = 2 * g.padding + columnCount * g.nodeWidth + (columnCount - 1) * columnGap;
  const offsetX = Math.max(0, (availableWidth - naturalWidth) / 2);

  const placed = new Map<string, PlacedNode>();
  ordered.forEach((col, c) => {
    const colHeight = col.length * g.nodeHeight + (col.length - 1) * g.rowGap;
    const top = g.padding + (contentHeight - colHeight) / 2;
    col.forEach((id, r) => {
      placed.set(id, {
        id,
        column: c,
        x: offsetX + g.padding + c * (g.nodeWidth + columnGap),
        y: top + r * (g.nodeHeight + g.rowGap),
      });
    });
  });

  return {
    nodes: placed,
    edges: routeEdges(usable, placed, g),
    width: Math.max(naturalWidth, availableWidth),
    height: contentHeight + 2 * g.padding,
    geometry: g,
  };
}

/**
 * Draws each link from the right side of the item being built on to the left
 * side of the dependent item. When several links meet a node side, their
 * ports are spread vertically in the order of their other ends.
 */
function routeEdges(links: Link[], placed: Map<string, PlacedNode>, g: Geometry): PlacedEdge[] {
  const centerY = (id: string) => placed.get(id)!.y + g.nodeHeight / 2;

  const portIndex = (groupBy: (l: Link) => string, otherEnd: (l: Link) => string) => {
    const groups = new Map<string, Link[]>();
    for (const l of links) groups.set(groupBy(l), [...(groups.get(groupBy(l)) ?? []), l]);
    const index = new Map<string, { i: number; n: number }>();
    for (const group of groups.values()) {
      group
        .sort((a, b) => centerY(otherEnd(a)) - centerY(otherEnd(b)) || linkKey(a).localeCompare(linkKey(b)))
        .forEach((l, i) => index.set(linkKey(l), { i, n: group.length }));
    }
    return index;
  };
  const exits = portIndex(
    (l) => l.to,
    (l) => l.from,
  );
  const entries = portIndex(
    (l) => l.from,
    (l) => l.to,
  );

  const portY = (node: PlacedNode, slot: { i: number; n: number }) => {
    if (slot.n === 1) return node.y + g.nodeHeight / 2;
    const span = g.nodeHeight * 0.5;
    return node.y + (g.nodeHeight - span) / 2 + (span * slot.i) / (slot.n - 1);
  };

  return links.map((l) => {
    const upstream = placed.get(l.to)!;
    const dependent = placed.get(l.from)!;
    const x1 = upstream.x + g.nodeWidth;
    const y1 = portY(upstream, exits.get(linkKey(l))!);
    const x2 = dependent.x;
    const y2 = portY(dependent, entries.get(linkKey(l))!);
    const dx = Math.max(28, Math.abs(x2 - x1) / 2);
    return {
      key: linkKey(l),
      link: l,
      path: `M ${x1} ${y1} C ${x1 + dx} ${y1}, ${x2 - dx} ${y2}, ${x2} ${y2}`,
    };
  });
}

function clamp(value: number, min: number, max: number): number {
  return Math.min(max, Math.max(min, value));
}

/** IDs of the item and everything directly linked to it. */
export function neighbourhood(id: string, links: Link[]): Set<string> {
  const ids = new Set([id]);
  for (const l of links) {
    if (l.from === id) ids.add(l.to);
    if (l.to === id) ids.add(l.from);
  }
  return ids;
}
