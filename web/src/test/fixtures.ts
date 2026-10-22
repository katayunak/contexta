import type {
  ActiveVersion,
  ActorRef,
  AIRun,
  Approval,
  ContextGraph,
  ContributionDetail,
  DraftSummary,
  DraftView,
  FeatureDetail,
  FeatureRef,
  GenerateStatus,
  ItemFields,
  ItemSummary,
  MainContext,
  Meta,
  MissingApprover,
  OpenDraft,
  Overview,
  Person,
  ProductDetail,
  ProductSummary,
  RequestSize,
  RoleInstructionsRow,
  RoleInstructionsView,
  RoleView,
} from '../api/types';

const productTeam = ['product-manager', 'associate-product-manager', 'designer'];
const role = (id: string, name: string, custom = false): RoleView => {
  const team = productTeam.includes(id) ? 'product' : 'tech';
  return { id, name, description: '', custom, team, teamTitle: team === 'product' ? 'Product team' : 'Tech team', memberCount: 1 };
};

export const actors: Record<string, ActorRef> = {
  maya: { id: 'maya-chen', name: 'Maya Chen', kind: 'human' },
  marcus: { id: 'marcus-lee', name: 'Marcus Lee', kind: 'human' },
  daniel: { id: 'daniel-okafor', name: 'Daniel Okafor', kind: 'human' },
  amara: { id: 'amara-nwosu', name: 'Amara Nwosu', kind: 'human' },
  noah: { id: 'noah-kim', name: 'Noah Kim', kind: 'human' },
};

export const billDetail: ProductDetail = {
  id: 'bill',
  name: 'Bill',
  description: 'Pay bills from one place.',
  brief: { problem: 'Late fees.', targetUsers: 'Retail customers.', goals: ['Pay on time'], scope: [], nonGoals: [] },
  productManager: { ...actors.maya!, roleId: 'product-manager', roleName: 'Product Manager' },
  supervisor: { ...actors.marcus!, roleName: 'Engineering Manager' },
  supervisorTitle: 'Engineering Manager',
  localOnly: false,
  roles: [
    role('product-manager', 'Product Manager'),
    role('engineering-manager', 'Engineering Manager'),
    role('backend-developer', 'Backend Developer'),
    role('qa-engineer', 'QA Engineer'),
    role('designer', 'Product Designer'),
  ],
  missingTemplates: [
    {
      id: 'associate-product-manager',
      name: 'Associate Product Manager',
      description: 'User needs, acceptance criteria and feature-level scope, under the Product Manager.',
      team: 'product',
      teamTitle: 'Product team',
    },
  ],
  capabilities: [
    { id: 'payments', name: 'Payments', description: 'Paying bills.', itemCount: 3 },
    { id: 'biller-management', name: 'Biller management', description: '', itemCount: 0 },
  ],
  team: [
    { person: actors.maya!, roles: [{ id: 'product-manager', name: 'Product Manager' }], isProductManager: true, isSupervisor: false, ownedItems: 2 },
    { person: actors.marcus!, roles: [{ id: 'engineering-manager', name: 'Engineering Manager' }], isProductManager: false, isSupervisor: true, ownedItems: 0 },
    { person: actors.daniel!, roles: [{ id: 'backend-developer', name: 'Backend Developer' }], isProductManager: false, isSupervisor: false, ownedItems: 1 },
    { person: actors.amara!, roles: [{ id: 'qa-engineer', name: 'QA Engineer' }], isProductManager: false, isSupervisor: false, ownedItems: 0 },
  ],
  createdAt: '2026-06-02T09:00:00Z',
  createdBy: actors.maya!,
};

export const walletDetail: ProductDetail = {
  ...billDetail,
  id: 'wallet',
  name: 'Wallet',
  description: 'Keep cards in one place.',
  productManager: { ...actors.noah!, roleId: 'product-manager', roleName: 'Product Manager' },
  supervisor: { ...actors.daniel!, roleName: 'Tech Lead' },
  supervisorTitle: 'Tech Lead',
  roles: [...billDetail.roles, role('tech-lead', 'Tech Lead', true)],
  team: [
    { person: actors.noah!, roles: [{ id: 'product-manager', name: 'Product Manager' }], isProductManager: true, isSupervisor: false, ownedItems: 1 },
    { person: actors.daniel!, roles: [{ id: 'tech-lead', name: 'Tech Lead' }], isProductManager: false, isSupervisor: true, ownedItems: 0 },
  ],
};

const summary = (p: ProductDetail, approvedItems: number, pendingReviews: number, awaitingMerge = 0, openFeatures = 0): ProductSummary => ({
  id: p.id,
  name: p.name,
  description: p.description,
  productManager: p.productManager,
  supervisor: p.supervisor,
  localOnly: p.localOnly,
  memberCount: p.team.length,
  capabilityCount: p.capabilities.length,
  approvedItems,
  pendingReviews,
  awaitingMerge,
  awaitingMergeProduct: 0,
  openFeatures,
  health: { level: 'attention', headline: 'Needs attention', reasons: ['2 conflicting decisions'] },
});

export const productSummaries: ProductSummary[] = [summary(billDetail, 21, 1), summary(walletDetail, 2, 1)];

export const people: Person[] = [
  {
    ...actors.maya!,
    products: [{ productId: 'bill', productName: 'Bill', roles: [{ id: 'product-manager', name: 'Product Manager' }], isProductManager: true, isSupervisor: false }],
  },
  {
    ...actors.marcus!,
    products: [{ productId: 'bill', productName: 'Bill', roles: [{ id: 'engineering-manager', name: 'Engineering Manager' }], isProductManager: false, isSupervisor: true }],
  },
  {
    ...actors.daniel!,
    products: [
      { productId: 'bill', productName: 'Bill', roles: [{ id: 'backend-developer', name: 'Backend Developer' }], isProductManager: false, isSupervisor: false },
      { productId: 'wallet', productName: 'Wallet', roles: [{ id: 'tech-lead', name: 'Tech Lead' }], isProductManager: false, isSupervisor: true },
    ],
  },
  {
    ...actors.amara!,
    products: [{ productId: 'bill', productName: 'Bill', roles: [{ id: 'qa-engineer', name: 'QA Engineer' }], isProductManager: false, isSupervisor: false }],
  },
  {
    ...actors.noah!,
    products: [{ productId: 'wallet', productName: 'Wallet', roles: [{ id: 'product-manager', name: 'Product Manager' }], isProductManager: true, isSupervisor: false }],
  },
];

export const meta: Meta = {
  version: 'test',
  storage: { mode: 'local', label: 'Local file storage', description: 'Stored in .contexta.', githubConfigured: false },
};

/** Routes every product page needs: people, products, product details and meta. */
export function baseRoutes() {
  return {
    'GET /api/people': { people },
    'GET /api/products': { products: productSummaries },
    'GET /api/products/bill': billDetail,
    'GET /api/products/wallet': walletDetail,
    'GET /api/meta': meta,
  };
}

export function itemSummary(partial: Partial<ItemSummary> & Pick<ItemSummary, 'id' | 'title'>): ItemSummary {
  return {
    summary: `${partial.title}.`,
    category: 'business_rule',
    capability: 'payments',
    platforms: [],
    owner: { ...actors.maya!, roleId: 'product-manager', roleName: 'Product Manager' },
    status: 'approved',
    official: true,
    lifecycle: 'active',
    epistemic: 'decided',
    validation: { state: 'validated', currentBy: ['QA-001'], outdatedBy: [] },
    version: 1,
    contentHash: 'abc123def456',
    staleLinkCount: 0,
    linkCount: 0,
    openQuestionCount: 0,
    facts: [],
    ...partial,
  };
}

export const emptyItemFields: ItemFields = {
  title: '',
  summary: '',
  body: '',
  capability: 'payments',
  category: 'business_rule',
  platforms: [],
  owner: { personId: 'daniel-okafor', roleId: 'backend-developer' },
  epistemic: 'decided',
  lifecycle: 'active',
  references: [],
  facts: [],
  relations: [],
  assumptions: [],
  openQuestions: [],
};

export function contributionDetail(partial: Partial<ContributionDetail> = {}): ContributionDetail {
  return {
    id: 'CTR-009',
    kind: 'create',
    itemId: 'BR-009',
    title: 'Saved biller limit',
    category: 'business_rule',
    capability: 'payments',
    platforms: [],
    summary: '',
    status: 'draft',
    contributor: { ...actors.daniel!, roleId: 'backend-developer', roleName: 'Backend Developer' },
    reviewer: null,
    baseVersion: 0,
    revision: 1,
    createdAt: '2026-10-14T09:00:00Z',
    updatedAt: '2026-10-14T09:00:00Z',
    pullRequest: null,
    undecidedRelations: 0,
    item: { ...emptyItemFields, title: 'Saved biller limit', summary: 'At most 50 billers.' },
    currentVersion: 0,
    outdated: false,
    reviews: [],
    factChanges: [],
    relationProposals: [],
    reviewerCandidates: [],
    permissions: {
      canEdit: true,
      canSubmit: true,
      canReview: false,
      canAssign: false,
      canArchive: true,
      canMerge: false,
      canSendBack: false,
      canDecideRelations: false,
    },
    ...partial,
  };
}

/** Permissions of someone who can only read a contribution. */
export const noPermissions: ContributionDetail['permissions'] = {
  canEdit: false,
  canSubmit: false,
  canReview: false,
  canAssign: false,
  canArchive: false,
  canMerge: false,
  canSendBack: false,
  canDecideRelations: false,
};

/** A pending revision of INT-001 (the 5 s → 8 s timeout change), reviewed by Marcus. */
export function pendingRevision(partial: Partial<ContributionDetail> = {}): ContributionDetail {
  const before: ItemFields = {
    ...emptyItemFields,
    title: 'Provider timeouts and retries',
    summary: 'Submit calls time out after 5 seconds.',
    category: 'integration',
    capability: 'payments',
    facts: [{ key: 'provider.submit_timeout_seconds', value: '5' }],
    body: 'Submit: 5 s',
  };
  return contributionDetail({
    id: 'CTR-001',
    kind: 'update',
    itemId: 'INT-001',
    title: 'Provider timeouts and retries',
    category: 'integration',
    summary: 'BillerHub latency rose to 7.2 s.',
    status: 'pending_review',
    reviewer: actors.marcus!,
    reviewerReason: 'Engineering Manager reviews technical context',
    baseVersion: 4,
    currentVersion: 4,
    revision: 3,
    submittedAt: '2026-10-13T10:05:00Z',
    baseItem: before,
    item: {
      ...before,
      summary: 'Submit calls time out after 8 seconds.',
      facts: [{ key: 'provider.submit_timeout_seconds', value: '8' }],
      body: 'Submit: 8 s',
    },
    factChanges: [{ key: 'provider.submit_timeout_seconds', before: '5', after: '8' }],
    permissions: noPermissions,
    ...partial,
  });
}

export function mainContext(partial: Partial<MainContext> = {}): MainContext {
  const sections: MainContext['sections'] = [
    { id: 'purpose', title: 'Product purpose', missing: false, entries: [{ itemId: 'GOAL-001', version: 1, title: 'Pay bills on time', summary: 'One place to pay.', category: 'product_goal', capability: 'payments', platforms: [], epistemic: 'decided', facts: [], staleLinks: 0 }] },
    { id: 'users', title: 'Users and needs', missing: true, entries: [] },
    { id: 'scope', title: 'Scope', missing: true, entries: [] },
    {
      id: 'business_rules',
      title: 'Business rules and decisions',
      missing: false,
      entries: [{ itemId: 'BR-002', version: 3, title: 'Duplicate payment detection', summary: 'Ten-minute window.', category: 'business_rule', capability: 'payments', platforms: [], epistemic: 'decided', facts: [{ key: 'duplicate.window_minutes', value: '10' }], staleLinks: 0 }],
    },
    { id: 'capabilities', title: 'Capabilities', missing: false, entries: [] },
    { id: 'ux', title: 'UX and user flows', missing: true, entries: [] },
    { id: 'engineering', title: 'Engineering practices', missing: true, entries: [] },
    { id: 'backend', title: 'Backend', missing: true, entries: [] },
    { id: 'clients', title: 'Frontend and mobile', missing: true, entries: [] },
    {
      id: 'qa_acceptance',
      title: 'QA and acceptance criteria',
      missing: false,
      entries: [{ itemId: 'QA-002', version: 2, title: 'Duplicate payment scenarios', summary: 'Scenarios.', category: 'qa_scenario', capability: 'payments', platforms: [], epistemic: 'decided', facts: [{ key: 'duplicate.window_minutes', value: '5' }], staleLinks: 1 }],
    },
  ];
  return {
    productId: 'bill',
    revision: 4,
    generatedAt: '2026-10-14T09:00:00Z',
    trigger: 'CTR-001 approved',
    generator: 'deterministic-v1',
    fingerprint: '0123456789abcdef',
    sources: [
      { itemId: 'GOAL-001', title: 'Pay bills on time', version: 1, contentHash: 'aaaaaaaaaaaa' },
      { itemId: 'BR-002', title: 'Duplicate payment detection', version: 3, contentHash: 'bbbbbbbbbbbb' },
      { itemId: 'QA-002', title: 'Duplicate payment scenarios', version: 2, contentHash: 'cccccccccccc' },
    ],
    sections,
    capabilities: [
      { id: 'payments', name: 'Payments', description: '', itemIds: ['GOAL-001', 'BR-002', 'QA-002'], missing: false },
      { id: 'biller-management', name: 'Biller management', description: '', itemIds: [], missing: true },
    ],
    assumptions: [],
    openQuestions: [{ itemId: 'BR-003', itemTitle: 'Retrying after a timeout', owner: actors.maya!, text: 'May customers retry while processing?' }],
    conflicts: [
      {
        key: 'duplicate.window_minutes',
        claims: [
          { itemId: 'BR-002', itemTitle: 'Duplicate payment detection', version: 3, value: '10' },
          { itemId: 'QA-002', itemTitle: 'Duplicate payment scenarios', version: 2, value: '5' },
        ],
      },
    ],
    gaps: [{ kind: 'capability_without_context', section: 'capabilities', capabilityId: 'biller-management', message: 'Capability "Biller management" has no approved context.' }],
    staleLinks: [
      { from: 'QA-002', to: 'BR-002', type: 'validates', pinnedVersion: 2, currentVersion: 3, stale: true, staleReason: 'BR-002 changed from v2 to v3 after QA-002 was last checked against it.' },
    ],
    coverage: {
      covered: sections.filter((s) => !s.missing).length,
      total: sections.length,
      missing: sections.filter((s) => s.missing).map((s) => ({ id: s.id, title: s.title })),
    },
    identity: 'simulated',
    ...partial,
  };
}

export function overview(partial: Partial<Overview> = {}): Overview {
  return {
    product: billDetail,
    health: { level: 'attention', headline: 'Needs attention', reasons: ['1 conflicting decision'] },
    counts: {
      approved: 3,
      deprecated: 0,
      archived: 0,
      drafts: 1,
      pendingReview: 1,
      changesRequested: 0,
      awaitingMerge: 0,
      awaitingMergeProduct: 0,
      openFeatures: 0,
      rejected: 0,
      staleLinks: 1,
      openQuestions: 1,
      assumptions: 0,
      conflicts: 1,
      missingSections: 5,
      gaps: 6,
      issues: 0,
    },
    mainContext: mainContext(),
    pendingReviews: [],
    issues: [],
    recentActivity: [],
    ...partial,
  };
}

export const scheduledPayments: FeatureRef = { id: 'scheduled-payments', name: 'Scheduled payments', status: 'open' };

/** The open "Scheduled payments" feature branch, started by Daniel, with nothing blocking its merge. */
export function featureDetail(partial: Partial<FeatureDetail> = {}): FeatureDetail {
  return {
    id: 'scheduled-payments',
    name: 'Scheduled payments',
    description: 'Pay a bill on a chosen date.',
    kind: 'product',
    status: 'open',
    confirmations: [{ as: 'engineering_manager', asLabel: 'Engineering Manager', person: actors.marcus!, confirmed: false }],
    createdBy: actors.daniel!,
    createdAt: '2026-10-14T09:00:00Z',
    updatedAt: '2026-10-14T10:00:00Z',
    counts: { drafts: 0, pendingReview: 0, changesRequested: 0, approved: 2, merged: 0, rejected: 0, archived: 0 },
    changedItems: 2,
    openWork: 0,
    conflicts: 0,
    platforms: ['backend'],
    contributors: [actors.daniel!],
    contributions: [],
    changes: [],
    context: mainContext({ revision: 0, trigger: 'Main plus the approved changes of Scheduled payments' }),
    mergeBlockers: [],
    activity: [],
    permissions: { canContribute: true, canMerge: false, mergesNow: false, canClose: false, canChangeKind: false },
    ...partial,
  };
}

/** Bill's main context as a graph: five approved items, and with drafts one proposed item. */
export function contextGraph(drafts = false): ContextGraph {
  const goal = { ...itemSummary({ id: 'GOAL-001', title: 'Pay bills on time', category: 'product_goal' }), section: 'purpose' as const, ghost: false };
  const rule = {
    ...itemSummary({ id: 'BR-002', title: 'Duplicate payment detection', version: 3, facts: [{ key: 'duplicate.window_minutes', value: '10' }] }),
    section: 'business_rules' as const,
    ghost: false,
  };
  const api = {
    ...itemSummary({ id: 'API-003', title: 'Create payment', category: 'api_contract', capability: '', platforms: ['backend'] }),
    section: 'backend' as const,
    ghost: false,
  };
  const mobile = {
    ...itemSummary({ id: 'MOB-001', title: 'Payment confirmation screen', category: 'client_behavior', platforms: ['android', 'ios'] }),
    section: 'clients' as const,
    ghost: false,
  };
  const qa = {
    ...itemSummary({ id: 'QA-002', title: 'Duplicate payment scenarios', category: 'qa_scenario', version: 2, staleLinkCount: 1 }),
    section: 'qa_acceptance' as const,
    ghost: false,
  };
  const ghost = {
    ...itemSummary({ id: 'BR-004', title: 'Biller cut-off times', status: 'draft', official: false, version: 0, contributionId: 'CTR-002', capability: 'biller-management' }),
    section: 'business_rules' as const,
    ghost: true,
  };
  const section = (id: ContextGraph['sections'][number]['id'], title: string, itemIds: string[]) => ({ id, title, missing: itemIds.length === 0, itemIds });
  return {
    center: {
      revision: 4,
      generatedAt: '2026-10-14T09:00:00Z',
      trigger: 'CTR-001 merged',
      itemCount: 5,
      health: { level: 'attention', headline: 'Needs attention', reasons: ['1 conflicting decision', '1 stale relationship'] },
      conflicts: 1,
      staleLinks: 1,
      gaps: 2,
    },
    sections: [
      section('purpose', 'Product purpose', ['GOAL-001']),
      section('users', 'Users and needs', []),
      section('scope', 'Scope', []),
      section('business_rules', 'Business rules and decisions', ['BR-002']),
      {
        id: 'capabilities',
        title: 'Capabilities',
        missing: false,
        itemIds: [],
        capabilities: [
          { id: 'payments', name: 'Payments', description: '', itemIds: ['GOAL-001', 'BR-002', 'MOB-001', 'QA-002'], missing: false },
          { id: 'biller-management', name: 'Biller management', description: '', itemIds: [], missing: true },
        ],
      },
      section('ux', 'UI/UX and user flows', []),
      section('engineering', 'Engineering practices', []),
      section('backend', 'Backend', ['API-003']),
      section('clients', 'Frontend and mobile', ['MOB-001']),
      section('qa_acceptance', 'QA and acceptance criteria', ['QA-002']),
    ],
    items: drafts ? [goal, rule, api, mobile, qa, ghost] : [goal, rule, api, mobile, qa],
    links: [
      { from: 'API-003', to: 'BR-002', type: 'implements', pinnedVersion: 3, currentVersion: 3, stale: false },
      { from: 'MOB-001', to: 'API-003', type: 'depends_on', pinnedVersion: 1, currentVersion: 1, stale: false },
      {
        from: 'QA-002',
        to: 'BR-002',
        type: 'validates',
        pinnedVersion: 2,
        currentVersion: 3,
        stale: true,
        staleReason: 'BR-002 changed from v2 to v3 after QA-002 was last checked against it.',
      },
      ...(drafts ? [{ from: 'BR-004', to: 'GOAL-001', type: 'depends_on' as const, pinnedVersion: 1, currentVersion: 1, stale: false, ghost: true }] : []),
    ],
  };
}

// AI-written main context (docs/04-ai-main-context.md). Maya is Bill's Product
// Manager and Marcus its supervisor (Engineering Manager): the two approvals.

export const approvals: Record<'pm' | 'supervisor', Approval> = {
  pm: { person: actors.maya!, as: 'product_manager', asLabel: 'Product Manager', at: '2026-10-16T10:00:00Z' },
  supervisor: { person: actors.marcus!, as: 'supervisor', asLabel: 'Engineering Manager', at: '2026-10-16T11:00:00Z' },
};

export const missingApprovers: Record<'pm' | 'supervisor', MissingApprover> = {
  pm: { as: 'product_manager', asLabel: 'Product Manager', person: actors.maya! },
  supervisor: { as: 'supervisor', asLabel: 'Engineering Manager', person: actors.marcus! },
};

const current = { current: true, reasons: [] };

/** MCD-001, approved by Maya and Marcus, current. */
export function activeVersion(partial: Partial<ActiveVersion> = {}): ActiveVersion {
  return {
    draft: 'MCD-001',
    approvedAt: '2026-10-16T11:00:00Z',
    approvals: [approvals.pm, approvals.supervisor],
    freshness: current,
    writtenBy: 'gemini / gemini-2.5-flash-001 / main-context-v1',
    ...partial,
  };
}

/** MCD-002, approved by Maya and waiting for Marcus. */
export function openDraft(partial: Partial<OpenDraft> = {}): OpenDraft {
  return {
    draft: 'MCD-002',
    revision: 1,
    label: 'waiting_for_approval',
    freshness: current,
    approvals: [approvals.pm],
    missing: [missingApprovers.supervisor],
    permissions: { canApprove: false, canFix: true, canUpdate: false, reason: "You already approved MCD-002; it needs another person's approval." },
    ...partial,
  };
}

/** Gemini is on and the acting lead may generate from Bill's three approved items. */
export function generateStatus(partial: Partial<GenerateStatus> = {}): GenerateStatus {
  return { enabled: true, provider: 'gemini', model: 'gemini-2.5-flash', allowed: true, running: false, items: 3, ...partial };
}

/** Maya generating Bill's main context on the server, at its first try. */
export function aiRun(partial: Partial<AIRun> = {}): AIRun {
  return {
    id: 'RUN-1a2b3c',
    document: 'main_context',
    action: 'generate',
    what: 'Generating the main context',
    provider: 'gemini',
    model: 'gemini-2.5-flash',
    by: actors.maya!,
    startedAt: new Date(Date.now() - 72_000).toISOString(),
    state: 'running',
    try: 1,
    maxTries: 4,
    retries: [],
    canCancel: true,
    ...partial,
  };
}

const rulesEngine =
  'Contexta wrote this part from the same approved items, without AI.\n\n### Key facts\n\n' +
  '- `duplicate.window_minutes` = 10 (BR-002 v3 · conflict, see below)\n- `duplicate.window_minutes` = 5 (QA-002 v2 · conflict, see below)\n';

/**
 * MCD-002: a new draft waiting for both approvals, compared with the active
 * MCD-001. Its business rules changed, QA is new and "In short" is the same.
 */
export function draftView(partial: Partial<DraftView> = {}): DraftView {
  const mc = mainContext();
  return {
    id: 'MCD-002',
    kind: 'main_context',
    revision: 1,
    status: 'ready',
    label: 'waiting_for_approval',
    active: false,
    freshness: current,
    createdAt: '2026-10-17T08:00:00Z',
    createdBy: actors.maya!,
    approvals: [],
    writtenBy: 'gemini / gemini-2.5-flash-001 / main-context-v1',
    canApprove: true,
    productId: 'bill',
    approvable: true,
    missing: [missingApprovers.pm, missingApprovers.supervisor],
    inputs: { sourceFingerprint: '0123456789abcdef', sourceRevision: 4 },
    sources: mc.sources,
    sections: [
      { id: 'summary', title: 'In short', hash: 'h-summary', change: 'unchanged' },
      { id: 'business_rules', title: 'Business rules and decisions', hash: 'h-rules-2', change: 'changed' },
      { id: 'qa_acceptance', title: 'QA and acceptance criteria', hash: 'h-qa', change: 'new' },
    ],
    comparison: { against: 'MCD-001', sourceChanges: ['BR-002 v2 → v3', 'QA-002 added'], removedSections: [] },
    answer: {
      summary: [{ entry: 'summary.1', text: 'Bill lets customers pay their bills from one place.', sources: ['GOAL-001'] }],
      sections: [
        {
          id: 'business_rules',
          title: 'Business rules and decisions',
          paragraphs: [{ entry: 'business_rules.1', text: 'Duplicate payments are detected within a time window.', sources: ['BR-002'] }],
        },
        {
          id: 'qa_acceptance',
          title: 'QA and acceptance criteria',
          paragraphs: [{ entry: 'qa_acceptance.1', text: 'QA checks duplicate payments within 5 minutes.', sources: ['QA-002'] }],
        },
      ],
    },
    warnings: [
      { entry: 'qa_acceptance.1', kind: 'conflict_side', message: 'Mentions 5 for duplicate.window_minutes, one side of a conflict.' },
      { kind: 'uncited_item', message: 'No paragraph cites BR-003.' },
    ],
    findings: { conflicts: mc.conflicts, gaps: [], assumptions: [], openQuestions: mc.openQuestions, staleLinks: [] },
    generation: {
      provider: 'gemini',
      model: 'gemini-2.5-flash',
      modelVersion: 'gemini-2.5-flash-001',
      promptVersion: 'main-context-v1',
      usage: { input: 1200, output: 300, thinking: 80 },
      durationMs: 4200,
    },
    contentHash: 'c0ffee',
    markdown: '# Bill: main context\n\n## In short\n\nBill lets customers pay their bills from one place. [GOAL-001 v1]\n\n## From the rules engine\n\n' + rulesEngine,
    rulesEngine,
    permissions: { canApprove: true, canFix: true, canUpdate: false },
    revisions: [],
    identity: 'simulated',
    identityNote: "Approvals are recorded for the person selected in Acting as. Without sign-in, Contexta can't verify that two different people approved.",
    ...partial,
  };
}

/** MCD-001, the active version: approved by Maya and Marcus, before BR-002 v3. */
export function activeDraft(partial: Partial<DraftView> = {}): DraftView {
  return draftView({
    id: 'MCD-001',
    status: 'approved',
    label: 'active',
    active: true,
    createdAt: '2026-10-16T09:00:00Z',
    approvedAt: '2026-10-16T11:00:00Z',
    approvals: [approvals.pm, approvals.supervisor],
    canApprove: false,
    approvable: false,
    notApprovable: 'MCD-001 is already approved.',
    missing: [],
    sources: [
      { itemId: 'GOAL-001', title: 'Pay bills on time', version: 1, contentHash: 'aaaaaaaaaaaa' },
      { itemId: 'BR-002', title: 'Duplicate payment detection', version: 2, contentHash: 'bbbbbbbbbbb2' },
    ],
    sections: [
      { id: 'summary', title: 'In short', hash: 'h-summary' },
      { id: 'business_rules', title: 'Business rules and decisions', hash: 'h-rules-1' },
    ],
    comparison: null,
    answer: {
      summary: [{ entry: 'summary.1', text: 'Bill lets customers pay their bills from one place.', sources: ['GOAL-001'] }],
      sections: [
        {
          id: 'business_rules',
          title: 'Business rules and decisions',
          paragraphs: [{ entry: 'business_rules.1', text: 'Duplicate payments are blocked for ten minutes.', sources: ['BR-002'] }],
        },
      ],
    },
    warnings: [],
    permissions: { canApprove: false, canFix: false, canUpdate: false, reason: 'MCD-001 is already approved.', fixReason: 'MCD-001 is approved and never changes.' },
    ...partial,
  });
}

/** The history row of a draft. */
export function draftSummary(d: DraftView): DraftSummary {
  const { id, kind, role, revision, status, label, active, freshness, createdAt, createdBy, approvedAt, approvals: a, writtenBy, canApprove } = d;
  return { id, kind, role, revision, status, label, active, freshness, createdAt, createdBy, approvedAt, approvals: a, writtenBy, canApprove };
}

/** A request's size as the data notice shows it. */
export function requestSize(partial: Partial<RequestSize> = {}): RequestSize {
  return {
    full: 2,
    summaries: 3,
    bytes: 9216,
    text: '2 items in full, 3 as summaries, 9 KB',
    largest: [{ itemId: 'BR-002', title: 'Duplicate payment detection', bytes: 2850, percent: 31, text: 'BR-002 is 31% of this request' }],
    ...partial,
  };
}

/**
 * RID-003: the Backend Developer instructions built from the active MCD-001,
 * waiting for Marcus, the Engineering Manager.
 */
export function roleDraftView(partial: Partial<DraftView> = {}): DraftView {
  return draftView({
    id: 'RID-003',
    kind: 'role_instructions',
    role: 'backend-developer',
    label: 'waiting_for_approval',
    writtenBy: 'gemini / gemini-2.5-flash-001 / role-instructions-v3',
    missing: [{ as: 'supervisor', asLabel: 'Engineering Manager', person: actors.marcus! }],
    sections: [
      { id: 'role_scope', title: 'Role and scope', hash: 'h-scope' },
      { id: 'requirements', title: 'Requirements and decisions', hash: 'h-req' },
    ],
    comparison: null,
    answer: {
      summary: [],
      sections: [
        {
          id: 'role_scope',
          title: 'Role and scope',
          paragraphs: [{ entry: 'role_scope.1', text: 'The backend developer builds the payment APIs of Bill.', sources: ['API-001'] }],
        },
        {
          id: 'requirements',
          title: 'Requirements and decisions',
          paragraphs: [
            { entry: 'requirements.1', text: 'Block duplicate payments within ten minutes.', sources: ['BR-002'] },
            { entry: 'requirements.2', text: 'Retry failed payments three times.', sources: ['INT-001'] },
          ],
        },
      ],
    },
    warnings: [],
    markdown: '# Bill: Backend Developer instructions\n',
    roleNote: "AI-written from the approved main context MCD-001; waiting for the Engineering Manager's approval.",
    permissions: { canApprove: true, canFix: true, canUpdate: false },
    notice: { provider: 'gemini', model: 'gemini-2.5-flash' },
    ...partial,
  });
}

/** The Backend Developer row: RID-003 waits for Marcus. */
export function roleRow(partial: Partial<RoleInstructionsRow> = {}): RoleInstructionsRow {
  return {
    role: 'backend-developer',
    name: 'Backend Developer',
    custom: false,
    team: 'tech',
    status: 'waiting_for_approval',
    hasContext: true,
    draft: 'RID-003',
    revision: 1,
    approver: 'Engineering Manager',
    canApprove: true,
    generate: generateStatus({ allowed: false, reason: 'RID-003 already holds the Backend Developer instructions for MCD-001; fix it instead.' }),
    note: "RID-003 (revision 1) waits for the Engineering Manager's approval.",
    contextItems: 2,
    reading: 3,
    dependencies: 1,
    file: 'bill-backend-developer-instructions.md',
    ...partial,
  };
}

/** Bill's role instructions as Marcus, the Engineering Manager, sees them: the tech team's roles. */
export function roleInstructionsView(partial: Partial<RoleInstructionsView> = {}): RoleInstructionsView {
  return {
    productId: 'bill',
    mainContext: { draft: 'MCD-001', approvedAt: '2026-10-16T11:00:00Z', freshness: { current: true, reasons: [] } },
    ai: { enabled: true, provider: 'gemini', model: 'gemini-2.5-flash' },
    running: false,
    roles: [
      roleRow(),
      roleRow({
        role: 'qa-engineer',
        name: 'QA Engineer',
        status: 'new_main_context',
        draft: undefined,
        revision: undefined,
        canApprove: false,
        notice: 'MCD-001 was approved on 2026-10-16. Generate the QA Engineer instructions for it.',
        generate: generateStatus({ items: 4, request: requestSize({ text: '1 item in full, 3 as summaries, 6 KB' }), basedOn: 'MCD-001' }),
        note: 'There are no role instructions for MCD-001 yet. The role\'s members or the Engineering Manager can generate them, and the Engineering Manager approves them.',
        file: 'bill-qa-engineer-instructions.md',
      }),
    ],
    identity: 'simulated',
    visibility:
      "Each role's instructions are shown to its members and its team's supervisor: the Product Manager for the product team, the Engineering Manager for the tech team. Without sign-in, anyone can act as anyone, so this only decides what each person is shown.",
    ...partial,
  };
}
