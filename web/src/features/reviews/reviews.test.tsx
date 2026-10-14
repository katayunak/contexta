import { screen, waitFor } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import { actors, baseRoutes, contributionDetail, pendingRevision } from '../../test/fixtures';
import { mockApi } from '../../test/mockApi';
import { renderApp } from '../../test/renderApp';

const reviewerPermissions = { canEdit: false, canSubmit: false, canReview: true, canAssign: true, canArchive: false };
const noPermissions = { canEdit: false, canSubmit: false, canReview: false, canAssign: false, canArchive: false };
const reviewPath = '/api/products/bill/contributions/CTR-001/review';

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

  it('approves and confirms the item is now official', async () => {
    const api = mockApi({
      ...baseRoutes(),
      'GET /api/products/bill/contributions/CTR-001': pendingRevision({ permissions: reviewerPermissions }),
      [`POST ${reviewPath}`]: () => ({
        body: pendingRevision({ status: 'approved', decidedAt: '2026-10-14T10:00:00Z', decidedBy: actors.marcus!, permissions: noPermissions }),
      }),
    });
    const { user } = renderApp('/p/bill/reviews/CTR-001', 'marcus-lee');
    await user.click(await screen.findByRole('button', { name: 'Approve' }));

    await waitFor(() => expect(api.callsTo('POST', reviewPath)).toHaveLength(1));
    expect(api.callsTo('POST', reviewPath)[0]!.body).toEqual({ decision: 'approve', feedback: '' });
    expect(await screen.findByText(/is now official context/)).toBeInTheDocument();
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

    await user.click(screen.getByRole('tab', { name: /Decided/ }));
    expect(await screen.findByRole('link', { name: /CTR-003/ })).toBeInTheDocument();
  });

  it('is empty for people with nothing to review', async () => {
    mockApi({ ...baseRoutes(), 'GET /api/products/bill/contributions': { contributions } });
    renderApp('/p/bill/reviews', 'maya-chen');
    expect(await screen.findByText('Nothing is waiting for your review')).toBeInTheDocument();
  });
});
