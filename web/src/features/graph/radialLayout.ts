/**
 * Deterministic radial layout for the context graph.
 *
 * The main context sits at the center. Its sections sit on a ring in order,
 * starting at the top and going clockwise; each gets an angular slice
 * proportional to its item count, with a minimum. Items fan out on concentric
 * arcs inside their section's slice, ordered by capability, then ID, with
 * ghosts last.
 *
 * Nodes never overlap, by construction:
 * - Within a slice, neighbours on an arc are one chord apart, and the chord is
 *   the largest distance two nodes need along any tangent inside the slice.
 *   Two equal boxes displaced by d at angle φ are clear when
 *   |d·cos φ| ≥ width or |d·sin φ| ≥ height, and the chord between two points
 *   on a circle runs along the tangent at their midpoint.
 * - Every slice keeps half a diagonal's chord free at both edges, so nodes in
 *   different slices are at least one diagonal apart.
 * - Arcs are one diagonal apart.
 * - The section ring and the first arc are the smallest radii at which an
 *   exact box test finds no overlap with the center and the sections.
 * All sizes include the gap, so nodes also keep that clearance.
 */

export interface Size {
  width: number;
  height: number;
}

export interface RadialGeometry {
  center: Size;
  section: Size;
  item: Size;
  /** Minimum clearance between any two nodes. */
  gap: number;
  /** The share of an even slice that every section keeps, even when empty. */
  minSliceShare: number;
  padding: number;
  /** Increment of the radius searches, in pixels. */
  searchStep: number;
}

export const radialGeometry: RadialGeometry = {
  center: { width: 196, height: 104 },
  section: { width: 140, height: 52 },
  item: { width: 148, height: 48 },
  gap: 10,
  minSliceShare: 0.7,
  padding: 40,
  searchStep: 4,
};

export interface RadialSectionInput {
  id: string;
}

export interface RadialItemInput {
  id: string;
  section: string;
  capability: string;
  ghost: boolean;
}

export interface Point {
  x: number;
  y: number;
}

/** A node's box: x and y are its top-left corner. */
export interface Box {
  x: number;
  y: number;
  width: number;
  height: number;
}

export interface PlacedSection extends Box {
  id: string;
  /** The slice, in radians clockwise from the top. */
  start: number;
  end: number;
  angle: number;
}

export interface PlacedItem extends Box {
  id: string;
  section: string;
  /** 0 for the innermost arc. */
  ring: number;
  angle: number;
}

export interface RadialLayout {
  center: Box;
  /** The center point of the main-context node. */
  origin: Point;
  sections: Map<string, PlacedSection>;
  items: Map<string, PlacedItem>;
  width: number;
  height: number;
  geometry: RadialGeometry;
}

const TAU = 2 * Math.PI;
const MAX_RINGS = 400;
const MAX_SEARCH = 2000;

const diagonal = (s: Size, gap: number) => Math.hypot(s.width + gap, s.height + gap);

/** The angle whose chord at radius r is d; Infinity when no chord is that long. */
export function chordAngle(d: number, r: number): number {
  return d >= 2 * r ? Infinity : 2 * Math.asin(d / (2 * r));
}

/** Position on a circle, clockwise from the top. */
function polar(r: number, angle: number): Point {
  return { x: r * Math.sin(angle), y: -r * Math.cos(angle) };
}

function boxAround(p: Point, s: Size): Box {
  return { x: p.x - s.width / 2, y: p.y - s.height / 2, width: s.width, height: s.height };
}

/** True when the boxes are closer than gap on both axes. */
export function overlaps(a: Box, b: Box, gap = 0): boolean {
  return a.x < b.x + b.width + gap && b.x < a.x + a.width + gap && a.y < b.y + b.height + gap && b.y < a.y + a.height + gap;
}

/**
 * Splits the circle into slices proportional to counts. Every slice gets at
 * least minSlice; the rest is shared by the larger sections.
 */
export function allocateSlices(counts: number[], minSlice: number): number[] {
  const n = counts.length;
  if (n === 0) return [];
  const min = Math.min(minSlice, TAU / n);
  const fixed = counts.map(() => false);
  const slices = counts.map(() => 0);
  for (;;) {
    const free = counts.map((_, i) => i).filter((i) => !fixed[i]);
    const freeAngle = TAU - (n - free.length) * min;
    const freeCount = free.reduce((sum, i) => sum + counts[i]!, 0);
    let changed = false;
    for (const i of free) {
      slices[i] = freeCount > 0 ? (freeAngle * counts[i]!) / freeCount : freeAngle / free.length;
      if (slices[i]! < min) {
        fixed[i] = true;
        changed = true;
      }
    }
    if (!changed) break;
  }
  return slices.map((s, i) => (fixed[i] ? min : s));
}

/** The distance two equal boxes need when displaced along the tangent at angle. */
function tangentialNeed(angle: number, w: number, h: number): number {
  const c = Math.abs(Math.cos(angle));
  const s = Math.abs(Math.sin(angle));
  return Math.min(c > 1e-12 ? w / c : Infinity, s > 1e-12 ? h / s : Infinity);
}

/**
 * The largest tangential need inside [start, end]. The need peaks at the
 * diagonal where width/|cos| = height/|sin|; between peaks it only falls,
 * rises, or falls then rises, so otherwise the largest need is at an edge.
 */
export function sliceSpacing(start: number, end: number, w: number, h: number): number {
  const c = Math.atan2(h, w);
  const peaks = [c, Math.PI - c, Math.PI + c, TAU - c];
  if (peaks.some((p) => p > start && p < end)) return Math.hypot(w, h);
  return Math.max(tangentialNeed(start, w, h), tangentialNeed(end, w, h));
}

/** Angles of the nodes one arc holds in a slice, centered in the slice. */
function arcSlots(start: number, end: number, r: number, spacing: number, edgeSpacing: number): number[] {
  const step = chordAngle(spacing, r);
  const margin = chordAngle(edgeSpacing, r) / 2;
  const usable = end - start - 2 * margin;
  if (!(usable >= 0)) return [];
  // Keep every pair within half a turn, where the chord still grows with the angle.
  let n = Number.isFinite(step) && step > 0 ? Math.floor(usable / step + 1e-9) + 1 : 1;
  if (Number.isFinite(step) && step > 0) n = Math.min(n, Math.floor(Math.PI / step + 1e-9) + 1);
  const first = start + margin + (usable - (n - 1) * step) / 2;
  return Array.from({ length: n }, (_, k) => first + k * step);
}

interface Slice {
  id: string;
  start: number;
  end: number;
  spacing: number;
  items: RadialItemInput[];
}

/** Places every slice's items on arcs from innerRadius outward. Positions are relative to the origin. */
function placeItems(slices: Slice[], innerRadius: number, ringStep: number, edgeSpacing: number, g: RadialGeometry) {
  const placed: PlacedItem[] = [];
  for (const slice of slices) {
    let next = 0;
    for (let ring = 0; next < slice.items.length && ring < MAX_RINGS; ring++) {
      const r = innerRadius + ring * ringStep;
      for (const angle of arcSlots(slice.start, slice.end, r, slice.spacing, edgeSpacing)) {
        const item = slice.items[next];
        if (!item) break;
        placed.push({ id: item.id, section: slice.id, ring, angle, ...boxAround(polar(r, angle), g.item) });
        next++;
      }
    }
  }
  return placed;
}

/** The smallest radius in [from, to] for which ok holds, else to. */
function searchRadius(from: number, to: number, step: number, ok: (r: number) => boolean): number {
  let r = from;
  for (let i = 0; r < to && i < MAX_SEARCH; i++, r += step) {
    if (ok(r)) return r;
  }
  return Math.max(from, to);
}

export function radialLayout(
  sections: RadialSectionInput[],
  items: RadialItemInput[],
  capabilityOrder: string[],
  g: RadialGeometry = radialGeometry,
): RadialLayout {
  const capRank = new Map(capabilityOrder.map((c, i) => [c, i]));
  const rank = (cap: string) => (cap === '' ? -1 : (capRank.get(cap) ?? capabilityOrder.length));
  const known = new Set(sections.map((s) => s.id));
  const bySection = new Map<string, RadialItemInput[]>(sections.map((s) => [s.id, []]));
  for (const it of items) if (known.has(it.section)) bySection.get(it.section)!.push(it);
  for (const list of bySection.values()) {
    list.sort((a, b) => Number(a.ghost) - Number(b.ghost) || rank(a.capability) - rank(b.capability) || compare(a.id, b.id));
  }

  const W = g.item.width + g.gap;
  const H = g.item.height + g.gap;
  const itemDiagonal = diagonal(g.item, g.gap);
  const widths = allocateSlices(
    sections.map((s) => bySection.get(s.id)!.length),
    (g.minSliceShare * TAU) / Math.max(1, sections.length),
  );
  const slices: Slice[] = [];
  let cursor = 0;
  sections.forEach((s, i) => {
    const start = cursor;
    const end = i === sections.length - 1 ? TAU : cursor + widths[i]!;
    slices.push({ id: s.id, start, end, spacing: sliceSpacing(start, end, W, H), items: bySection.get(s.id)! });
    cursor = end;
  });

  const centerBox = boxAround({ x: 0, y: 0 }, g.center);
  const mids = slices.map((s) => (s.start + s.end) / 2);
  const sectionBoxes = (r: number) => mids.map((a) => boxAround(polar(r, a), g.section));

  // The section ring: the smallest radius at which sections clear the center and each other.
  const sectionDiagonal = diagonal(g.section, g.gap);
  // Neighbouring sections are the closest pair: their angle apart is half of both slices.
  const width = (s: Slice) => s.end - s.start;
  const closest = Math.min(...slices.map((s, i) => (width(s) + width(slices[(i + 1) % slices.length]!)) / 2));
  const sectionSafe = Math.max(
    (diagonal(g.center, g.gap) + sectionDiagonal) / 2,
    slices.length > 1 ? sectionDiagonal / (2 * Math.sin(Math.min(closest, Math.PI) / 2)) : 0,
  );
  const sectionRadius = searchRadius((g.center.height + g.section.height) / 2 + g.gap, sectionSafe, g.searchStep, (r) => {
    const boxes = sectionBoxes(r);
    return boxes.every((b, i) => !overlaps(b, centerBox, g.gap) && boxes.slice(i + 1).every((o) => !overlaps(b, o, g.gap)));
  });
  const sectionsPlaced = sectionBoxes(sectionRadius);

  // The first arc: the smallest radius at which no item touches the center or a section.
  const itemSafe = sectionRadius + (sectionDiagonal + itemDiagonal) / 2;
  const innerRadius = searchRadius(sectionRadius + (g.section.height + g.item.height) / 2 + g.gap, itemSafe, g.searchStep, (r) =>
    placeItems(slices, r, itemDiagonal, itemDiagonal, g).every(
      (it) => !overlaps(it, centerBox, g.gap) && sectionsPlaced.every((s) => !overlaps(it, s, g.gap)),
    ),
  );
  const placed = placeItems(slices, innerRadius, itemDiagonal, itemDiagonal, g);

  // Shift everything so the top-left node corner sits at the padding.
  const all: Box[] = [centerBox, ...sectionsPlaced, ...placed];
  const minX = Math.min(...all.map((b) => b.x));
  const minY = Math.min(...all.map((b) => b.y));
  const maxX = Math.max(...all.map((b) => b.x + b.width));
  const maxY = Math.max(...all.map((b) => b.y + b.height));
  const dx = g.padding - minX;
  const dy = g.padding - minY;
  const shift = <T extends Box>(b: T): T => ({ ...b, x: b.x + dx, y: b.y + dy });

  return {
    center: shift(centerBox),
    origin: { x: dx, y: dy },
    sections: new Map(
      slices.map((s, i) => [s.id, shift({ id: s.id, start: s.start, end: s.end, angle: mids[i]!, ...sectionsPlaced[i]! })]),
    ),
    items: new Map(placed.map((it) => [it.id, shift(it)])),
    width: maxX - minX + 2 * g.padding,
    height: maxY - minY + 2 * g.padding,
    geometry: g,
  };
}

function compare(a: string, b: string): number {
  return a < b ? -1 : a > b ? 1 : 0;
}

export function centerOf(b: Box): Point {
  return { x: b.x + b.width / 2, y: b.y + b.height / 2 };
}

/** Where the ray from the box's center toward p crosses the box's border. */
export function borderPoint(b: Box, p: Point): Point {
  const c = centerOf(b);
  const dx = p.x - c.x;
  const dy = p.y - c.y;
  if (dx === 0 && dy === 0) return c;
  const s = Math.min(dx !== 0 ? b.width / 2 / Math.abs(dx) : Infinity, dy !== 0 ? b.height / 2 / Math.abs(dy) : Infinity);
  return { x: c.x + dx * s, y: c.y + dy * s };
}

/**
 * A relationship curve from the dependent item to the item it builds on,
 * bent toward the center so it does not cut through the arcs. It starts and
 * ends on the node borders, so an arrowhead at the end stays visible.
 */
export function relationPath(from: Box, to: Box, origin: Point, bend = 0.4): string {
  const a = centerOf(from);
  const b = centerOf(to);
  const ctrl = { x: (a.x + b.x) / 2, y: (a.y + b.y) / 2 };
  ctrl.x += (origin.x - ctrl.x) * bend;
  ctrl.y += (origin.y - ctrl.y) * bend;
  const start = borderPoint(from, ctrl);
  const end = borderPoint(to, ctrl);
  return `M ${round(start.x)} ${round(start.y)} Q ${round(ctrl.x)} ${round(ctrl.y)} ${round(end.x)} ${round(end.y)}`;
}

/** A straight line between two node centers, drawn under the nodes. */
export function spokePath(from: Box, to: Box): string {
  const a = centerOf(from);
  const b = centerOf(to);
  return `M ${round(a.x)} ${round(a.y)} L ${round(b.x)} ${round(b.y)}`;
}

const round = (n: number) => Math.round(n * 10) / 10;
