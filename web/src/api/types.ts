// Mirrors the JSON returned by the Go API (internal/app/*.go view models).

export type Category =
  // Product
  | 'product_goal'
  | 'user_need'
  | 'scope'
  | 'business_rule'
  | 'product_decision'
  | 'acceptance_criteria'
  | 'ux_design'
  // Engineering practices
  | 'code_structure'
  | 'coding_conventions'
  | 'code_style'
  | 'testing_strategy'
  | 'dev_workflow'
  | 'build_release'
  | 'dependencies'
  | 'security'
  | 'technical_decision'
  | 'technical_constraint'
  // Backend
  | 'architecture'
  | 'api_contract'
  | 'data_model'
  | 'database'
  | 'caching'
  | 'messaging'
  | 'background_jobs'
  | 'integration'
  | 'auth'
  | 'performance'
  | 'operations'
  // Frontend and mobile
  | 'client_architecture'
  | 'client_behavior'
  | 'ui_components'
  | 'state_management'
  | 'navigation'
  | 'client_networking'
  | 'local_storage'
  | 'push_background'
  | 'accessibility'
  | 'localization'
  | 'app_release'
  // QA
  | 'qa_scenario'
  | 'test_plan'
  | 'test_environment'
  | 'known_issue';

/** Platforms an item can be specific to. An item with none is shared by every platform. */
export type Platform = 'backend' | 'frontend' | 'android' | 'ios';
export type ActorKind = 'human' | 'agent';
export type Epistemic = 'decided' | 'assumption' | 'unresolved';
export type Lifecycle = 'active' | 'deprecated' | 'archived';
export type ValidationState = 'validated' | 'outdated' | 'unvalidated' | 'not_applicable';
export type RelationType = 'depends_on' | 'implements' | 'validates';
/** A contribution's status. "approved" means merged into main by the supervisor. */
export type ContributionStatus =
  | 'draft'
  | 'pending_review'
  | 'changes_requested'
  | 'awaiting_merge'
  | 'approved'
  | 'rejected'
  | 'archived';
/** Explorer status: official items are approved or archived; others carry their contribution status. */
export type ItemStatus = ContributionStatus;
export type ContributionKind = 'create' | 'update';
/** A reviewer's decision. "send_back" only appears in history: the supervisor returned an approved contribution. */
export type ReviewDecision = 'approve' | 'reject' | 'request_changes' | 'send_back';
export type HealthLevel = 'attention' | 'review' | 'healthy';
export type SectionId =
  | 'purpose'
  | 'users'
  | 'scope'
  | 'business_rules'
  | 'capabilities'
  | 'ux'
  | 'engineering'
  | 'backend'
  | 'clients'
  | 'qa_acceptance';
export type GapKind = 'empty_section' | 'capability_without_context' | 'missing_validation' | 'outdated_validation';

export type ActivityKind =
  | 'product_created'
  | 'brief_updated'
  | 'leadership_changed'
  | 'member_added'
  | 'member_updated'
  | 'member_removed'
  | 'role_created'
  | 'capability_added'
  | 'contribution_created'
  | 'contribution_submitted'
  | 'contribution_archived'
  | 'reviewer_assigned'
  | 'review_approved'
  | 'review_rejected'
  | 'review_changes_requested'
  | 'contribution_merged'
  | 'contribution_sent_back'
  | 'feature_created'
  | 'feature_merged'
  | 'feature_closed'
  | 'item_archived'
  | 'link_verified'
  | 'relationship_accepted'
  | 'relationship_rejected'
  | 'relationship_added'
  | 'main_context_generated';

export interface ActorRef {
  id: string;
  name: string;
  kind: ActorKind;
  roleId?: string;
  roleName?: string;
}

export interface RoleRef {
  id: string;
  name: string;
}

export interface ChangeView {
  at: string;
  by: ActorRef;
  note?: string;
}

export interface Meta {
  version: string;
  storage: { mode: 'local' | 'github'; label: string; description: string; githubConfigured: boolean };
}

export interface Health {
  level: HealthLevel;
  headline: string;
  reasons: string[];
}

export interface PersonProduct {
  productId: string;
  productName: string;
  roles: RoleRef[];
  isProductManager: boolean;
  isSupervisor: boolean;
}

export interface Person {
  id: string;
  name: string;
  email?: string;
  kind: ActorKind;
  products: PersonProduct[];
}

export interface ProductSummary {
  id: string;
  name: string;
  description: string;
  productManager: ActorRef;
  supervisor: ActorRef;
  memberCount: number;
  capabilityCount: number;
  approvedItems: number;
  pendingReviews: number;
  awaitingMerge: number;
  openFeatures: number;
  health: Health;
}

export interface Brief {
  problem: string;
  targetUsers: string;
  goals: string[];
  scope: string[];
  nonGoals: string[];
}

export interface RoleView {
  id: string;
  name: string;
  description: string;
  custom: boolean;
  memberCount: number;
}

export interface CapabilityView {
  id: string;
  name: string;
  description: string;
  itemCount: number;
}

export interface Member {
  person: ActorRef;
  roles: RoleRef[];
  isProductManager: boolean;
  isSupervisor: boolean;
  ownedItems: number;
}

export interface ProductDetail {
  id: string;
  name: string;
  description: string;
  brief: Brief;
  productManager: ActorRef;
  supervisor: ActorRef;
  supervisorTitle: string;
  roles: RoleView[];
  capabilities: CapabilityView[];
  team: Member[];
  createdAt: string;
  createdBy: ActorRef;
}

export interface Fact {
  key: string;
  value: string;
}

export interface Reference {
  label: string;
  url?: string;
}

export interface Validation {
  state: ValidationState;
  currentBy: string[];
  outdatedBy: string[];
}

export interface ItemSummary {
  id: string;
  title: string;
  summary: string;
  category: Category;
  capability: string;
  platforms: Platform[];
  owner: ActorRef;
  status: ItemStatus;
  official: boolean;
  lifecycle: Lifecycle;
  epistemic: Epistemic;
  validation: Validation;
  version: number;
  contentHash: string;
  contributionId?: string;
  /** Set for items that exist only in a feature branch, or in a feature's view. */
  feature?: FeatureRef;
  pendingRevisionId?: string;
  staleLinkCount: number;
  linkCount: number;
  updated?: ChangeView;
  approved?: ChangeView;
  openQuestionCount: number;
  facts: Fact[];
}

export interface LinkView {
  from: string;
  to: string;
  type: RelationType;
  pinnedVersion: number;
  currentVersion: number;
  stale: boolean;
  staleReason?: string;
  other?: { id: string; title: string; category: Category; lifecycle: Lifecycle };
}

export interface ItemDetail extends ItemSummary {
  body: string;
  references: Reference[];
  assumptions: string[];
  openQuestions: string[];
  provenance: { kind: ActorKind; author: ActorRef; onBehalfOf?: ActorRef };
  outgoing: LinkView[];
  incoming: LinkView[];
  archived?: ChangeView;
  contributions: ContributionSummary[];
  history: ActivityEvent[];
  permissions: { canProposeChange: boolean; canArchive: boolean; canVerifyLinks: boolean };
}

export interface ItemList {
  items: ItemSummary[];
  total: number;
}

export interface Graph {
  nodes: ItemSummary[];
  edges: LinkView[];
}

/** The main context's coverage of one capability. */
export interface CapabilityCoverage {
  id: string;
  name: string;
  description: string;
  itemIds: string[];
  missing: boolean;
}

/** The main context at the center of the context graph. */
export interface GraphCenter {
  revision: number;
  generatedAt: string;
  trigger: string;
  itemCount: number;
  health: Health;
  conflicts: number;
  staleLinks: number;
  gaps: number;
}

/** A main-context section. itemIds lists its approved items; ghosts never count. */
export interface GraphSection {
  id: SectionId;
  title: string;
  missing: boolean;
  itemIds: string[];
  /** Set for the capabilities section only. */
  capabilities?: CapabilityCoverage[];
}

/** An item and the section it builds. Ghosts are proposed new items on main, never part of the main context. */
export interface GraphItem extends ItemSummary {
  section: SectionId;
  ghost: boolean;
}

/** A relationship between graph items; ghost links are declared by a proposed item. */
export interface GraphLink extends LinkView {
  ghost?: boolean;
}

export interface ContextGraph {
  center: GraphCenter;
  sections: GraphSection[];
  items: GraphItem[];
  links: GraphLink[];
}

export interface ItemFields {
  title: string;
  summary: string;
  body: string;
  capability: string;
  category: Category | '';
  platforms: Platform[];
  owner: { personId: string; roleId: string };
  epistemic: Epistemic;
  lifecycle: Lifecycle;
  references: Reference[];
  facts: Fact[];
  relations: { type: RelationType; target: string; pinnedVersion?: number }[];
  assumptions: string[];
  openQuestions: string[];
}

export interface ContributionSummary {
  id: string;
  kind: ContributionKind;
  itemId: string;
  /** The feature branch it targets; absent for main. */
  feature?: FeatureRef;
  title: string;
  category: Category;
  capability: string;
  platforms: Platform[];
  summary: string;
  status: ContributionStatus;
  contributor: ActorRef;
  reviewer: ActorRef | null;
  reviewerReason?: string;
  lastFeedback?: string;
  baseVersion: number;
  /** In a feature: the approved change a revision builds on. */
  baseContributionId?: string;
  revision: number;
  createdAt: string;
  updatedAt: string;
  submittedAt?: string;
  decidedAt?: string;
  decidedBy?: ActorRef;
  mergedAt?: string;
  mergedBy?: ActorRef;
  /** Why an approved contribution cannot be merged into main right now. */
  mergeConflict?: string;
  /** Relationships found in the contribution that wait for the PM or the supervisor. It cannot be merged until they are decided. */
  undecidedRelations: number;
  pullRequest: { provider: string; number: number; url: string; branch: string } | null;
}

export interface ContributionDetail extends ContributionSummary {
  requestedReviewerId?: string;
  item: ItemFields;
  baseItem?: ItemFields;
  currentVersion: number;
  outdated: boolean;
  reviews: { reviewer: ActorRef; decision: ReviewDecision; feedback?: string; at: string }[];
  factChanges: { key: string; before?: string; after?: string }[];
  reviewerPreview?: ActorRef;
  reviewerPreviewReason?: string;
  relationProposals: RelationProposal[];
  permissions: {
    canEdit: boolean;
    canSubmit: boolean;
    canReview: boolean;
    canAssign: boolean;
    canArchive: boolean;
    canMerge: boolean;
    canSendBack: boolean;
    /** A product lead other than the contributor, while the contribution is submitted. */
    canDecideRelations: boolean;
  };
}

export interface ContributionInput {
  kind?: ContributionKind;
  itemId?: string;
  feature?: string;
  item: ItemFields;
  summary: string;
  contributorRole: string;
  requestedReviewerId: string;
  revision?: number;
  rebase?: boolean;
}

export interface NoteView {
  itemId: string;
  itemTitle: string;
  owner: ActorRef;
  text: string;
}

export interface MainContext {
  productId: string;
  revision: number;
  generatedAt: string;
  trigger: string;
  generator: string;
  fingerprint: string;
  sources: { itemId: string; title: string; version: number; contentHash: string }[];
  sections: {
    id: SectionId;
    title: string;
    missing: boolean;
    entries: {
      itemId: string;
      version: number;
      title: string;
      summary: string;
      category: Category;
      capability: string;
      platforms: Platform[];
      epistemic: Epistemic;
      facts: Fact[];
      staleLinks: number;
    }[];
  }[];
  capabilities: CapabilityCoverage[];
  assumptions: NoteView[];
  openQuestions: NoteView[];
  conflicts: { key: string; claims: { itemId: string; itemTitle: string; version: number; value: string }[] }[];
  gaps: { kind: GapKind; section?: SectionId; capabilityId?: string; itemId?: string; message: string }[];
  staleLinks: LinkView[];
}

export interface ActivityEvent {
  id: string;
  at: string;
  actor: ActorRef;
  kind: ActivityKind;
  itemId?: string;
  itemTitle?: string;
  contributionId?: string;
  feature?: FeatureRef;
  summary: string;
}

export interface OverviewCounts {
  approved: number;
  deprecated: number;
  archived: number;
  drafts: number;
  pendingReview: number;
  changesRequested: number;
  awaitingMerge: number;
  openFeatures: number;
  rejected: number;
  staleLinks: number;
  openQuestions: number;
  assumptions: number;
  conflicts: number;
  missingSections: number;
  gaps: number;
  issues: number;
}

export interface Overview {
  product: ProductDetail;
  health: Health;
  counts: OverviewCounts;
  mainContext: MainContext;
  pendingReviews: ContributionSummary[];
  issues: { kind: string; itemId: string; message: string }[];
  recentActivity: ActivityEvent[];
}

export interface MergeResult {
  merged: ContributionSummary[];
  mainContextRevision: number;
}

export interface ImpactEntry {
  item: ItemSummary;
  depth: number;
  path: string[];
  via: LinkView;
  reason: string;
  certainty: 'explicit' | 'needs_review';
}

export interface Impact {
  origin: ItemSummary;
  contribution?: ContributionSummary;
  factChanges: { key: string; before?: string; after?: string }[];
  direct: ImpactEntry[];
  indirect: ImpactEntry[];
  owners: { person: ActorRef; roles: RoleRef[]; itemIds: string[] }[];
  staleLinks: LinkView[];
  projectedStale: LinkView[];
  qaScenarios: ItemSummary[];
  openQuestions: NoteView[];
  method: string;
}

/** A file to import, or pasted text with an empty name. */
export interface ImportFile {
  name: string;
  content: string;
}

export interface ImportDraft {
  fileName: string;
  item: ItemFields;
  warnings: string[];
  /** Set when the file cannot be used; the item is then empty. */
  error?: string;
  /** Relations the file's frontmatter declares, as written; sent back on import. */
  declaredRelations: RelationRef[];
  /** Relationships Contexta found in the file; the PM or EM decides on them after submission. */
  foundRelations: RelationProposal[];
  relationWarnings: string[];
}

export interface ImportPreview {
  drafts: ImportDraft[];
}

export interface ImportInput {
  drafts: { fileName: string; item: ItemFields; summary: string; declaredRelations?: RelationRef[] }[];
  feature?: string;
  contributorRole: string;
  submit: boolean;
}

export interface ImportResult {
  contributions: ContributionSummary[];
}

export type FeatureStatus = 'open' | 'merged' | 'closed';

export interface FeatureRef {
  id: string;
  name: string;
  status: FeatureStatus;
}

export interface FeatureSummary {
  id: string;
  name: string;
  description: string;
  status: FeatureStatus;
  createdBy: ActorRef;
  createdAt: string;
  updatedAt: string;
  mergedBy?: ActorRef;
  mergedAt?: string;
  closedBy?: ActorRef;
  closedAt?: string;
  counts: {
    drafts: number;
    pendingReview: number;
    changesRequested: number;
    /** Approved in the feature; they reach main with the feature. */
    approved: number;
    merged: number;
    rejected: number;
    archived: number;
  };
  /** Items with approved changes (merged changes, once the feature is merged). */
  changedItems: number;
  /** Drafts, pending reviews and requested changes: they block the merge. */
  openWork: number;
  conflicts: number;
  platforms: Platform[];
  contributors: ActorRef[];
}

/** One item a feature changes, compared with main. */
export interface FeatureChange {
  itemId: string;
  title: string;
  category: Category;
  capability: string;
  platforms: Platform[];
  new: boolean;
  /** Main version the feature started from; 0 for new items. */
  baseVersion: number;
  /** Version in main today; 0 if it is not in main. */
  mainVersion: number;
  /** Version it becomes in main when the feature is merged. */
  version: number;
  contributionId: string;
  contributionIds: string[];
  factChanges: { key: string; before?: string; after?: string }[];
  conflict?: string;
}

export interface FeatureDetail extends FeatureSummary {
  contributions: ContributionSummary[];
  changes: FeatureChange[];
  /** Main plus the feature's approved changes, while the feature is open. */
  context?: MainContext;
  mergeBlockers: string[];
  activity: ActivityEvent[];
  permissions: { canContribute: boolean; canMerge: boolean; canClose: boolean };
}

export interface RelationRef {
  type: RelationType;
  target: string;
}

/** How Contexta found a relationship: declared in the file, mentioned in the text, or added by a lead. */
export type ProposalSource = 'declared' | 'mentioned' | 'lead';
export type ProposalStatus = 'proposed' | 'accepted' | 'rejected';

/** A relationship found in a contribution. It is not a relationship until the PM or EM accepts it. */
export interface RelationProposal {
  type: RelationType;
  target: string;
  targetItem?: { id: string; title: string; category: Category; lifecycle: Lifecycle };
  /** Types allowed for the item's category, the proposed one first. */
  types: RelationType[];
  sources: ProposalSource[];
  reasons: string[];
  status: ProposalStatus;
  decidedBy?: ActorRef;
  decidedAt?: string;
}

/** A weaker hint: a shared fact key or a usual pairing. Never stored. */
export interface RelationSuggestion {
  target: string;
  targetItem?: { id: string; title: string; category: Category; lifecycle: Lifecycle };
  types: RelationType[];
  reasons: string[];
}

export interface RelationSuggestions {
  found: RelationProposal[];
  warnings: string[];
  suggestions: RelationSuggestion[];
}

export interface RelationSuggestionInput {
  item: ItemFields;
  itemId?: string;
  feature?: string;
  contributionId?: string;
  declared?: RelationRef[];
}

export interface CategoryGuide {
  category: Category;
  purpose: string;
  when: string;
  questions: string[];
  template: string;
  facts: string[];
  relations: { type: RelationType; targets: Category[]; why: string }[];
}

export interface RoleGuide {
  role: RoleRef;
  /** The role has no guide of its own and uses the general guide. */
  fallback: boolean;
  categories: Category[];
  start: string[];
}

export interface Guide {
  /** "product": the product's guide.yaml; "base": the base guide, because the product has no valid guide file. */
  source: 'product' | 'base';
  problems: string[];
  categories: CategoryGuide[];
  roles: RoleGuide[];
}

export interface RoleGuideDetail extends RoleGuide {
  guides: CategoryGuide[];
  /** Markdown built from data, for the contributor's own coding agent. */
  instructions: string;
  fileName: string;
}
