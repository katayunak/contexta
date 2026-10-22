import { screen, waitFor, within } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import type { FeatureSummary } from '../../api/types';
import { actors, baseRoutes, contributionDetail, featureDetail, scheduledPayments } from '../../test/fixtures';
import { mockApi } from '../../test/mockApi';
import { renderApp } from '../../test/renderApp';

const featurePath = '/api/products/bill/features/scheduled-payments';

const apiDraft = contributionDetail({
  id: 'CTR-020',
  itemId: 'API-020',
  title: 'Schedule a payment',
  category: 'api_contract',
  platforms: ['backend'],
  status: 'awaiting_merge',
  feature: scheduledPayments,
});
const iosDraft = contributionDetail({
  id: 'CTR-021',
  itemId: 'CLI-021',
  title: 'Schedule screen',
  category: 'client_behavior',
  platforms: ['ios'],
  status: 'draft',
  feature: scheduledPayments,
});
const ruleDraft = contributionDetail({ id: 'CTR-022', itemId: 'BR-022', title: 'Schedule window', status: 'pending_review', feature: scheduledPayments });

describe('feature branches list', () => {
  const merged: FeatureSummary = {
    ...featureDetail({ id: 'autopay', name: 'Autopay', status: 'merged', mergedBy: actors.marcus!, mergedAt: '2026-10-01T09:00:00Z', changedItems: 4 }),
  };

  it('lists open and finished feature branches', async () => {
    mockApi({ ...baseRoutes(), 'GET /api/products/bill/features': { features: [featureDetail(), merged] } });
    renderApp('/p/bill/features', 'amara-nwosu');
    const open = await screen.findByRole('region', { name: 'Open feature branches' });
    expect(within(open).getByRole('link', { name: /Scheduled payments/ })).toHaveAttribute('href', '/p/bill/features/scheduled-payments');
    expect(within(open).getByText(/2 approved changes/)).toBeInTheDocument();
    const finished = screen.getByRole('region', { name: 'Merged and closed' });
    expect(within(finished).getByText(/Merged by Marcus Lee/)).toBeInTheDocument();
  });

  it('starts a feature branch and opens it', async () => {
    const api = mockApi({
      ...baseRoutes(),
      'GET /api/products/bill/features': { features: [] },
      'POST /api/products/bill/features': () => ({ status: 201, body: featureDetail({ counts: { ...featureDetail().counts, approved: 0 } }) }),
      [`GET ${featurePath}`]: featureDetail(),
    });
    const { user } = renderApp('/p/bill/features', 'daniel-okafor');
    await user.click(await screen.findByRole('button', { name: 'Start feature branch' }));
    expect(screen.getByText('Name the feature.')).toBeInTheDocument();
    expect(api.callsTo('POST', '/api/products/bill/features')).toHaveLength(0);

    expect(screen.getByText('Choose a product feature or a technical feature.')).toBeInTheDocument();
    await user.type(screen.getByRole('textbox', { name: /Name/ }), 'Scheduled payments');
    await user.type(screen.getByRole('textbox', { name: 'Description' }), 'Pay a bill on a chosen date.');
    await user.click(screen.getByRole('button', { name: 'Start feature branch' }));
    expect(api.callsTo('POST', '/api/products/bill/features')).toHaveLength(0);

    await user.selectOptions(screen.getByRole('combobox', { name: /Kind/ }), 'product');
    await user.click(screen.getByRole('button', { name: 'Start feature branch' }));
    await waitFor(() => expect(api.callsTo('POST', '/api/products/bill/features')).toHaveLength(1));
    expect(api.callsTo('POST', '/api/products/bill/features')[0]!.body).toEqual({
      name: 'Scheduled payments',
      description: 'Pay a bill on a chosen date.',
      kind: 'product',
    });
    await waitFor(() => expect(screen.getByTestId('location')).toHaveTextContent('/p/bill/features/scheduled-payments'));
  });
});

describe('feature branch page', () => {
  it('groups contributions by platform and links each section to Add context', async () => {
    mockApi({
      ...baseRoutes(),
      [`GET ${featurePath}`]: featureDetail({ contributions: [apiDraft, iosDraft, ruleDraft], openWork: 2 }),
    });
    renderApp('/p/bill/features/scheduled-payments', 'daniel-okafor');
    expect(await screen.findByRole('heading', { name: 'Scheduled payments', level: 1 })).toBeInTheDocument();
    expect(screen.getByText(/not a Git branch/)).toBeInTheDocument();

    const sections = screen.getByRole('region', { name: 'Contributions by platform' });
    const backend = within(sections).getByRole('region', { name: /Backend/ });
    expect(within(backend).getByRole('link', { name: /CTR-020/ })).toBeInTheDocument();
    const ios = within(sections).getByRole('region', { name: /iOS/ });
    expect(within(ios).getByRole('link', { name: /CTR-021/ })).toBeInTheDocument();
    const shared = within(sections).getByRole('region', { name: /Shared/ });
    expect(within(shared).getByRole('link', { name: /CTR-022/ })).toBeInTheDocument();
    expect(within(sections).getByRole('link', { name: 'Add iOS context to Scheduled payments' })).toHaveAttribute(
      'href',
      '/p/bill/contribute/import?platform=ios&feature=scheduled-payments',
    );
    expect(screen.getByRole('link', { name: 'Write manually' })).toHaveAttribute('href', '/p/bill/contribute/new?feature=scheduled-payments');
    expect(screen.getByRole('heading', { name: 'Feature context' })).toBeInTheDocument();
  });

  it('shows changes vs main, conflicts and what blocks the merge', async () => {
    mockApi({
      ...baseRoutes(),
      [`GET ${featurePath}`]: featureDetail({
        conflicts: 1,
        openWork: 1,
        mergeBlockers: ['Work in progress: CTR-021 (draft). It must be approved, rejected or archived first.', 'Conflict with main: INT-001 changed in main to v5.'],
        changes: [
          {
            itemId: 'INT-001',
            title: 'Provider timeouts',
            category: 'integration',
            capability: 'payments',
            platforms: ['backend'],
            new: false,
            baseVersion: 4,
            mainVersion: 5,
            version: 5,
            contributionId: 'CTR-023',
            contributionIds: ['CTR-023'],
            factChanges: [{ key: 'provider.submit_timeout_seconds', before: '5', after: '8' }],
            conflict: 'INT-001 changed in main to v5 after this feature started from v4; revise it in the feature and rebase onto v5',
          },
          {
            itemId: 'API-020',
            title: 'Schedule a payment',
            category: 'api_contract',
            capability: 'payments',
            platforms: ['backend'],
            new: true,
            baseVersion: 0,
            mainVersion: 0,
            version: 1,
            contributionId: 'CTR-020',
            contributionIds: ['CTR-020'],
            factChanges: [],
          },
        ],
      }),
      'GET /api/products/bill/items': { items: [], total: 0 },
    });
    renderApp('/p/bill/features/scheduled-payments', 'marcus-lee');

    const merge = await screen.findByRole('region', { name: 'Merge into main' });
    expect(within(merge).getByText(/Work in progress: CTR-021/)).toBeInTheDocument();
    expect(within(merge).getByRole('button', { name: 'Merge feature' })).toBeDisabled();

    const changes = screen.getByRole('region', { name: 'Changes vs main' });
    expect(within(changes).getByText('v4 → v5')).toBeInTheDocument();
    expect(within(changes).getByText('New, v1 in main')).toBeInTheDocument();
    expect(within(changes).getByText(/1 conflict with main/)).toBeInTheDocument();
    expect(within(changes).getByRole('link', { name: 'Revise in the feature' })).toHaveAttribute(
      'href',
      '/p/bill/contribute/new?revise=INT-001&feature=scheduled-payments',
    );
  });

  it('lets the supervisor merge the feature after confirming', async () => {
    const api = mockApi({
      ...baseRoutes(),
      [`GET ${featurePath}`]: featureDetail({ permissions: { canContribute: true, canMerge: true, mergesNow: true, canClose: true, canChangeKind: true } }),
      [`POST ${featurePath}/merge`]: () => ({
        body: featureDetail({ status: 'merged', mergedBy: actors.marcus!, mergedAt: '2026-10-15T09:00:00Z', context: undefined }),
      }),
      'GET /api/products/bill/items': { items: [], total: 0 },
    });
    const { user } = renderApp('/p/bill/features/scheduled-payments', 'marcus-lee');
    await user.click(await screen.findByRole('button', { name: 'Merge feature' }));
    expect(screen.getByText('Merge 2 items from Scheduled payments into main?')).toBeInTheDocument();
    expect(api.callsTo('POST', `${featurePath}/merge`)).toHaveLength(0);

    await user.click(screen.getByRole('button', { name: 'Confirm merge' }));
    await waitFor(() => expect(api.callsTo('POST', `${featurePath}/merge`)).toHaveLength(1));
    expect(api.callsTo('POST', `${featurePath}/merge`)[0]!.actor).toBe('marcus-lee');
    expect(await screen.findByText(/Merged Scheduled payments into main: 2 items changed/)).toBeInTheDocument();
  });

  it('closes the feature and archives its work', async () => {
    const api = mockApi({
      ...baseRoutes(),
      [`GET ${featurePath}`]: featureDetail({ permissions: { canContribute: true, canMerge: true, mergesNow: true, canClose: true, canChangeKind: true } }),
      [`POST ${featurePath}/close`]: () => ({ body: featureDetail({ status: 'closed', closedBy: actors.marcus!, context: undefined }) }),
      'GET /api/products/bill/items': { items: [], total: 0 },
    });
    const { user } = renderApp('/p/bill/features/scheduled-payments', 'marcus-lee');
    await user.click(await screen.findByRole('button', { name: 'Close feature' }));
    expect(screen.getByText(/2 contributions in progress, including approved ones, will be archived/)).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Close feature branch' }));
    await waitFor(() => expect(api.callsTo('POST', `${featurePath}/close`)).toHaveLength(1));
    expect(await screen.findByText(/Closed Scheduled payments\. Its work was archived/)).toBeInTheDocument();
  });

  it("records one supervisor's confirmation and says whose is still missing", async () => {
    const api = mockApi({
      ...baseRoutes(),
      [`GET ${featurePath}`]: featureDetail({ permissions: { canContribute: true, canMerge: true, mergesNow: false, canClose: false, canChangeKind: true } }),
      [`POST ${featurePath}/merge`]: () => ({
        status: 202,
        body: featureDetail({
          confirmations: [
            { as: 'product_manager', asLabel: 'Product Manager', person: actors.maya!, confirmed: false },
            { as: 'engineering_manager', asLabel: 'Engineering Manager', person: actors.marcus!, confirmed: true, at: '2026-10-15T09:00:00Z' },
          ],
        }),
      }),
      'GET /api/products/bill/items': { items: [], total: 0 },
    });
    const { user } = renderApp('/p/bill/features/scheduled-payments', 'marcus-lee');
    await user.click(await screen.findByRole('button', { name: 'Confirm merge' }));
    await user.click(screen.getByRole('button', { name: 'Confirm merge' }));
    await waitFor(() => expect(api.callsTo('POST', `${featurePath}/merge`)).toHaveLength(1));
    expect(await screen.findByText(/Confirmed the merge of Scheduled payments\. It merges once Maya Chen confirms\./)).toBeInTheDocument();
  });

  it('tells members whose confirmations a ready feature waits for', async () => {
    mockApi({ ...baseRoutes(), [`GET ${featurePath}`]: featureDetail(), 'GET /api/products/bill/items': { items: [], total: 0 } });
    renderApp('/p/bill/features/scheduled-payments', 'amara-nwosu');
    expect(await screen.findByText('Ready to merge into main. Merge: Engineering Manager: waiting.')).toBeInTheDocument();
    expect(screen.getByText('Product feature')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Merge feature' })).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: /Make it a/ })).not.toBeInTheDocument();
  });

  it('shows each confirmation, and lets a lead change the kind', async () => {
    const api = mockApi({
      ...baseRoutes(),
      [`GET ${featurePath}`]: featureDetail({
        confirmations: [
          { as: 'product_manager', asLabel: 'Product Manager', person: actors.maya!, confirmed: true, at: '2026-10-15T09:00:00Z' },
          { as: 'engineering_manager', asLabel: 'Engineering Manager', person: actors.marcus!, confirmed: false },
        ],
        permissions: { canContribute: true, canMerge: false, mergesNow: false, canClose: true, canChangeKind: true },
      }),
      [`PUT ${featurePath}/kind`]: () => ({ body: featureDetail({ kind: 'technical' }) }),
      'GET /api/products/bill/items': { items: [], total: 0 },
    });
    const { user } = renderApp('/p/bill/features/scheduled-payments', 'maya-chen');
    const merge = await screen.findByRole('region', { name: 'Merge into main' });
    expect(merge).toHaveTextContent('Merge: Product Manager ✓ · Engineering Manager: waiting.');
    // Maya has confirmed; only Marcus's confirmation is missing.
    expect(within(merge).queryByRole('button', { name: /Merge feature|Confirm merge/ })).not.toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: 'Make it a technical feature' }));
    expect(api.callsTo('PUT', `${featurePath}/kind`)[0]!.body).toEqual({ kind: 'technical' });
    expect(await screen.findByText('Scheduled payments is now a technical feature.')).toBeInTheDocument();
  });
});
