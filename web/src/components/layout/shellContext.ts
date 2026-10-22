import { createContext, useContext } from 'react';
import type { Member, Meta, ProductDetail, ProductSummary } from '../../api/types';

export interface ShellValue {
  /** The product currently selected; every page is scoped to it. */
  product: ProductDetail;
  summary: ProductSummary;
  products: ProductSummary[];
  meta: Meta | undefined;
  /** The acting person's membership in this product, if any. */
  membership: Member | undefined;
  isProductManager: boolean;
  isSupervisor: boolean;
  /** Product Manager or supervisor: may govern team, roles and capabilities. */
  isLead: boolean;
  /** Re-fetches product details and summaries after a change. */
  refreshProduct: () => void;
}

export const ShellContext = createContext<ShellValue | null>(null);

export function useShell(): ShellValue {
  const value = useContext(ShellContext);
  if (!value) throw new Error('useShell must be used inside <AppShell>');
  return value;
}

export const sectionLabel: Record<string, string> = {
  overview: 'Overview',
  team: 'Team & Roles',
  explorer: 'Context Explorer',
  items: 'Context Explorer',
  graph: 'Context graph',
  generated: 'Main context',
  contribute: 'My work',
  guide: 'Context guide',
  instructions: 'Role instructions',
  features: 'Feature branches',
  reviews: 'Review Queue',
  supervisor: 'Supervisor panel',
  impact: 'Changes & Impact',
  activity: 'Activity',
};

/** The section segment of a /p/:productId/:section path. */
export function sectionFromPath(pathname: string): string {
  return pathname.split('/')[3] || 'overview';
}
