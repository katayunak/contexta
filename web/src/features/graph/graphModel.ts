import type { GraphItem, SectionId } from '../../api/types';

export interface GraphFilters {
  /** A platform, "shared" for items that apply to every platform, or empty for all. */
  platform: string;
  /** A capability, "_none" for whole-product items, or empty for all. */
  capability: string;
}

/** What the inspector shows: an item, a section or the main context. */
export type GraphSelection = { kind: 'item'; id: string } | { kind: 'section'; id: SectionId } | { kind: 'center' };

/** Platform and capability filters, with the same meaning as in the Explorer. */
export function itemMatches(item: GraphItem, f: GraphFilters): boolean {
  const platformOk =
    f.platform === '' || (f.platform === 'shared' ? item.platforms.length === 0 : item.platforms.some((p) => p === f.platform));
  const capabilityOk = f.capability === '' || (f.capability === '_none' ? item.capability === '' : item.capability === f.capability);
  return platformOk && capabilityOk;
}

export const filtersActive = (f: GraphFilters) => f.platform !== '' || f.capability !== '';
