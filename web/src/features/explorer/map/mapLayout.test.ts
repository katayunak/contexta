import { describe, expect, it } from 'vitest';
import type { LinkView } from '../../../api/types';
import { assignColumns, layoutContextMap, neighbourhood } from './mapLayout';

const link = (from: string, to: string): LinkView => ({
  from,
  to,
  type: 'depends_on',
  pinnedVersion: 1,
  currentVersion: 1,
  stale: false,
});

describe('context map layout', () => {
  const nodes = [
    { id: 'BR-001', capability: 'payments' },
    { id: 'API-001', capability: 'payments' },
    { id: 'WEB-001', capability: 'payments' },
    { id: 'QA-001', capability: 'billers' },
  ];
  const links = [link('API-001', 'BR-001'), link('WEB-001', 'API-001'), link('QA-001', 'BR-001')];

  it('places each item one column to the right of the deepest item it builds on', () => {
    const columns = assignColumns(
      nodes.map((n) => n.id),
      links,
    );
    expect(columns.get('BR-001')).toBe(0);
    expect(columns.get('API-001')).toBe(1);
    expect(columns.get('QA-001')).toBe(1);
    expect(columns.get('WEB-001')).toBe(2);
  });

  it('positions upstream items to the left and draws every link', () => {
    const layout = layoutContextMap(nodes, links, 1200, ['payments', 'billers']);
    const x = (id: string) => layout.nodes.get(id)!.x;
    expect(x('BR-001')).toBeLessThan(x('API-001'));
    expect(x('API-001')).toBeLessThan(x('WEB-001'));
    expect(layout.edges).toHaveLength(3);
    for (const edge of layout.edges) expect(edge.path).toMatch(/^M [\d.]+ [\d.]+ C /);
    expect(layout.width).toBeGreaterThanOrEqual(1200);
  });

  it('keeps its minimum spacing and lets narrow containers scroll', () => {
    const layout = layoutContextMap(nodes, links, 300, []);
    expect(layout.width).toBeGreaterThan(300);
  });

  it('breaks dependency cycles instead of looping forever', () => {
    const columns = assignColumns(['A-001', 'B-001'], [link('A-001', 'B-001'), link('B-001', 'A-001')]);
    expect(columns.size).toBe(2);
  });

  it('ignores links to items that are not on the map', () => {
    const layout = layoutContextMap(nodes.slice(0, 1), [link('BR-001', 'GONE-001')], 800, []);
    expect(layout.edges).toHaveLength(0);
  });

  it('finds the direct neighbourhood of an item', () => {
    expect([...neighbourhood('API-001', links)].sort()).toEqual(['API-001', 'BR-001', 'WEB-001']);
  });
});
