import { screen, waitFor, within } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import {
  actors,
  baseRoutes,
  contributionDetail,
  featureDetail,
  itemSummary,
  noPermissions,
  pendingRevision,
  productSummaries,
  scheduledPayments,
} from '../../test/fixtures';
import { mockApi } from '../../test/mockApi';
import { renderApp } from '../../test/renderApp';

const noItems = { items: [], total: 0 };

describe('contributing context', () => {
  it('saves a new draft with its references and opens it for editing', async () => {
    const api = mockApi({
      ...baseRoutes(),
      'GET /api/products/bill/items': noItems,
      'POST /api/products/bill/contributions': () => ({ status: 201, body: contributionDetail() }),
      'GET /api/products/bill/contributions/CTR-009': contributionDetail(),
    });
    const { user } = renderApp('/p/bill/contribute/new', 'daniel-okafor');
    await screen.findByRole('heading', { name: 'New contribution' });

    await user.selectOptions(screen.getByRole('combobox', { name: 'Category' }), 'business_rule');
    // Business context is reviewed by the Product Manager, whatever the contributor's role.
    expect(screen.getByText('Reviewed by Maya Chen')).toBeInTheDocument();

    await user.selectOptions(screen.getByRole('combobox', { name: 'Capability' }), 'payments');
    await user.type(screen.getByRole('textbox', { name: 'Title' }), 'Saved biller limit');
    await user.type(screen.getByRole('textbox', { name: 'Summary' }), 'At most 50 billers.');
    await user.click(screen.getByRole('button', { name: 'Attach reference' }));
    await user.type(screen.getByRole('textbox', { name: 'Reference 1 label' }), 'PRD');
    await user.type(screen.getByRole('textbox', { name: 'Reference 1 URL' }), 'https://docs.example.com/prd');
    await user.click(screen.getByRole('button', { name: 'Save draft' }));

    await waitFor(() => expect(api.callsTo('POST', '/api/products/bill/contributions')).toHaveLength(1));
    const call = api.callsTo('POST', '/api/products/bill/contributions')[0]!;
    expect(call.actor).toBe('daniel-okafor');
    expect(call.body).toMatchObject({
      kind: 'create',
      contributorRole: 'backend-developer',
      item: {
        category: 'business_rule',
        capability: 'payments',
        title: 'Saved biller limit',
        summary: 'At most 50 billers.',
        owner: { personId: 'daniel-okafor', roleId: 'backend-developer' },
        references: [{ label: 'PRD', url: 'https://docs.example.com/prd' }],
      },
    });
    await waitFor(() => expect(screen.getByTestId('location')).toHaveTextContent('/p/bill/contribute/CTR-009'));
    expect(await screen.findByRole('heading', { name: 'Draft BR-009' })).toBeInTheDocument();
  });

  it('requires a category and title before saving', async () => {
    const api = mockApi({ ...baseRoutes(), 'GET /api/products/bill/items': noItems });
    const { user } = renderApp('/p/bill/contribute/new', 'daniel-okafor');
    await user.click(await screen.findByRole('button', { name: 'Save draft' }));
    expect(screen.getByText('Choose a category.')).toBeInTheDocument();
    expect(screen.getByText('Give the item a title.')).toBeInTheDocument();
    expect(api.callsTo('POST', '/api/products/bill/contributions')).toHaveLength(0);
  });

  it('shows validation errors returned by the server', async () => {
    mockApi({
      ...baseRoutes(),
      'GET /api/products/bill/items': noItems,
      'POST /api/products/bill/contributions': () => ({
        status: 422,
        body: { error: { code: 'validation_failed', message: 'Some fields need attention.', fields: [{ field: 'capability', message: 'is not a capability of Bill' }] } },
      }),
    });
    const { user } = renderApp('/p/bill/contribute/new', 'daniel-okafor');
    await screen.findByRole('heading', { name: 'New contribution' });
    await user.selectOptions(screen.getByRole('combobox', { name: 'Category' }), 'api_contract');
    await user.type(screen.getByRole('textbox', { name: 'Title' }), 'Refund endpoint');
    await user.click(screen.getByRole('button', { name: 'Save draft' }));

    expect(await screen.findByText('Some fields need attention:')).toBeInTheDocument();
    expect(screen.getAllByText('is not a capability of Bill').length).toBeGreaterThan(0);
    expect(screen.getByTestId('location')).toHaveTextContent('/p/bill/contribute/new');
  });

  it('saves and then submits a draft for review', async () => {
    const api = mockApi({
      ...baseRoutes(),
      'GET /api/products/bill/items': noItems,
      'GET /api/products/bill/contributions/CTR-009': contributionDetail(),
      'PUT /api/products/bill/contributions/CTR-009': () => ({ body: contributionDetail({ revision: 2 }) }),
      'POST /api/products/bill/contributions/CTR-009/submit': () => ({
        body: contributionDetail({
          status: 'pending_review',
          reviewer: actors.maya!,
          revision: 3,
          permissions: noPermissions,
        }),
      }),
    });
    const { user } = renderApp('/p/bill/contribute/CTR-009', 'daniel-okafor');
    await screen.findByRole('heading', { name: 'Draft BR-009' });
    await user.click(screen.getByRole('button', { name: 'Submit for review' }));

    await waitFor(() => expect(screen.getByTestId('location')).toHaveTextContent('/p/bill/reviews/CTR-009'));
    const writes = api.calls.filter((c) => c.method !== 'GET' && c.path.startsWith('/api/products/bill/contributions/CTR-009'));
    expect(writes.map((c) => `${c.method} ${c.path}`)).toEqual([
      'PUT /api/products/bill/contributions/CTR-009',
      'POST /api/products/bill/contributions/CTR-009/submit',
    ]);
    expect(writes[0]!.body).toMatchObject({ revision: 1, item: { title: 'Saved biller limit' } });
    expect(writes.every((c) => c.actor === 'daniel-okafor')).toBe(true);
  });

  it('shows the reviewer feedback when changes are requested', async () => {
    mockApi({
      ...baseRoutes(),
      'GET /api/products/bill/items': noItems,
      'GET /api/products/bill/contributions/CTR-009': contributionDetail({
        status: 'changes_requested',
        reviewer: actors.maya!,
        reviews: [{ reviewer: actors.maya!, decision: 'request_changes', feedback: 'Add the error responses.', at: '2026-10-14T10:00:00Z' }],
      }),
    });
    renderApp('/p/bill/contribute/CTR-009', 'daniel-okafor');
    expect(await screen.findByText('Maya Chen requested changes')).toBeInTheDocument();
    expect(screen.getByText('Add the error responses.')).toBeInTheDocument();
  });

  it('only lets product members contribute', async () => {
    mockApi({ ...baseRoutes(), 'GET /api/products/bill/items': noItems });
    renderApp('/p/bill/contribute/new', 'noah-kim');
    expect(await screen.findByText('Only members of Bill can contribute')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Save draft' })).not.toBeInTheDocument();
  });
});

describe('my work', () => {
  it('groups my contributions up to the merge and lists reviews assigned to me', async () => {
    mockApi({
      ...baseRoutes(),
      'GET /api/products/bill/contributions': {
        contributions: [
          contributionDetail({ id: 'CTR-009', status: 'draft' }),
          contributionDetail({ id: 'CTR-010', itemId: 'BR-010', title: 'Retry rule', status: 'awaiting_merge', reviewer: actors.maya!, decidedBy: actors.maya! }),
          contributionDetail({
            id: 'CTR-012',
            itemId: 'BR-012',
            title: 'Payment states',
            status: 'approved',
            mergedBy: actors.marcus!,
            mergedAt: '2026-10-14T11:00:00Z',
          }),
          contributionDetail({
            id: 'CTR-011',
            itemId: 'QA-011',
            title: 'Retry scenarios',
            status: 'pending_review',
            contributor: { ...actors.amara!, roleId: 'qa-engineer', roleName: 'QA Engineer' },
            reviewer: actors.daniel!,
          }),
        ],
      },
    });
    renderApp('/p/bill/contribute', 'daniel-okafor');
    expect(await screen.findByRole('heading', { name: 'My work' })).toBeInTheDocument();

    const waiting = await screen.findByRole('region', { name: 'Approved, awaiting merge (1)' });
    expect(within(waiting).getByRole('link', { name: /CTR-010/ })).toHaveAttribute('href', '/p/bill/reviews/CTR-010');
    expect(within(waiting).getByText(/Their group's supervisor merges them into main \(the Product Manager for product context, the Engineering Manager for the rest\)/)).toBeInTheDocument();
    const merged = screen.getByRole('region', { name: 'Merged or rejected (1)' });
    expect(within(merged).getByText('Merged')).toBeInTheDocument();
    expect(within(merged).getByText(/merged by Marcus Lee/)).toBeInTheDocument();
    expect(screen.getByRole('region', { name: 'Drafts (1)' })).toBeInTheDocument();

    // Amara's contribution is not Daniel's work, but its review is.
    const assigned = screen.getByRole('region', { name: 'Assigned to you' });
    expect(within(assigned).getByRole('link', { name: /CTR-011/ })).toHaveAttribute('href', '/p/bill/reviews/CTR-011');
    expect(screen.getAllByRole('link', { name: /CTR-011/ })).toHaveLength(1);
  });

  it('points the supervisor to the contributions waiting for the merge', async () => {
    mockApi({
      ...baseRoutes(),
      'GET /api/products': { products: productSummaries.map((p) => (p.id === 'bill' ? { ...p, awaitingMerge: 2 } : p)) },
      'GET /api/products/bill/contributions': { contributions: [] },
    });
    renderApp('/p/bill/contribute', 'marcus-lee');
    const assigned = await screen.findByRole('region', { name: 'Assigned to you' });
    expect(within(assigned).getByRole('link', { name: /2 approved contributions are waiting for you to merge/ })).toHaveAttribute(
      'href',
      '/p/bill/supervisor',
    );
  });

  it("points each supervisor only to their own group's contributions", async () => {
    mockApi({
      ...baseRoutes(),
      // One product contribution for the PM, none for the EM.
      'GET /api/products': { products: productSummaries.map((p) => (p.id === 'bill' ? { ...p, awaitingMerge: 1, awaitingMergeProduct: 1 } : p)) },
      'GET /api/products/bill/contributions': { contributions: [] },
    });
    renderApp('/p/bill/contribute', 'marcus-lee');
    await screen.findByRole('heading', { level: 1, name: 'My work' });
    expect(screen.queryByRole('region', { name: 'Assigned to you' })).not.toBeInTheDocument();
    expect(within(screen.getByRole('navigation', { name: 'Bill sections' })).queryByLabelText(/awaiting your merge/)).not.toBeInTheDocument();
  });
});

describe('contributing to a feature branch', () => {
  it('creates the draft in the feature and offers the feature\'s items as links', async () => {
    const api = mockApi({
      ...baseRoutes(),
      'GET /api/products/bill/features/scheduled-payments': featureDetail(),
      'GET /api/products/bill/items': {
        items: [itemSummary({ id: 'API-020', title: 'Schedule a payment', category: 'api_contract', official: false, feature: scheduledPayments })],
        total: 1,
      },
      'POST /api/products/bill/contributions': () => ({ status: 201, body: contributionDetail({ feature: scheduledPayments }) }),
      'GET /api/products/bill/contributions/CTR-009': contributionDetail({ feature: scheduledPayments }),
    });
    const { user } = renderApp('/p/bill/contribute/new?feature=scheduled-payments', 'daniel-okafor');
    expect(await screen.findByText(/In feature branch/)).toBeInTheDocument();
    expect(api.callsTo('GET', '/api/products/bill/items')[0]!.query.get('feature')).toBe('scheduled-payments');

    await user.selectOptions(screen.getByRole('combobox', { name: 'Category' }), 'business_rule');
    await user.type(screen.getByRole('textbox', { name: 'Title' }), 'Schedule window');
    await user.click(screen.getByRole('button', { name: 'Save draft' }));
    await waitFor(() => expect(api.callsTo('POST', '/api/products/bill/contributions')).toHaveLength(1));
    expect(api.callsTo('POST', '/api/products/bill/contributions')[0]!.body).toMatchObject({ kind: 'create', feature: 'scheduled-payments' });
    await waitFor(() => expect(screen.getByTestId('location')).toHaveTextContent('/p/bill/contribute/CTR-009'));
    expect(await screen.findByText(/In feature branch/)).toBeInTheDocument();
  });

  it('starts a revision from the feature\'s version of the item', async () => {
    const featureVersion = pendingRevision().baseItem!;
    const api = mockApi({
      ...baseRoutes(),
      'GET /api/products/bill/features/scheduled-payments': featureDetail(),
      'GET /api/products/bill/items': { items: [], total: 0 },
      'GET /api/products/bill/items/INT-001': {
        ...itemSummary({ id: 'INT-001', title: 'Provider timeouts in the feature', category: 'integration', official: false, feature: scheduledPayments }),
        body: featureVersion.body,
        references: [],
        assumptions: [],
        openQuestions: [],
        provenance: { kind: 'human', author: actors.daniel! },
        outgoing: [],
        incoming: [],
        contributions: [],
        history: [],
        permissions: { canProposeChange: true, canArchive: false, canVerifyLinks: false },
      },
      'POST /api/products/bill/contributions': () => ({ status: 201, body: pendingRevision({ status: 'draft', feature: scheduledPayments }) }),
    });
    renderApp('/p/bill/contribute/new?revise=INT-001&feature=scheduled-payments', 'daniel-okafor');
    expect(await screen.findByRole('textbox', { name: 'Title' })).toHaveValue('Provider timeouts in the feature');
    expect(api.callsTo('GET', '/api/products/bill/items/INT-001')[0]!.query.get('feature')).toBe('scheduled-payments');
    expect(screen.getByText(/You are revising the feature's version of INT-001/)).toBeInTheDocument();
  });
});
