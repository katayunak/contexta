import { screen, waitFor, within } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import type { ContributionSummary } from '../../api/types';
import {
  actors,
  baseRoutes,
  contributionDetail,
  featureDetail,
  mainContext,
  pendingRevision,
  productSummaries,
  scheduledPayments,
} from '../../test/fixtures';
import { mockApi } from '../../test/mockApi';
import { renderApp } from '../../test/renderApp';

const approvedByMaya = { status: 'awaiting_merge' as const, decidedAt: '2026-10-14T10:00:00Z', decidedBy: actors.maya! };
// Who merges each one: the PM product context, the EM the rest.
const pm = { ...actors.maya!, roleName: 'Product Manager' };
const em = { ...actors.marcus!, roleName: 'Engineering Manager' };
const rule = contributionDetail({ id: 'CTR-010', itemId: 'BR-010', title: 'Saved biller limit', reviewer: actors.maya!, ...approvedByMaya, merger: pm });
const timeout = pendingRevision({ ...approvedByMaya, decidedBy: actors.marcus!, platforms: ['backend'], merger: em });
const conflicting = pendingRevision({
  ...approvedByMaya,
  decidedBy: actors.marcus!,
  merger: em,
  mergeConflict: 'INT-001 changed to v5 after this revision was written against v4',
});
const refunds = contributionDetail({
  id: 'CTR-012',
  itemId: 'API-012',
  title: 'Refund endpoint',
  category: 'api_contract',
  ...approvedByMaya,
  decidedBy: actors.maya!,
  merger: em,
});
const toReview = contributionDetail({ id: 'CTR-011', itemId: 'API-011', title: 'Refund endpoint', status: 'pending_review', reviewer: actors.marcus! });

/** Routes for the panel; `list` is read on every request so tests can change it. */
function routes(list: () => ContributionSummary[], extra: Record<string, unknown> = {}) {
  const awaiting = list().filter((c) => c.status === 'awaiting_merge');
  const awaitingMergeProduct = awaiting.filter((c) => c.merger?.id === pm.id).length;
  return {
    ...baseRoutes(),
    'GET /api/products': {
      products: productSummaries.map((p) => (p.id === 'bill' ? { ...p, awaitingMerge: awaiting.length, awaitingMergeProduct } : p)),
    },
    'GET /api/products/bill/contributions': () => ({ body: { contributions: list() } }),
    'GET /api/products/bill/main-context': mainContext(),
    'GET /api/products/bill/features': { features: [] },
    ...extra,
  };
}

describe('supervisor panel', () => {
  it('is for the Product Manager and the Engineering Manager', async () => {
    const api = mockApi(routes(() => [rule]));
    renderApp('/p/bill/supervisor', 'amara-nwosu');
    expect(await screen.findByText('The Supervisor panel is for Maya Chen and Marcus Lee')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: /Merge/ })).not.toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'Approved, awaiting merge' })).toHaveAttribute('href', '/p/bill/reviews?view=merge');
    expect(api.callsTo('GET', '/api/products/bill/contributions')).toHaveLength(0);
    expect(within(screen.getByRole('navigation', { name: 'Bill sections' })).queryByRole('link', { name: /Supervisor panel/ })).not.toBeInTheDocument();
  });

  it("shows the EM their own group to merge, and the PM's group read-only", async () => {
    mockApi(routes(() => [rule, timeout, toReview]));
    renderApp('/p/bill/supervisor', 'marcus-lee');

    const ready = await screen.findByRole('region', { name: 'Ready to merge' });
    expect(await within(ready).findByRole('link', { name: /CTR-001/ })).toHaveAttribute('href', '/p/bill/reviews/CTR-001');
    expect(within(ready).queryByRole('link', { name: /CTR-010/ })).not.toBeInTheDocument();
    expect(within(ready).getAllByText('Ready')).toHaveLength(1);
    expect(within(ready).getByRole('button', { name: 'Merge all (1)' })).toBeEnabled();

    const other = screen.getByRole('region', { name: "The other group's contributions" });
    expect(within(other).getByRole('link', { name: /CTR-010/ })).toBeInTheDocument();
    expect(other).toHaveTextContent('merged by Maya Chen (Product Manager)');
    expect(within(other).queryByRole('button')).not.toBeInTheDocument();

    const reviews = screen.getByRole('region', { name: 'Waiting for your review' });
    expect(within(reviews).getByRole('link', { name: /CTR-011/ })).toBeInTheDocument();
    const health = screen.getByRole('region', { name: 'Context health' });
    expect(await within(health).findByText('duplicate.window_minutes: BR-002 says 10, QA-002 says 5')).toBeInTheDocument();

    // The badge counts only the EM's own group.
    const nav = screen.getByRole('navigation', { name: 'Bill sections' });
    expect(within(nav).getByLabelText('1 awaiting your merge')).toBeInTheDocument();
  });

  it('lets the PM merge product context', async () => {
    let list: ContributionSummary[] = [rule, timeout];
    const api = mockApi(
      routes(() => list, {
        'POST /api/products/bill/contributions/CTR-010/merge': () => {
          list = [{ ...rule, status: 'approved', mergedBy: actors.maya!, mergedAt: '2026-10-14T11:00:00Z', merger: undefined }, timeout];
          return { body: { ...rule, ...list[0] } };
        },
      }),
    );
    const { user } = renderApp('/p/bill/supervisor', 'maya-chen');
    expect(await screen.findByRole('heading', { name: 'Supervisor panel' })).toBeInTheDocument();
    expect(screen.getByText(/You merge product context/)).toBeInTheDocument();
    const other = await screen.findByRole('region', { name: "The other group's contributions" });
    expect(await within(other).findByRole('link', { name: /CTR-001/ })).toBeInTheDocument();
    await user.click(await screen.findByRole('button', { name: 'Merge CTR-010' }));

    await waitFor(() => expect(api.callsTo('POST', '/api/products/bill/contributions/CTR-010/merge')).toHaveLength(1));
    expect(api.callsTo('POST', '/api/products/bill/contributions/CTR-010/merge')[0]!.actor).toBe('maya-chen');
    expect(await screen.findByText(/Merged CTR-010\. BR-010 v1 is now in main/)).toBeInTheDocument();
    expect(await screen.findByText('Nothing to merge')).toBeInTheDocument();
  });

  it("merges all of the supervisor's own group at once and leaves the other group alone", async () => {
    const api = mockApi(
      routes(() => [rule, timeout, refunds], {
        'POST /api/products/bill/contributions/merge-all': () => ({
          body: { merged: [{ ...timeout, status: 'approved' }, { ...refunds, status: 'approved' }], leftAlone: [rule], mainContextRevision: 5 },
        }),
      }),
    );
    const { user } = renderApp('/p/bill/supervisor', 'marcus-lee');
    await user.click(await screen.findByRole('button', { name: 'Merge all (2)' }));

    await waitFor(() => expect(api.callsTo('POST', '/api/products/bill/contributions/merge-all')).toHaveLength(1));
    expect(
      await screen.findByText('Merged 2 contributions into main. The main context is now at revision 5. 1 contribution of the other group was left for its supervisor.'),
    ).toBeInTheDocument();
  });

  it('blocks merging a conflicting contribution and sends it back with feedback', async () => {
    const sendBack = '/api/products/bill/contributions/CTR-001/send-back';
    const api = mockApi(
      routes(() => [refunds, conflicting], {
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
    expect(within(ready).getByRole('button', { name: 'Merge CTR-012' })).toBeEnabled();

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

  it('keeps feature work out of the main merge queue and confirms features per supervisor', async () => {
    const featureWork = contributionDetail({ id: 'CTR-030', itemId: 'API-030', title: 'Schedule a payment', ...approvedByMaya, feature: scheduledPayments });
    const blocked = featureDetail({ id: 'dark-mode', name: 'Dark mode', openWork: 1, changedItems: 0, counts: { ...featureDetail().counts, approved: 0, drafts: 1 } });
    const both = featureDetail({
      id: 'scheduled-payments',
      confirmations: [
        { as: 'product_manager', asLabel: 'Product Manager', person: actors.maya!, confirmed: false },
        { as: 'engineering_manager', asLabel: 'Engineering Manager', person: actors.marcus!, confirmed: false },
      ],
      permissions: { canContribute: true, canMerge: true, mergesNow: false, canClose: false, canChangeKind: false },
    });
    const api = mockApi(
      routes(() => [timeout, featureWork], {
        'GET /api/products/bill/features': { features: [both, blocked] },
        'POST /api/products/bill/features/scheduled-payments/merge': () => ({
          status: 202,
          body: featureDetail({
            confirmations: [
              { as: 'product_manager', asLabel: 'Product Manager', person: actors.maya!, confirmed: false },
              { as: 'engineering_manager', asLabel: 'Engineering Manager', person: actors.marcus!, confirmed: true, at: '2026-10-15T09:00:00Z' },
            ],
          }),
        }),
      }),
    );
    const { user } = renderApp('/p/bill/supervisor', 'marcus-lee');

    const ready = await screen.findByRole('region', { name: 'Ready to merge' });
    expect(await within(ready).findByRole('link', { name: /CTR-001/ })).toBeInTheDocument();
    expect(within(ready).queryByRole('link', { name: /CTR-030/ })).not.toBeInTheDocument();
    expect(within(ready).getByRole('button', { name: 'Merge all (1)' })).toBeEnabled();

    const features = screen.getByRole('region', { name: 'Feature branches' });
    expect(within(features).getByRole('button', { name: 'Merge feature Dark mode' })).toBeDisabled();
    expect(within(features).queryByRole('button', { name: 'Close feature Dark mode' })).not.toBeInTheDocument();
    expect(within(features).getByText(/Can't be merged yet: 1 in progress, no approved changes yet/)).toBeInTheDocument();
    expect(features).toHaveTextContent('Product feature · 2 approved changes');
    expect(features).toHaveTextContent('Merge: Product Manager: waiting · Engineering Manager: waiting');
    await user.click(within(features).getByRole('button', { name: 'Confirm merge of feature Scheduled payments' }));
    await waitFor(() => expect(api.callsTo('POST', '/api/products/bill/features/scheduled-payments/merge')).toHaveLength(1));
    expect(
      await screen.findByText('Confirmed the merge of Scheduled payments. Product Manager: waiting · Engineering Manager ✓.'),
    ).toBeInTheDocument();
  });
});

describe('relationships waiting for a decision', () => {
  it('keep an approved contribution out of the merge until the PM or EM decides', async () => {
    mockApi(routes(() => [{ ...refunds, undecidedRelations: 2 }, timeout]));
    renderApp('/p/bill/supervisor', 'marcus-lee');
    const ready = await screen.findByRole('region', { name: 'Ready to merge' });
    expect(await within(ready).findByRole('link', { name: '2 relationships to decide' })).toHaveAttribute('href', '/p/bill/reviews/CTR-012');
    expect(within(ready).getByRole('button', { name: 'Merge CTR-012' })).toBeDisabled();
    expect(within(ready).getByRole('button', { name: 'Merge CTR-001' })).toBeEnabled();
    expect(within(ready).getByRole('button', { name: 'Merge all (2)' })).toBeDisabled();
    expect(within(ready).getByText(/Merge all is unavailable while 1 contribution has relationships waiting for a decision/)).toBeInTheDocument();
  });
});
