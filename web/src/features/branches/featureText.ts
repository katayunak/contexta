import type { FeatureKind, FeatureSummary, Platform } from '../../api/types';
import { plural, type PlatformSection } from '../../lib/labels';

/** A one-line summary of a feature's progress, e.g. "3 approved changes · 1 in progress". */
export function featureProgress(f: FeatureSummary): string {
  const parts = [plural(f.counts.approved, 'approved change', 'approved changes')];
  if (f.openWork > 0) parts.push(`${f.openWork} in progress`);
  return parts.join(' · ');
}

/** The platform sections something belongs to: its platforms, or Shared when it has none. */
export function sectionsOf(platforms: Platform[]): PlatformSection[] {
  return platforms.length === 0 ? ['shared'] : platforms;
}

/** "Product Manager ✓ · Engineering Manager: waiting": the confirmations a feature's merge needs. */
export function confirmationsText(f: FeatureSummary): string {
  return f.confirmations.map((c) => (c.confirmed ? `${c.asLabel} ✓` : `${c.asLabel}: waiting`)).join(' · ');
}

export const featureKindLabel: Record<FeatureKind, string> = {
  product: 'Product feature',
  technical: 'Technical feature',
};
