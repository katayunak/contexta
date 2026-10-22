import type { ActorRef, Category, ProductDetail } from '../api/types';
import { categoryDomain } from './labels';

export interface ReviewerPreview {
  reviewer: ActorRef;
  reason: string;
}

/**
 * Previews who will review a contribution. Mirrors domain.RouteReviewer:
 * product context → Product Manager, the PM's own included; technical context
 * → supervisor; other context → the requested reviewer or the supervisor.
 * Apart from the PM's own product context, nobody reviews their own work.
 */
export function previewReviewer(
  product: ProductDetail,
  category: Category | '',
  contributorId: string,
  requestedId: string,
): ReviewerPreview | undefined {
  if (!category) return undefined;
  const person = (id: string) => product.team.find((m) => m.person.id === id)?.person;
  let id: string;
  let reason: string;
  const productContext = categoryDomain[category] === 'product';
  switch (categoryDomain[category]) {
    case 'product':
      id = product.productManager.id;
      reason =
        contributorId === product.productManager.id
          ? 'Product Manager reviews product context, their own included'
          : 'Product Manager reviews product and business context';
      break;
    case 'technical':
      id = product.supervisor.id;
      reason = `${product.supervisorTitle} reviews technical context`;
      break;
    default:
      if (requestedId) {
        id = requestedId;
        reason = 'Reviewer requested by the contributor';
      } else {
        id = product.supervisor.id;
        reason = `${product.supervisorTitle} is the default reviewer`;
      }
  }
  if (id === contributorId && !productContext) {
    id = id === product.supervisor.id ? product.productManager.id : product.supervisor.id;
    reason = 'Routed to the other product lead to avoid self-review';
  }
  const reviewer = person(id);
  return reviewer ? { reviewer, reason } : undefined;
}

/**
 * How many approved contributions to main wait for the acting lead's merge:
 * the product-group ones for the Product Manager, the rest for the
 * Engineering Manager.
 */
export function awaitingYourMerge(
  summary: { awaitingMerge: number; awaitingMergeProduct: number },
  lead: { isProductManager: boolean; isSupervisor: boolean },
): number {
  if (lead.isProductManager) return summary.awaitingMergeProduct;
  if (lead.isSupervisor) return summary.awaitingMerge - summary.awaitingMergeProduct;
  return 0;
}
