import { screen, waitFor } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import { actors, baseRoutes, contributionDetail } from '../../test/fixtures';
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
          permissions: { canEdit: false, canSubmit: false, canReview: false, canAssign: false, canArchive: false },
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
