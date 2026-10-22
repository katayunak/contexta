import type {
  ActivityKind,
  Category,
  ContributionStatus,
  Epistemic,
  FeatureStatus,
  Lifecycle,
  Platform,
  ProposalSource,
  RelationType,
  ReviewDecision,
} from '../api/types';

export type ReviewDomain = 'product' | 'technical' | 'other';
export type CategoryGroup = 'product' | 'engineering' | 'backend' | 'client' | 'qa';

/** Mirrors domain.CategoryGroups: the part of the product a category describes. */
export const categoryGroups: { id: CategoryGroup; label: string }[] = [
  { id: 'product', label: 'Product' },
  { id: 'engineering', label: 'Engineering practices' },
  { id: 'backend', label: 'Backend' },
  { id: 'client', label: 'Frontend and mobile' },
  { id: 'qa', label: 'QA' },
];

interface CategoryDef {
  id: Category;
  label: string;
  group: CategoryGroup;
  domain: ReviewDomain;
  description: string;
}

const P = (id: Category, label: string, description: string): CategoryDef => ({ id, label, group: 'product', domain: 'product', description });
const E = (id: Category, label: string, description: string): CategoryDef => ({ id, label, group: 'engineering', domain: 'technical', description });
const B = (id: Category, label: string, description: string): CategoryDef => ({ id, label, group: 'backend', domain: 'technical', description });
const C = (id: Category, label: string, description: string): CategoryDef => ({ id, label, group: 'client', domain: 'technical', description });
const Q = (id: Category, label: string, description: string): CategoryDef => ({ id, label, group: 'qa', domain: 'other', description });

/** Mirrors internal/domain/category.go, in display order. */
export const categories: CategoryDef[] = [
  P('product_goal', 'Product goal', 'Why the product exists and what it must achieve.'),
  P('user_need', 'User need', 'Who the users are and what they need from the product.'),
  P('scope', 'Scope and priorities', 'What is in and out of a release, and in which order.'),
  P('business_rule', 'Business rule', 'A rule the product must enforce, such as limits, fees or allowed states.'),
  P('product_decision', 'Product decision', 'A product choice and the reasons behind it.'),
  P('acceptance_criteria', 'Acceptance criteria', 'Conditions a feature must meet to be accepted.'),
  P('ux_design', 'UI/UX design', 'Screens, user flows, interaction and visual design decisions.'),

  E('code_structure', 'Code structure', 'How repositories, modules, packages and layers are organized.'),
  E('coding_conventions', 'Coding conventions and naming', 'Naming, patterns, error handling and other rules for writing code.'),
  E('code_style', 'Code style and formatting', 'Formatters, linters and style rules enforced in reviews and CI.'),
  E('testing_strategy', 'Testing strategy', 'How code is tested: unit, integration and end-to-end tests, mocks, coverage.'),
  E('dev_workflow', 'Development workflow', 'Branching, commits, code review and definition of done.'),
  E('build_release', 'Build, CI and release', 'Build tooling, CI pipelines, environments and how releases ship.'),
  E('dependencies', 'Dependencies and tooling', 'Libraries, frameworks and tools in use, their versions and why.'),
  E('security', 'Security and privacy', 'Secrets, personal data, threat model and secure coding rules.'),
  E('technical_decision', 'Technical decision', 'An architecture decision record: the choice, options and trade-offs.'),
  E('technical_constraint', 'Technical constraint', 'A limit the implementation must respect, such as a timeout or a quota.'),

  B('architecture', 'Architecture', 'Services, components and how requests flow between them.'),
  B('api_contract', 'API contract', 'Endpoints, requests, responses, errors and versioning.'),
  B('data_model', 'Data model', 'Domain entities, their fields, relationships and states.'),
  B('database', 'Database and migrations', 'Schemas, indexes, queries, transactions and migration rules.'),
  B('caching', 'Caching', 'What is cached where, keys, expiry and invalidation.'),
  B('messaging', 'Messaging and events', 'Queues, topics, event schemas and delivery guarantees.'),
  B('background_jobs', 'Background jobs and scheduling', 'Workers, cron jobs, retries and idempotency.'),
  B('integration', 'Third-party integration', 'External providers and services: contracts, timeouts and retries.'),
  B('auth', 'Authentication and authorization', 'Sign-in, tokens, sessions, roles and permissions.'),
  B('performance', 'Performance and scaling', 'Latency budgets, load, capacity and scaling behavior.'),
  B('operations', 'Operations and observability', 'Deployment, infrastructure, logs, metrics, alerts and runbooks.'),

  C('client_architecture', 'App architecture', 'How the web, iOS or Android app is structured: modules, layers, patterns.'),
  C('client_behavior', 'Screen and flow behavior', 'What a screen or flow does, its states, errors and edge cases.'),
  C('ui_components', 'UI components and design system', 'Shared components, design tokens, theming and usage rules.'),
  C('state_management', 'State management', 'Where state lives, how it changes and how screens stay in sync.'),
  C('navigation', 'Navigation and deep links', 'Routes, screen navigation, deep and universal links.'),
  C('client_networking', 'Networking and API client', 'How the app calls the backend: clients, timeouts, retries, auth tokens.'),
  C('local_storage', 'Local storage and offline', 'What is stored on the device, caching, offline mode and sync.'),
  C('push_background', 'Push notifications and background work', 'Notifications, background refresh and app lifecycle handling.'),
  C('accessibility', 'Accessibility', 'Screen readers, contrast, dynamic type and keyboard support.'),
  C('localization', 'Localization', 'Languages, translations, formats for dates, numbers and currency.'),
  C('app_release', 'App release and distribution', 'App store and web releases, versioning, feature flags and rollouts.'),

  Q('qa_scenario', 'QA scenario', 'Test cases with steps and expected results.'),
  Q('test_plan', 'Test plan', 'What will be tested for a release or feature, how and by whom.'),
  Q('test_environment', 'Test data and environments', 'Test accounts, data sets, devices and environments.'),
  Q('known_issue', 'Known issue', 'A known bug or limitation, its impact and any workaround.'),
];

export const categoryLabel = Object.fromEntries(categories.map((c) => [c.id, c.label])) as Record<Category, string>;
export const categoryDomain = Object.fromEntries(categories.map((c) => [c.id, c.domain])) as Record<
  Category,
  ReviewDomain
>;
export const categoryDescription = Object.fromEntries(categories.map((c) => [c.id, c.description])) as Record<Category, string>;

/** The category groups most relevant to a platform section, so they can be listed first. */
export function sectionGroups(section: PlatformSection): CategoryGroup[] {
  switch (section) {
    case 'backend':
      return ['backend', 'engineering'];
    case 'frontend':
    case 'android':
    case 'ios':
      return ['client', 'engineering'];
    default:
      return [];
  }
}

/** Mirrors internal/domain/platform.go. */
export const platforms: { id: Platform; label: string; description: string }[] = [
  { id: 'backend', label: 'Backend', description: 'Services, APIs, data models, integrations and operations.' },
  { id: 'frontend', label: 'Frontend', description: 'Web app screens, flows and client contracts.' },
  { id: 'android', label: 'Android', description: 'Android app behavior and platform constraints.' },
  { id: 'ios', label: 'iOS', description: 'iOS app behavior and platform constraints.' },
];

export const platformLabel = Object.fromEntries(platforms.map((p) => [p.id, p.label])) as Record<Platform, string>;

/** Context sections for adding context: shared context plus one per platform. */
export type PlatformSection = Platform | 'shared';

export const platformSections: { id: PlatformSection; label: string; description: string }[] = [
  { id: 'shared', label: 'Shared', description: 'Applies to every platform: goals, business rules, UX, QA scenarios.' },
  ...platforms,
];

export function isPlatformSection(value: string | null): value is PlatformSection {
  return platformSections.some((s) => s.id === value);
}

/** The platforms a section stands for: none for shared context. */
export function sectionPlatforms(section: PlatformSection): Platform[] {
  return section === 'shared' ? [] : [section];
}

/** Mirrors domain.RolePlatform: the platform a standard role usually works on. */
const rolePlatform: Record<string, Platform> = {
  'backend-developer': 'backend',
  'frontend-developer': 'frontend',
  'android-developer': 'android',
  'ios-developer': 'ios',
};

/** The section someone most likely adds context for, from their roles. */
export function defaultSection(roleIds: string[]): PlatformSection {
  for (const id of roleIds) {
    const p = rolePlatform[id];
    if (p) return p;
  }
  return 'shared';
}

/** Orders platforms as the server does, without duplicates. */
export function normalizePlatforms(values: Platform[]): Platform[] {
  return platforms.map((p) => p.id).filter((id) => values.includes(id));
}

export const contributionStatusLabel: Record<ContributionStatus, string> = {
  draft: 'Draft',
  pending_review: 'Pending review',
  changes_requested: 'Changes requested',
  awaiting_merge: 'Approved, awaiting merge',
  approved: 'Merged',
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

/** How a relationship was found. */
export const proposalSourceLabel: Record<ProposalSource, string> = {
  declared: 'Declared in the file',
  mentioned: 'Mentioned in the text',
  lead: 'Added by a lead',
};

export const decisionLabel: Record<ReviewDecision, string> = {
  approve: 'Approved',
  reject: 'Rejected',
  request_changes: 'Requested changes',
  send_back: 'Sent back',
};

export const activityLabel: Record<ActivityKind, string> = {
  product_created: 'Product created',
  brief_updated: 'Brief updated',
  leadership_changed: 'Leadership changed',
  local_only_changed: 'Local-only changed',
  member_added: 'Member added',
  member_updated: 'Roles changed',
  member_removed: 'Member removed',
  role_created: 'Role created',
  role_team_set: 'Role team picked',
  capability_added: 'Capability added',
  contribution_created: 'Draft started',
  contribution_submitted: 'Submitted for review',
  contribution_archived: 'Contribution archived',
  reviewer_assigned: 'Reviewer assigned',
  review_approved: 'Approved',
  review_rejected: 'Rejected',
  review_changes_requested: 'Changes requested',
  contribution_merged: 'Merged into main',
  contribution_sent_back: 'Sent back',
  feature_created: 'Feature branch started',
  feature_kind_changed: 'Feature kind changed',
  feature_merge_confirmed: 'Merge confirmed',
  feature_merged: 'Feature merged',
  feature_closed: 'Feature closed',
  item_archived: 'Item archived',
  link_verified: 'Relationship re-verified',
  relationship_accepted: 'Relationship accepted',
  relationship_rejected: 'Relationship rejected',
  relationship_added: 'Relationship added',
  main_context_generated: 'Main context generated',
  generated_draft_created: 'AI draft generated',
  generation_failed: 'AI generation failed',
  generated_draft_approved: 'AI draft approved',
  generated_draft_fixed: 'AI draft fixed',
  generated_draft_updated: 'AI draft updated',
  generated_document_approved: 'AI document approved',
  role_instructions_generated: 'Role instructions generated',
  generated_draft_rejected: 'AI draft rejected',
  role_instructions_started: 'Role instructions started',
};

export const featureStatusLabel: Record<FeatureStatus, string> = {
  open: 'Open',
  merged: 'Merged',
  closed: 'Closed',
};

export function plural(n: number, one: string, many: string): string {
  return `${n} ${n === 1 ? one : many}`;
}
