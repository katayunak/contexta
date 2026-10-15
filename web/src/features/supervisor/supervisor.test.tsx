import { screen, waitFor, within } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import type { ContributionSummary } from '../../api/types';
import { actors, baseRoutes, contributionDetail, mainContext, pendingRevision, productSummaries } from '../../test/fixtures';
import { mockApi } from '../../test/mockApi';
import { renderApp } from '../../test/renderApp';

const approvedByMaya = { status: 'awaiting_merge' as const, decidedAt: '2026-10-14T10:00:00Z', decidedBy: actors.maya! };
const rule = contributionDetail({ id: 'CTR-010', itemId: 'BR-010', title: 'Saved biller limit', reviewer: actors.maya!, ...approvedByMaya });
const timeout = pendingRevision({ ...approvedByMaya, decidedBy: actors.marcus!, platforms: ['backend'] });
const conflicting = pendingRevision({
  ...approvedByMaya,
  decidedBy: actors.marcus!,
  mergeConflict: 'INT-001 changed to v5 after this revision was written against v4',
});
const toReview = contributionDetail({ id: 'CTR-011', itemId: 'API-011', title: 'Refund endpoint', status: 'pending_review', reviewer: actors.marcus! });

/** Routes for the panel; `list` is read on every request so tests can change it. */
function routes(list: () => ContributionSummary[], extra: Record<string, unknown> = {}) {
  const awaiting = list().filter((c) => c.status === 'awaiting_merge').length;
  return {
    ...baseRoutes(),
    'GET /api/products': { products: productSummaries.map((p) => (p.id === 'bill' ? { ...p, awaitingMerge: awaiting } : p)) },
    'GET /api/products/bill/contributions': () => ({ body: { contributions: list() } }),
    'GET /api/products/bill/main-context': mainContext(),
    ...extra,
  };
}

describe('supervisor panel', () => {
  it('is only for the supervisor', async () => {
    const api = mockApi(routes(() => [rule]));
    renderApp('/p/bill/supervisor', 'maya-chen');
    expect(await screen.findByText('The Supervisor panel is for Marcus Lee')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: /Merge/ })).not.toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'Approved, awaiting merge' })).toHaveAttribute('href', '/p/bill/reviews?view=merge');
    expect(api.callsTo('GET', '/api/products/bill/contributions')).toHaveLength(0);
  });

  it('lists approved contributions, reviews for the supervisor and the context health', async () => {
    mockApi(routes(() => [rule, timeout, toReview]));
    renderApp('/p/bill/supervisor', 'marcus-lee');

    const ready = await screen.findByRole('region', { name: 'Ready to merge' });
    expect(await within(ready).findByRole('link', { name: /CTR-010/ })).toHaveAttribute('href', '/p/bill/reviews/CTR-010');
    expect(within(ready).getByRole('link', { name: /CTR-001/ })).toBeInTheDocument();
    expect(within(ready).getByText(/approved by Maya Chen/)).toBeInTheDocument();
    expect(within(ready).getAllByText('Ready')).toHaveLength(2);
    expect(within(ready).getByRole('button', { name: 'Merge all (2)' })).toBeEnabled();

    const reviews = screen.getByRole('region', { name: 'Waiting for your review' });
    expect(within(reviews).getByRole('link', { name: /CTR-011/ })).toBeInTheDocument();
    const health = screen.getByRole('region', { name: 'Context health' });
    expect(await within(health).findByText('duplicate.window_minutes: BR-002 says 10, QA-002 says 5')).toBeInTheDocument();

    const nav = screen.getByRole('navigation', { name: 'Bill sections' });
    expect(within(nav).getByLabelText('2 awaiting merge')).toBeInTheDocument();
  });

  it('merges one contribution into main', async () => {
    let list: ContributionSummary[] = [rule];
    const api = mockApi(
      routes(() => list, {
        'POST /api/products/bill/contributions/CTR-010/merge': () => {
          list = [{ ...rule, status: 'approved', mergedBy: actors.marcus!, mergedAt: '2026-10-14T11:00:00Z' }];
          return { body: { ...rule, ...list[0] } };
        },
      }),
    );
    const { user } = renderApp('/p/bill/supervisor', 'marcus-lee');
    await user.click(await screen.findByRole('button', { name: 'Merge CTR-010' }));

    await waitFor(() => expect(api.callsTo('POST', '/api/products/bill/contributions/CTR-010/merge')).toHaveLength(1));
    expect(api.callsTo('POST', '/api/products/bill/contributions/CTR-010/merge')[0]!.actor).toBe('marcus-lee');
    expect(await screen.findByText(/Merged CTR-010\. BR-010 v1 is now in main/)).toBeInTheDocument();
    expect(await screen.findByText('Nothing to merge')).toBeInTheDocument();
  });

  it('merges everything at once', async () => {
    const api = mockApi(
      routes(() => [rule, timeout], {
        'POST /api/products/bill/contributions/merge-all': () => ({
          body: { merged: [{ ...rule, status: 'approved' }, { ...timeout, status: 'approved' }], mainContextRevision: 5 },
        }),
      }),
    );
    const { user } = renderApp('/p/bill/supervisor', 'marcus-lee');
    await user.click(await screen.findByRole('button', { name: 'Merge all (2)' }));

    await waitFor(() => expect(api.callsTo('POST', '/api/products/bill/contributions/merge-all')).toHaveLength(1));
    expect(await screen.findByText('Merged 2 contributions into main. The main context is now at revision 5.')).toBeInTheDocument();
  });

  it('blocks merging a conflicting contribution and sends it back with feedback', async () => {
    const sendBack = '/api/products/bill/contributions/CTR-001/send-back';
    const api = mockApi(
      routes(() => [rule, conflicting], {
        [`POST ${sendBack}`]: () => ({ body: { ...conflicting, status: 'changes_requested', mergeConflict: undefined } }),
      }),
    );
    const { user } = renderApp('/p/bill/supervisor', 'marcus-lee');

    const ready = await screen.findByRole('region', { name: 'Ready to merge' });
    expect(await within(ready).findByText(/INT-001 changed to v5/)).toBeInTheDocument();
    expect(within(ready).getByText('Conflict')).toBeInTheDocument();
    expect(within(ready).getByText(/Merge all is unavailable while 1 contribution conflicts with main/)).toBeInTheDocument();
    expect(within(ready).getByRole('button', { name: 'Merge all (2)' })).toBeDisabled();
    expect(within(ready).getByRole('button', { name: 'Merge CTR-001' })).toBeDisabled();
    expect(within(ready).getByRole('button', { name: 'Merge CTR-010' })).toBeEnabled();

    await user.click(within(ready).getByRole('button', { name: 'Send back CTR-001' }));
    await user.click(within(ready).getByRole('button', { name: 'Send back to Daniel Okafor' }));
    expect(within(ready).getByText('Write feedback before sending the contribution back.')).toBeInTheDocument();
    expect(api.callsTo('POST', sendBack)).toHaveLength(0);

    await user.type(within(ready).getByRole('textbox', { name: 'Feedback for Daniel Okafor' }), 'Rebase onto v5.');
    await user.click(within(ready).getByRole('button', { name: 'Send back to Daniel Okafor' }));
    await waitFor(() => expect(api.callsTo('POST', sendBack)).toHaveLength(1));
    expect(api.callsTo('POST', sendBack)[0]!.body).toEqual({ feedback: 'Rebase onto v5.' });
    expect(await screen.findByText('Sent CTR-001 back to Daniel Okafor.')).toBeInTheDocument();
  });
});
