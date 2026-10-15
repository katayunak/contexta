import { screen, waitFor } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import { actors, baseRoutes, contributionDetail, noPermissions, pendingRevision } from '../../test/fixtures';
import { mockApi } from '../../test/mockApi';
import { renderApp } from '../../test/renderApp';

const reviewerPermissions = { ...noPermissions, canReview: true, canAssign: true };
const supervisorPermissions = { ...noPermissions, canMerge: true, canSendBack: true };
const reviewPath = '/api/products/bill/contributions/CTR-001/review';
const mergePath = '/api/products/bill/contributions/CTR-001/merge';
const sendBackPath = '/api/products/bill/contributions/CTR-001/send-back';
const approvedByMarcus = { status: 'awaiting_merge' as const, decidedAt: '2026-10-14T10:00:00Z', decidedBy: actors.marcus! };

describe('reviewing a contribution', () => {
  it('requires feedback to reject or request changes', async () => {
    const api = mockApi({
      ...baseRoutes(),
      'GET /api/products/bill/contributions/CTR-001': pendingRevision({ permissions: reviewerPermissions }),
      [`POST ${reviewPath}`]: () => ({ body: pendingRevision({ status: 'changes_requested', permissions: noPermissions }) }),
    });
    const { user } = renderApp('/p/bill/reviews/CTR-001', 'marcus-lee');
    await screen.findByRole('heading', { name: 'Provider timeouts and retries' });

    await user.click(screen.getByRole('button', { name: 'Reject' }));
    expect(screen.getByText('Write feedback before rejecting or requesting changes.')).toBeInTheDocument();
    expect(api.callsTo('POST', reviewPath)).toHaveLength(0);

    await user.type(screen.getByRole('textbox', { name: 'Feedback' }), 'Update OPS-001 alerts too.');
    await user.click(screen.getByRole('button', { name: 'Request changes' }));

    await waitFor(() => expect(api.callsTo('POST', reviewPath)).toHaveLength(1));
    const call = api.callsTo('POST', reviewPath)[0]!;
    expect(call.actor).toBe('marcus-lee');
    expect(call.body).toEqual({ decision: 'request_changes', feedback: 'Update OPS-001 alerts too.' });
    expect((await screen.findAllByText('Changes requested')).length).toBeGreaterThan(0);
    expect(screen.queryByRole('button', { name: 'Approve' })).not.toBeInTheDocument();
  });

  it('approves, then lets the supervisor merge the change into main', async () => {
    const api = mockApi({
      ...baseRoutes(),
      'GET /api/products/bill/contributions/CTR-001': pendingRevision({ permissions: reviewerPermissions }),
      [`POST ${reviewPath}`]: () => ({ body: pendingRevision({ ...approvedByMarcus, permissions: supervisorPermissions }) }),
      [`POST ${mergePath}`]: () => ({
        body: pendingRevision({
          ...approvedByMarcus,
          status: 'approved',
          mergedAt: '2026-10-14T10:05:00Z',
          mergedBy: actors.marcus!,
          permissions: noPermissions,
        }),
      }),
    });
    const { user } = renderApp('/p/bill/reviews/CTR-001', 'marcus-lee');
    await user.click(await screen.findByRole('button', { name: 'Approve' }));

    await waitFor(() => expect(api.callsTo('POST', reviewPath)).toHaveLength(1));
    expect(api.callsTo('POST', reviewPath)[0]!.body).toEqual({ decision: 'approve', feedback: '' });
    expect(await screen.findByText(/now waits for Marcus Lee to merge it into main/)).toBeInTheDocument();
    expect(api.callsTo('POST', mergePath)).toHaveLength(0);

    await user.click(screen.getByRole('button', { name: 'Merge into main' }));
    await waitFor(() => expect(api.callsTo('POST', mergePath)).toHaveLength(1));
    expect(api.callsTo('POST', mergePath)[0]!.actor).toBe('marcus-lee');
    expect(await screen.findByText(/is now official context/)).toBeInTheDocument();
    expect(screen.getByText('Merged', { selector: 'dt' })).toBeInTheDocument();
  });

  it('requires feedback to send an approved contribution back', async () => {
    const api = mockApi({
      ...baseRoutes(),
      'GET /api/products/bill/contributions/CTR-001': pendingRevision({ ...approvedByMarcus, permissions: supervisorPermissions }),
      [`POST ${sendBackPath}`]: () => ({ body: pendingRevision({ status: 'changes_requested', permissions: noPermissions }) }),
    });
    const { user } = renderApp('/p/bill/reviews/CTR-001', 'marcus-lee');
    await user.click(await screen.findByRole('button', { name: 'Send back' }));
    expect(screen.getByText('Write feedback before sending the contribution back.')).toBeInTheDocument();
    expect(api.callsTo('POST', sendBackPath)).toHaveLength(0);

    await user.type(screen.getByRole('textbox', { name: 'Feedback for the contributor' }), 'Rebase onto v5.');
    await user.click(screen.getByRole('button', { name: 'Send back' }));
    await waitFor(() => expect(api.callsTo('POST', sendBackPath)).toHaveLength(1));
    expect(api.callsTo('POST', sendBackPath)[0]!.body).toEqual({ feedback: 'Rebase onto v5.' });
    expect(await screen.findByText(/Sent back to Daniel Okafor/)).toBeInTheDocument();
  });

  it('shows why an approved contribution cannot be merged', async () => {
    mockApi({
      ...baseRoutes(),
      'GET /api/products/bill/contributions/CTR-001': pendingRevision({
        ...approvedByMarcus,
        outdated: true,
        currentVersion: 5,
        mergeConflict: 'INT-001 changed to v5 after this revision was written against v4',
        permissions: { ...noPermissions, canSendBack: true },
      }),
    });
    renderApp('/p/bill/reviews/CTR-001', 'marcus-lee');
    expect(await screen.findByText(/Conflicts with main: INT-001 changed to v5/)).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Merge into main' })).toBeDisabled();
    expect(screen.getByRole('button', { name: 'Send back' })).toBeEnabled();
  });

  it('tells other members that the merge is up to the supervisor', async () => {
    mockApi({ ...baseRoutes(), 'GET /api/products/bill/contributions/CTR-001': pendingRevision(approvedByMarcus) });
    renderApp('/p/bill/reviews/CTR-001', 'daniel-okafor');
    expect(await screen.findByText(/Waiting for Marcus Lee, the Engineering Manager, to merge it into main/)).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Merge into main' })).not.toBeInTheDocument();
  });

  it('shows the field-level changes of a revision', async () => {
    mockApi({ ...baseRoutes(), 'GET /api/products/bill/contributions/CTR-001': pendingRevision() });
    renderApp('/p/bill/reviews/CTR-001', 'maya-chen');
    const table = await screen.findByRole('table', { name: 'Key facts' });
    expect(table).toHaveTextContent('provider.submit_timeout_seconds');
    expect(table).toHaveTextContent('5');
    expect(table).toHaveTextContent('8');
  });

  it('tells other members who the review is waiting for', async () => {
    mockApi({ ...baseRoutes(), 'GET /api/products/bill/contributions/CTR-001': pendingRevision() });
    renderApp('/p/bill/reviews/CTR-001', 'maya-chen');
    expect(await screen.findByText(/Waiting for Marcus Lee/)).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Approve' })).not.toBeInTheDocument();
  });
});

describe('review queue', () => {
  const contributions = [
    pendingRevision(),
    contributionDetail({ id: 'CTR-003', itemId: 'CLI-001', title: 'Retry link', status: 'rejected', reviewer: actors.marcus! }),
  ];

  it('shows the reviews assigned to the acting person', async () => {
    mockApi({ ...baseRoutes(), 'GET /api/products/bill/contributions': { contributions } });
    const { user } = renderApp('/p/bill/reviews', 'marcus-lee');

    const pending = await screen.findByRole('link', { name: /CTR-001/ });
    expect(pending).toHaveAttribute('href', '/p/bill/reviews/CTR-001');
    expect(screen.queryByRole('link', { name: /CTR-003/ })).not.toBeInTheDocument();

    await user.click(screen.getByRole('tab', { name: /Merged or rejected/ }));
    expect(await screen.findByRole('link', { name: /CTR-003/ })).toBeInTheDocument();
  });

  it('lists approved contributions that are waiting for the merge', async () => {
    const waiting = contributionDetail({ id: 'CTR-010', itemId: 'BR-010', title: 'Saved biller limit', ...approvedByMarcus, reviewer: actors.maya! });
    mockApi({ ...baseRoutes(), 'GET /api/products/bill/contributions': { contributions: [...contributions, waiting] } });
    const { user } = renderApp('/p/bill/reviews?view=merge', 'daniel-okafor');
    expect(await screen.findByRole('link', { name: /CTR-010/ })).toBeInTheDocument();
    expect(screen.getByText('Approved, awaiting merge', { selector: '[role=tabpanel] *' })).toBeInTheDocument();
    expect(screen.queryByRole('link', { name: /CTR-001/ })).not.toBeInTheDocument();
    await user.click(screen.getByRole('tab', { name: /All pending/ }));
    expect(await screen.findByRole('link', { name: /CTR-001/ })).toBeInTheDocument();
  });

  it('is empty for people with nothing to review', async () => {
    mockApi({ ...baseRoutes(), 'GET /api/products/bill/contributions': { contributions } });
    renderApp('/p/bill/reviews', 'maya-chen');
    expect(await screen.findByText('Nothing is waiting for your review')).toBeInTheDocument();
  });
});
