import { screen, waitFor, within } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import type { RelationProposal } from '../../api/types';
import { actors, baseRoutes, billDetail, contributionDetail, itemSummary, noPermissions, pendingRevision } from '../../test/fixtures';
import { mockApi } from '../../test/mockApi';
import { renderApp } from '../../test/renderApp';

const reviewerPermissions = { ...noPermissions, canReview: true, canAssign: true };
const supervisorPermissions = { ...noPermissions, canMerge: true, canSendBack: true };
const reviewPath = '/api/products/bill/contributions/CTR-001/review';
const mergePath = '/api/products/bill/contributions/CTR-001/merge';
const sendBackPath = '/api/products/bill/contributions/CTR-001/send-back';
const approvedByMarcus = {
  status: 'awaiting_merge' as const,
  decidedAt: '2026-10-14T10:00:00Z',
  decidedBy: actors.marcus!,
  merger: { ...actors.marcus!, roleName: 'Engineering Manager' },
};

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

describe('relationships Contexta found', () => {
  const decidePath = '/api/products/bill/contributions/CTR-001/relations/decide';
  const addPath = '/api/products/bill/contributions/CTR-001/relations';
  const found = (target: string, title: string, status: RelationProposal['status'] = 'proposed'): RelationProposal => ({
    type: 'depends_on',
    target,
    targetItem: { id: target, title, category: 'api_contract', lifecycle: 'active' },
    types: ['depends_on', 'implements'],
    sources: ['declared'],
    reasons: [`Declared in the file: depends on ${target}`],
    status,
    ...(status === 'proposed' ? {} : { decidedBy: actors.maya!, decidedAt: '2026-10-14T10:00:00Z' }),
  });
  const leadPermissions = { ...noPermissions, canDecideRelations: true };

  it('lets a product lead accept or reject each one and add their own', async () => {
    const detail = (proposals: RelationProposal[]) =>
      pendingRevision({
        relationProposals: proposals,
        undecidedRelations: proposals.filter((p) => p.status === 'proposed').length,
        permissions: leadPermissions,
      });
    const decided = detail([found('API-002', 'Submit payment', 'accepted'), found('BR-002', 'Duplicate window', 'rejected')]);
    const decisions = [detail([found('API-002', 'Submit payment', 'accepted'), found('BR-002', 'Duplicate window')]), decided];
    const api = mockApi({
      ...baseRoutes(),
      'GET /api/products/bill/contributions/CTR-001': detail([found('API-002', 'Submit payment'), found('BR-002', 'Duplicate window')]),
      'GET /api/products/bill/items': { items: [itemSummary({ id: 'ARCH-001', title: 'Payment service' })], total: 1 },
      'POST /api/products/bill/relation-suggestions': { found: [], warnings: [], suggestions: [] },
      [`POST ${decidePath}`]: () => ({ body: decisions.shift() }),
      [`POST ${addPath}`]: () => ({ body: decided }),
    });
    const { user } = renderApp('/p/bill/reviews/CTR-001', 'maya-chen');

    const card = await screen.findByRole('region', { name: 'Relationships to approve' });
    expect(screen.getByText(/2 relationships Contexta found wait for Maya Chen or Marcus Lee/)).toBeInTheDocument();
    expect(within(card).getByText('Declared in the file: depends on API-002')).toBeInTheDocument();
    expect(within(card).getByRole('button', { name: 'Accept all (2)' })).toBeEnabled();

    await user.click(within(card).getByRole('button', { name: 'Accept API-002 as implements' }));
    await waitFor(() => expect(api.callsTo('POST', decidePath)).toHaveLength(1));
    expect(api.callsTo('POST', decidePath)[0]!.body).toEqual({ decision: 'accept', target: 'API-002', type: 'implements' });
    expect(api.callsTo('POST', decidePath)[0]!.actor).toBe('maya-chen');
    expect(await screen.findByText('Accepted by Maya Chen')).toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: 'Reject BR-002' }));
    await waitFor(() => expect(api.callsTo('POST', decidePath)).toHaveLength(2));
    expect(api.callsTo('POST', decidePath)[1]!.body).toEqual({ decision: 'reject', target: 'BR-002' });

    const add = await screen.findByRole('region', { name: 'Add a relationship' });
    await user.selectOptions(within(add).getByRole('combobox', { name: 'Related item' }), 'ARCH-001');
    await user.click(within(add).getByRole('button', { name: 'Add' }));
    await waitFor(() => expect(api.callsTo('POST', addPath)).toHaveLength(1));
    expect(api.callsTo('POST', addPath)[0]!.body).toEqual({ type: 'depends_on', target: 'ARCH-001' });
  });

  it('tells everyone else that they wait for the product leads', async () => {
    mockApi({
      ...baseRoutes(),
      'GET /api/products/bill/contributions/CTR-001': pendingRevision({
        ...approvedByMarcus,
        relationProposals: [found('API-002', 'Submit payment')],
        undecidedRelations: 1,
      }),
    });
    renderApp('/p/bill/reviews/CTR-001', 'daniel-okafor');
    const card = await screen.findByRole('region', { name: 'Relationships to approve' });
    expect(within(card).getByText('Waiting for Maya Chen or Marcus Lee to accept or reject them. Nothing is linked until they do.')).toBeInTheDocument();
    expect(within(card).getByText('Waiting for a decision')).toBeInTheDocument();
    expect(within(card).queryByRole('button')).not.toBeInTheDocument();
  });

  it('lists contributions with relationships to approve in the review queue', async () => {
    const linked = contributionDetail({ id: 'CTR-012', itemId: 'NET-001', title: 'Payment client', status: 'pending_review', reviewer: actors.marcus!, undecidedRelations: 2 });
    mockApi({ ...baseRoutes(), 'GET /api/products/bill/contributions': { contributions: [pendingRevision(), linked] } });
    renderApp('/p/bill/reviews?view=relationships', 'maya-chen');
    expect(await screen.findByRole('link', { name: /CTR-012/ })).toBeInTheDocument();
    expect(screen.getByRole('tab', { name: /Relationships to approve/ })).toHaveAttribute('aria-selected', 'true');
    expect(screen.getByText(/2 relationships to approve/)).toBeInTheDocument();
    expect(screen.queryByRole('link', { name: /CTR-001/ })).not.toBeInTheDocument();
  });
});

describe('reassigning a review', () => {
  it('says why nobody else can review it', async () => {
    mockApi({
      ...baseRoutes(),
      'GET /api/products/bill/contributions/CTR-001': contributionDetail({
        id: 'CTR-001',
        category: 'scope',
        status: 'pending_review',
        reviewer: actors.maya!,
        reviewerCandidates: [],
        permissions: { ...noPermissions, canReview: true, canAssign: true },
      }),
    });
    renderApp('/p/bill/reviews/CTR-001', 'maya-chen');
    expect(await screen.findByText(/No other member can review it\. Product context is reviewed only by the Product Manager or a product-team member/)).toBeInTheDocument();
    expect(screen.queryByRole('combobox', { name: 'Assign another reviewer' })).not.toBeInTheDocument();
  });

  it('offers only the members the server allows, never the Engineering Manager for product context', async () => {
    const scope = contributionDetail({
      id: 'CTR-001',
      itemId: 'SCOPE-001',
      title: 'Bill payments only',
      category: 'scope',
      status: 'pending_review',
      reviewer: actors.maya!,
      reviewerCandidates: [{ id: 'lena-park', name: 'Lena Park', kind: 'human' }],
      permissions: { ...noPermissions, canReview: true, canAssign: true },
    });
    const product = {
      ...billDetail,
      team: [
        ...billDetail.team,
        { person: { id: 'lena-park', name: 'Lena Park', kind: 'human' as const }, roles: [{ id: 'designer', name: 'Product Designer' }], isProductManager: false, isSupervisor: false, ownedItems: 0 },
      ],
    };
    const api = mockApi({
      ...baseRoutes(),
      'GET /api/products/bill': product,
      'GET /api/products/bill/contributions/CTR-001': scope,
      'POST /api/products/bill/contributions/CTR-001/assign': () => ({ body: { ...scope, reviewer: { id: 'lena-park', name: 'Lena Park', kind: 'human' } } }),
    });
    const { user } = renderApp('/p/bill/reviews/CTR-001', 'maya-chen');
    const picker = await screen.findByRole('combobox', { name: 'Assign another reviewer' });
    const options = within(picker).getAllByRole('option').map((o) => o.textContent);
    expect(options).toEqual(['Choose a member', 'Lena Park (Product Designer)']);
    await user.selectOptions(picker, 'lena-park');
    await user.click(screen.getByRole('button', { name: 'Assign reviewer' }));
    await waitFor(() => expect(api.callsTo('POST', '/api/products/bill/contributions/CTR-001/assign')).toHaveLength(1));
    expect(api.callsTo('POST', '/api/products/bill/contributions/CTR-001/assign')[0]!.body).toEqual({ reviewerId: 'lena-park' });
  });
});
