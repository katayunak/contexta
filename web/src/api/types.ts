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
  | 'local_only_changed'
  | 'member_added'
  | 'member_updated'
  | 'member_removed'
  | 'role_created'
  | 'role_team_set'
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
  | 'feature_kind_changed'
  | 'feature_merge_confirmed'
  | 'feature_merged'
  | 'feature_closed'
  | 'item_archived'
  | 'link_verified'
  | 'relationship_accepted'
  | 'relationship_rejected'
  | 'relationship_added'
  | 'main_context_generated'
  | 'generated_draft_created'
  | 'generation_failed'
  | 'generated_draft_approved'
  | 'generated_draft_fixed'
  | 'generated_draft_updated'
  | 'generated_document_approved'
  | 'role_instructions_generated'
  // Recorded before fixes replaced Reject and role instructions were generated on request.
  | 'generated_draft_rejected'
  | 'role_instructions_started';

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
  /** Never sent to an AI provider; keeps the server on this machine. */
  localOnly: boolean;
  memberCount: number;
  capabilityCount: number;
  approvedItems: number;
  pendingReviews: number;
  awaitingMerge: number;
  /** Of those awaiting merge, the product-group contributions the Product Manager merges; the Engineering Manager merges the rest. */
  awaitingMergeProduct: number;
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

/** The part of the team a role belongs to: the PM supervises the product team, the EM the tech team. */
export type Team = 'product' | 'tech';

export interface RoleView {
  id: string;
  name: string;
  description: string;
  custom: boolean;
  /** Empty for a custom role saved before teams existed. */
  team: Team | '';
  teamTitle: string;
  memberCount: number;
}

/** A template role the product doesn't have yet, which a lead can add. */
export interface RoleTemplate {
  id: string;
  name: string;
  description: string;
  team: Team;
  teamTitle: string;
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
  localOnly: boolean;
  roles: RoleView[];
  /** Template roles the product doesn't have, such as the Associate Product Manager for older products. */
  missingTemplates: RoleTemplate[];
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
  /** Who merges an approved contribution on main: the PM for product context, the EM otherwise. */
  merger?: ActorRef;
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
  /** byAuthor: the PM's decision on their own product context ("approved by its author, the Product Manager"). */
  reviews: { reviewer: ActorRef; decision: ReviewDecision; feedback?: string; at: string; byAuthor?: boolean }[];
  factChanges: { key: string; before?: string; after?: string }[];
  reviewerPreview?: ActorRef;
  reviewerPreviewReason?: string;
  relationProposals: RelationProposal[];
  /** Who the review may be reassigned to, when the acting person may reassign it (never the EM for product context). */
  reviewerCandidates: ActorRef[];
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
  /** Sections with approved context; uncovered sections are listed, not treated as problems. */
  coverage: { covered: number; total: number; missing: { id: SectionId; title: string }[] };
  /** Approvals are recorded for the "acting as" person until Contexta has sign-in. */
  identity: 'simulated';
  /** The AI-written main context's active version; null until one is approved, absent for a feature's context. */
  active?: ActiveVersion | null;
  /** The newest draft when it isn't an approved version; null when there is none. */
  openDraft?: OpenDraft | null;
  /** Whether the acting person can generate a new main-context draft now. */
  generate?: GenerateStatus;
  /** The running or latest main-context run, unless it is done (its draft shows what it saved). */
  run?: AIRun;
}

// AI-written documents (docs/04-ai-main-context.md)

export interface AIStatus {
  enabled: boolean;
  provider: 'off' | 'gemini' | 'fake' | (string & {});
  model?: string;
}

export type DraftKind = 'main_context' | 'role_instructions';
/** "rejected" only for drafts rejected before fixes replaced Reject. */
export type DraftStatus = 'ready' | 'approved' | 'rejected';
/** What people see for a draft (docs/05, section 4); current and outdated are for role instructions. */
export type DraftLabel = 'active' | 'superseded' | 'waiting_for_approval' | 'draft_outdated' | 'rejected' | 'current' | 'outdated';
export type ApproverRole = 'product_manager' | 'supervisor';
export type WarningKind = 'uncited_item' | 'unsupported_number' | 'unsupported_code' | 'conflict_side' | 'out_of_scope_citation';
/** The sections of role instructions that the AI writes. */
export type RoleSectionId = 'role_scope' | 'requirements' | 'responsibilities' | 'dependencies' | 'constraints' | 'tests';
/** A main-context section ID, "summary" for "In short", or a role-instructions section ID. */
export type DraftSectionId = SectionId | RoleSectionId | 'summary';

/** Computed on every read: whether recorded inputs still match approved context. */
export interface Freshness {
  current: boolean;
  reasons: string[];
}

export interface Approval {
  person: ActorRef;
  as: ApproverRole;
  /** "Product Manager", the supervisor's title, or "role member". */
  asLabel: string;
  at: string;
}

export interface MissingApprover {
  as: ApproverRole;
  asLabel: string;
  /** Who holds that responsibility now, when it is one person. */
  person?: ActorRef;
}

export interface Rejection {
  person: ActorRef;
  at: string;
  feedback: string;
}

export interface DraftPermissions {
  canApprove: boolean;
  /** Why the acting person can't approve, when they can't. */
  reason?: string;
  /** The acting person may select entries to fix or remove. */
  canFix: boolean;
  fixReason?: string;
  /** The acting person may update an outdated open main-context draft. */
  canUpdate: boolean;
  updateReason?: string;
  /** Why entries can be removed but not fixed now (AI off, local-only, a generation running). */
  aiReason?: string;
  /** The acting person's approval would make the draft the active main context. */
  activates?: boolean;
}

/**
 * The data notice for Fix and Update. A draft carries the provider and model;
 * the sizes come from GET …/generated/{d}/notice when the notice is opened.
 */
export interface DataNotice {
  provider: string;
  model?: string;
  update?: RequestSize;
  /** A fix that keeps every entry; a real fix sends less. */
  fix?: RequestSize;
}

export type RevisionKind = 'generated' | 'fix' | 'update';

/** One revision of a draft: how it came about, what it changed and the approvals given to it. */
export interface DraftRevision {
  revision: number;
  kind: RevisionKind;
  at: string;
  by: ActorRef;
  /** The active version a new main context was built from. */
  basedOn?: string;
  sections: { id: DraftSectionId; title: string }[];
  dropped: { id: DraftSectionId; title: string }[];
  entries: { ref: string; action: 'fix' | 'remove' | 'rewrite'; note?: string; before: DraftParagraph }[];
  generation?: DraftView['generation'];
  approvals: Approval[];
  current: boolean;
}

export interface ActiveVersion {
  draft: string;
  approvedAt: string;
  approvals: Approval[];
  freshness: Freshness;
  /** provider / model version / prompt version */
  writtenBy: string;
}

export interface OpenDraft {
  draft: string;
  revision: number;
  label: DraftLabel;
  freshness: Freshness;
  /** Of the current revision. */
  approvals: Approval[];
  missing: MissingApprover[];
  permissions: DraftPermissions;
}

export interface GenerateStatus {
  enabled: boolean;
  provider: string;
  model?: string;
  allowed: boolean;
  /** Why the acting person can't generate now. */
  reason?: string;
  running: boolean;
  /** Approved items that would be sent, for the data notice. */
  items?: number;
  /** The size of the request Generate would send, for the data notice. */
  request?: RequestSize;
  /** A new main context starts from the active version: what it keeps exactly and what the AI rewrites. */
  basedOn?: string;
  keep?: { id: DraftSectionId; title: string }[];
  rewrite?: { id: DraftSectionId; title: string }[];
}

export type RunState = 'running' | 'done' | 'failed' | 'canceled' | 'interrupted';

/**
 * A generation a person asked for (Generate, Fix with AI or Update). It runs on the server, so the
 * page that started it can be closed (docs/05 section 13).
 */
export interface AIRun {
  id: string;
  document: DraftKind;
  action: 'generate' | 'fix' | 'update';
  /** What the run does, e.g. "Updating MCD-002". */
  what: string;
  draft?: string;
  role?: string;
  revision?: number;
  provider: string;
  model?: string;
  by: ActorRef;
  startedAt: string;
  state: RunState;
  /** The current or last try, from 1, and the most a run makes. */
  try: number;
  maxTries: number;
  /** The failed tries that were tried again. */
  retries: { at: string; kind: string; httpStatus?: number }[];
  /** While the run waits to try again. */
  nextTryAt?: string;
  endedAt?: string;
  /** Who canceled it. */
  endedBy?: ActorRef;
  /** What a done run saved. */
  result?: { draft: string; revision: number };
  /** Why a failed run saved nothing, shaped like the API's error body. */
  error?: { code: string; message: string; checks?: string[]; retryAfterSeconds?: number };
  canCancel: boolean;
}

/** A request's size before it is sent: what Contexta can compute without the provider. */
export interface RequestSize {
  /** Items sent in full. */
  full: number;
  /** Items sent as summaries, without their body. */
  summaries: number;
  bytes: number;
  /** E.g. "6 items in full, 9 as summaries, 42 KB". */
  text: string;
  /** The items taking the largest share, largest first. */
  largest: ItemShare[];
}

export interface ItemShare {
  itemId: string;
  title: string;
  bytes: number;
  percent: number;
  /** E.g. "BR-001 is 31% of this request". */
  text: string;
}

/** One row of a document's history. */
export interface DraftSummary {
  id: string;
  kind: DraftKind;
  role?: string;
  revision: number;
  status: DraftStatus;
  label: DraftLabel;
  active: boolean;
  freshness: Freshness;
  createdAt: string;
  createdBy: ActorRef;
  approvedAt?: string;
  approvals: Approval[];
  writtenBy: string;
  /** Whether the acting person may approve it now. */
  canApprove: boolean;
}

export interface DraftParagraph {
  /** e.g. backend.2, as named by warnings */
  entry: string;
  text: string;
  sources: string[];
}

export interface DraftWarning {
  entry?: string;
  kind: WarningKind;
  message: string;
}

export type SectionChange = 'new' | 'changed' | 'unchanged';

/** One draft in full, as reviewed on the draft page. */
export interface DraftView extends DraftSummary {
  productId: string;
  approvable: boolean;
  /** Why the draft can't be approved by anyone now. */
  notApprovable?: string;
  missing: MissingApprover[];
  rejection?: Rejection;
  inputs: { sourceFingerprint: string; sourceRevision: number };
  sources: { itemId: string; title: string; version: number; contentHash: string; scope?: string }[];
  /** The AI-written sections with their hashes, and how each compares with the active version. */
  sections: { id: DraftSectionId; title: string; hash: string; change?: SectionChange }[];
  /** Set when the draft is compared with an active version that isn't itself. */
  comparison: { against: string; sourceChanges: string[]; removedSections: { id: SectionId; title: string }[] } | null;
  answer: {
    /** "In short"; empty for role instructions. */
    summary: DraftParagraph[];
    sections: { id: DraftSectionId; title: string; paragraphs: DraftParagraph[] }[];
  };
  warnings: DraftWarning[];
  /** What the rules engine found when the draft was generated. */
  findings: {
    conflicts: MainContext['conflicts'];
    gaps: MainContext['gaps'];
    assumptions: NoteView[];
    openQuestions: NoteView[];
    staleLinks: LinkView[];
  };
  generation: {
    provider: string;
    model: string;
    modelVersion: string;
    promptVersion: string;
    usage: { input: number; output: number; thinking: number };
    durationMs: number;
  };
  contentHash: string;
  /** The document as reviewed and, once approved, exported. */
  markdown: string;
  /** The part of markdown that Contexta wrote without AI. */
  rulesEngine: string;
  permissions: DraftPermissions;
  /** The data notice for Fix and Update (provider and model), when the acting person may do either with AI. */
  notice?: DataNotice;
  /** A run is running for the product: nothing can be fixed or updated until it ends. */
  running?: boolean;
  /** A fix or an update of this draft, running or ended without saving. */
  run?: AIRun;
  /** Oldest first. */
  revisions: DraftRevision[];
  identity: 'simulated';
  identityNote: string;
  /** Role instructions: the main context and sections they were built from. */
  roleInputs?: {
    mainContext: { draft: string; contentHash: string; sourceFingerprint: string; promptVersion: string };
    mainContextSections: { id: DraftSectionId; title: string; hash: string }[];
    roleFingerprint: string;
    readingFingerprint?: string;
    dependencyFingerprint: string;
  };
  /** Role instructions: the active main context's own freshness. */
  mainContextFreshness?: Freshness;
  /** Role instructions: what they are and who approves them. */
  roleNote?: string;
}

// Role instructions (docs/05-one-draft-teams-role-scope.md, sections 4 and 5)

/** What people see for one role's instructions. */
export type RoleStatus = 'none' | 'no_context' | 'new_main_context' | 'waiting_for_approval' | 'approved_current' | 'approved_outdated';

/** One role on the Role instructions page. */
export interface RoleInstructionsRow {
  role: string;
  name: string;
  custom: boolean;
  /** Empty for a custom role saved before teams existed. */
  team: Team | '';
  status: RoleStatus;
  hasContext: boolean;
  /** The role's draft for the active main context, at revision. */
  draft?: string;
  revision?: number;
  /** The newest approved instructions, and the main context they were built from. */
  approved?: string;
  builtFrom?: string;
  /** Who approves the role's instructions: its team's supervisor. */
  approver?: string;
  canApprove: boolean;
  /** Shown with Generate when the active main context has no draft for the role. */
  notice?: string;
  generate: GenerateStatus;
  /** What the export is, or why the role gets the rules-engine view. */
  note: string;
  contextItems: number;
  /** Items the role reads from other roles, sent as summaries. */
  reading: number;
  dependencies: number;
  /** The export's file name. */
  file: string;
}

export interface RoleInstructionsView {
  productId: string;
  /** The active main context; null while none is approved. */
  mainContext: { draft: string; approvedAt: string; freshness: Freshness } | null;
  ai: AIStatus;
  /** A run is running for the product. */
  running: boolean;
  /** The latest role-instructions run of a role you are shown, unless it is done. */
  run?: AIRun;
  /** Only the roles you are shown. */
  roles: RoleInstructionsRow[];
  identity: 'simulated';
  /** Says that the list isn't access control without sign-in. */
  visibility: string;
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
  /** The AI-written draft the event is about, e.g. MCD-004. */
  draftId?: string;
  /** The role whose instructions the event is about. */
  role?: string;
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
  awaitingMergeProduct: number;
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
  /** Contributions awaiting merge that belong to the other supervisor's group. */
  leftAlone: ContributionSummary[];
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

/** A product feature may change any context; a technical feature never changes product context. */
export type FeatureKind = 'product' | 'technical';

/** One confirmation a feature's merge needs ("PM ✓ · EM: waiting"). */
export interface FeatureConfirmation {
  as: 'product_manager' | 'engineering_manager';
  asLabel: string;
  person?: ActorRef;
  confirmed: boolean;
  at?: string;
}

export interface FeatureRef {
  id: string;
  name: string;
  status: FeatureStatus;
}

export interface FeatureSummary {
  id: string;
  name: string;
  description: string;
  kind: FeatureKind;
  status: FeatureStatus;
  /** Open: the confirmations its merge needs. Merged: those that merged it. */
  confirmations: FeatureConfirmation[];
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
  /** canMerge: may confirm the merge now; mergesNow: that confirmation is the last one needed. */
  permissions: { canContribute: boolean; canMerge: boolean; mergesNow: boolean; canClose: boolean; canChangeKind: boolean };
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
  /** Categories of other roles' context this role reads, as summaries. */
  reads: Category[];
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
