import type {
  ActivityKind,
  Category,
  ContributionStatus,
  Epistemic,
  Lifecycle,
  RelationType,
  ReviewDecision,
} from '../api/types';

export type ReviewDomain = 'product' | 'technical' | 'other';

/** Mirrors internal/domain/category.go. */
export const categories: { id: Category; label: string; domain: ReviewDomain }[] = [
  { id: 'product_goal', label: 'Product goal', domain: 'product' },
  { id: 'user_need', label: 'User need', domain: 'product' },
  { id: 'scope', label: 'Scope and priorities', domain: 'product' },
  { id: 'business_rule', label: 'Business rule', domain: 'product' },
  { id: 'product_decision', label: 'Product decision', domain: 'product' },
  { id: 'acceptance_criteria', label: 'Acceptance criteria', domain: 'product' },
  { id: 'ux_design', label: 'UX design', domain: 'other' },
  { id: 'client_behavior', label: 'Client behavior', domain: 'technical' },
  { id: 'architecture', label: 'Architecture', domain: 'technical' },
  { id: 'api_contract', label: 'API contract', domain: 'technical' },
  { id: 'data_model', label: 'Data model', domain: 'technical' },
  { id: 'integration', label: 'Integration', domain: 'technical' },
  { id: 'technical_decision', label: 'Technical decision', domain: 'technical' },
  { id: 'technical_constraint', label: 'Technical constraint', domain: 'technical' },
  { id: 'operations', label: 'Operations', domain: 'technical' },
  { id: 'qa_scenario', label: 'QA scenario', domain: 'other' },
];

export const categoryLabel = Object.fromEntries(categories.map((c) => [c.id, c.label])) as Record<Category, string>;
export const categoryDomain = Object.fromEntries(categories.map((c) => [c.id, c.domain])) as Record<
  Category,
  ReviewDomain
>;

export const domainLabel: Record<ReviewDomain, string> = {
  product: 'Product and business context',
  technical: 'Technical context',
  other: 'Other context',
};

export const contributionStatusLabel: Record<ContributionStatus, string> = {
  draft: 'Draft',
  pending_review: 'Pending review',
  changes_requested: 'Changes requested',
  approved: 'Approved',
  rejected: 'Rejected',
  archived: 'Archived',
};

export const lifecycleLabel: Record<Lifecycle, string> = {
  active: 'Active',
  deprecated: 'Deprecated',
  archived: 'Archived',
};

export const epistemicLabel: Record<Epistemic, string> = {
  decided: 'Decided',
  assumption: 'Assumption',
  unresolved: 'Unresolved',
};

/** How a relation reads from the dependent item, e.g. "QA-002 validates BR-002". */
export const outgoingRelationLabel: Record<RelationType, string> = {
  depends_on: 'Depends on',
  implements: 'Implements',
  validates: 'Validates',
};

/** How a relation reads from the target, e.g. "BR-002 is validated by QA-002". */
export const incomingRelationLabel: Record<RelationType, string> = {
  depends_on: 'Required by',
  implements: 'Implemented by',
  validates: 'Validated by',
};

export const relationTypes: { id: RelationType; label: string }[] = [
  { id: 'depends_on', label: 'Depends on' },
  { id: 'implements', label: 'Implements' },
  { id: 'validates', label: 'Validates' },
];

export const decisionLabel: Record<ReviewDecision, string> = {
  approve: 'Approved',
  reject: 'Rejected',
  request_changes: 'Requested changes',
};

export const activityLabel: Record<ActivityKind, string> = {
  product_created: 'Product created',
  brief_updated: 'Brief updated',
  leadership_changed: 'Leadership changed',
  member_added: 'Member added',
  member_updated: 'Roles changed',
  member_removed: 'Member removed',
  role_created: 'Role created',
  capability_added: 'Capability added',
  contribution_created: 'Draft started',
  contribution_submitted: 'Submitted for review',
  contribution_archived: 'Contribution archived',
  reviewer_assigned: 'Reviewer assigned',
  review_approved: 'Approved',
  review_rejected: 'Rejected',
  review_changes_requested: 'Changes requested',
  item_archived: 'Item archived',
  link_verified: 'Relationship re-verified',
  main_context_generated: 'Main context generated',
};

export function plural(n: number, one: string, many: string): string {
  return `${n} ${n === 1 ? one : many}`;
}
