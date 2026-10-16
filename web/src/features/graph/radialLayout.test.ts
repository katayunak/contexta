import { describe, expect, it } from 'vitest';
import {
  allocateSlices,
  borderPoint,
  centerOf,
  overlaps,
  radialGeometry,
  radialLayout,
  relationPath,
  type Box,
  type RadialItemInput,
} from './radialLayout';

const sectionIds = ['purpose', 'users', 'scope', 'business_rules', 'capabilities', 'ux', 'engineering', 'backend', 'clients', 'qa_acceptance'];
const sections = sectionIds.map((id) => ({ id }));
const capabilities = ['payments', 'billers', 'duplicates'];

/** A lopsided product: most items in backend and frontend, none in capabilities, a few ghosts. */
function product(count: number): RadialItemInput[] {
  const weights = [2, 1, 1, 6, 0, 3, 9, 30, 25, 12];
  const pool = weights.flatMap((w, i) => Array.from({ length: w }, () => sectionIds[i]!));
  return Array.from({ length: count }, (_, i) => ({
    id: `IT-${String(i + 1).padStart(3, '0')}`,
    section: pool[(i * 7) % pool.length]!,
    capability: i % 5 === 0 ? '' : capabilities[i % capabilities.length]!,
    ghost: i % 11 === 0,
  }));
}

function allBoxes(layout: ReturnType<typeof radialLayout>): { id: string; box: Box }[] {
  return [
    { id: 'center', box: layout.center },
    ...[...layout.sections.values()].map((s) => ({ id: `section:${s.id}`, box: s })),
    ...[...layout.items.values()].map((it) => ({ id: it.id, box: it })),
  ];
}

describe('radialLayout', () => {
  it('is deterministic and ignores input order', () => {
    const items = product(60);
    const a = radialLayout(sections, items, capabilities);
    const b = radialLayout(sections, [...items].reverse(), capabilities);
    expect(b.width).toBe(a.width);
    expect(b.height).toBe(a.height);
    expect([...b.items.entries()].sort()).toEqual([...a.items.entries()].sort());
    expect([...b.sections.entries()]).toEqual([...a.sections.entries()]);
  });

  it('never overlaps nodes, and keeps the gap, at 150 items', () => {
    const items = product(150);
    const layout = radialLayout(sections, items, capabilities);
    expect(layout.items.size).toBe(150);
    const boxes = allBoxes(layout);
    const clashes: string[] = [];
    for (let i = 0; i < boxes.length; i++) {
      for (let j = i + 1; j < boxes.length; j++) {
        if (overlaps(boxes[i]!.box, boxes[j]!.box, radialGeometry.gap - 0.01)) clashes.push(`${boxes[i]!.id} × ${boxes[j]!.id}`);
      }
    }
    expect(clashes).toEqual([]);
    for (const b of boxes) {
      expect(b.box.x).toBeGreaterThanOrEqual(0);
      expect(b.box.y).toBeGreaterThanOrEqual(0);
      expect(b.box.x + b.box.width).toBeLessThanOrEqual(layout.width);
      expect(b.box.y + b.box.height).toBeLessThanOrEqual(layout.height);
    }
  });

  it('never overlaps nodes when one section holds nearly everything', () => {
    const items = Array.from({ length: 120 }, (_, i) => ({ id: `API-${String(i).padStart(3, '0')}`, section: i < 115 ? 'backend' : 'purpose', capability: '', ghost: false }));
    const boxes = allBoxes(radialLayout(sections, items, []));
    for (let i = 0; i < boxes.length; i++) {
      for (let j = i + 1; j < boxes.length; j++) {
        expect(overlaps(boxes[i]!.box, boxes[j]!.box), `${boxes[i]!.id} × ${boxes[j]!.id}`).toBe(false);
      }
    }
  });

  it('places sections clockwise from the top, each item inside its section slice', () => {
    const layout = radialLayout(sections, product(40), capabilities);
    const placed = sectionIds.map((id) => layout.sections.get(id)!);
    placed.forEach((s, i) => {
      if (i > 0) expect(s.angle).toBeGreaterThan(placed[i - 1]!.angle);
      expect(s.start).toBeLessThan(s.end);
    });
    expect(placed[0]!.start).toBe(0);
    expect(placed.at(-1)!.end).toBeCloseTo(2 * Math.PI);
    expect(centerOf(placed[0]!).y).toBeLessThan(layout.origin.y); // the first section is above the center
    for (const it of layout.items.values()) {
      const s = layout.sections.get(it.section)!;
      expect(it.angle).toBeGreaterThanOrEqual(s.start);
      expect(it.angle).toBeLessThanOrEqual(s.end);
    }
  });

  it('gives crowded sections more room and empty ones the minimum', () => {
    const layout = radialLayout(sections, product(100), capabilities);
    const width = (id: string) => layout.sections.get(id)!.end - layout.sections.get(id)!.start;
    expect(width('backend')).toBeGreaterThan(width('purpose'));
    expect(width('capabilities')).toBeCloseTo((radialGeometry.minSliceShare * 2 * Math.PI) / 10);
  });

  it('orders items by capability, then ID, with ghosts last', () => {
    const items: RadialItemInput[] = [
      { id: 'API-003', section: 'backend', capability: 'payments', ghost: false },
      { id: 'API-001', section: 'backend', capability: 'billers', ghost: false },
      { id: 'API-002', section: 'backend', capability: 'payments', ghost: false },
      { id: 'ARCH-001', section: 'backend', capability: '', ghost: false },
      { id: 'API-000', section: 'backend', capability: '', ghost: true },
    ];
    const layout = radialLayout(sections, items, ['payments', 'billers']);
    const order = [...layout.items.values()]
      .sort((a, b) => a.ring - b.ring || a.angle - b.angle)
      .map((it) => it.id);
    expect(order).toEqual(['ARCH-001', 'API-002', 'API-003', 'API-001', 'API-000']);
  });

  it('lays out a product without items', () => {
    const layout = radialLayout(sections, [], []);
    expect(layout.items.size).toBe(0);
    expect(layout.sections.size).toBe(10);
    expect(layout.width).toBeGreaterThan(radialGeometry.center.width);
  });
});

describe('allocateSlices', () => {
  it('shares the circle by count with a minimum per slice', () => {
    const slices = allocateSlices([0, 1, 9], 1);
    expect(slices.reduce((a, b) => a + b, 0)).toBeCloseTo(2 * Math.PI);
    expect(slices[0]).toBe(1);
    expect(slices[1]).toBe(1);
    expect(slices[2]).toBeCloseTo(2 * Math.PI - 2);
    expect(allocateSlices([0, 0], 1)).toEqual([Math.PI, Math.PI]);
  });
});

describe('relation paths', () => {
  it('start and end on the node borders', () => {
    const from: Box = { x: 0, y: 0, width: 100, height: 40 };
    const to: Box = { x: 300, y: 200, width: 100, height: 40 };
    const end = borderPoint(to, { x: 0, y: 220 });
    expect(end.x).toBeCloseTo(300);
    expect(end.y).toBeCloseTo(220);
    const path = relationPath(from, to, { x: 200, y: 400 });
    const [, sx, sy, , , , ex, ey] = path.split(' ');
    const onBorder = (b: Box, x: number, y: number) =>
      (Math.abs(x - b.x) < 0.11 || Math.abs(x - b.x - b.width) < 0.11 || Math.abs(y - b.y) < 0.11 || Math.abs(y - b.y - b.height) < 0.11) &&
      x >= b.x - 0.11 && x <= b.x + b.width + 0.11 && y >= b.y - 0.11 && y <= b.y + b.height + 0.11;
    expect(onBorder(from, Number(sx), Number(sy))).toBe(true);
    expect(onBorder(to, Number(ex), Number(ey))).toBe(true);
  });
});
