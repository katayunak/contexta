import { screen, waitFor, within } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import type { DraftView, MainContext } from '../../api/types';
import { saveTextFile } from '../../lib/download';
import {
  activeDraft,
  activeVersion,
  actors,
  approvals,
  baseRoutes,
  draftSummary,
  draftView,
  generateStatus,
  mainContext,
  missingApprovers,
  openDraft,
  overview,
} from '../../test/fixtures';
import { mockApi } from '../../test/mockApi';
import { renderApp } from '../../test/renderApp';
import { rulesEngineCopy } from '../overview/MainContextPanel';
import { aiDocumentCopy, aiErrorTitle, identityNote } from './documentText';

vi.mock('../../lib/download', () => ({ saveTextFile: vi.fn() }));

/** No wording may say or imply that AI content is regenerated automatically. */
const automaticRegeneration = /regenerat|generated automatically|updates? (itself|its content)|auto-?generat/i;

function overviewWith(partial: Partial<MainContext>) {
  return { 'GET /api/products/bill/overview': overview({ mainContext: mainContext(partial) }) };
}

/** Routes of the draft page for MCD-002, compared with the active MCD-001. */
function draftRoutes(draft: DraftView = draftView(), extra: Record<string, unknown> = {}) {
  const history = draft.id === 'MCD-001' ? [draft] : [draft, activeDraft()];
  return {
    ...baseRoutes(),
    'GET /api/products/bill/generated/MCD-001': activeDraft(),
    [`GET /api/products/bill/generated/${draft.id}`]: draft,
    'GET /api/products/bill/generated': { drafts: history.map(draftSummary) },
    ...extra,
  };
}

async function findPanel() {
  return screen.findByRole('region', { name: 'Main context' });
}

/** The draft page's header: title, label and freshness. */
function pageHeader() {
  return screen.getByRole('heading', { level: 1 }).parentElement!;
}

describe('main context: approved AI document and rules-engine view', () => {
  it('shows None and only the rules-engine view until a version is approved', async () => {
    mockApi({ ...baseRoutes(), ...overviewWith({ active: null, openDraft: null, generate: generateStatus() }) });
    renderApp('/p/bill/overview', 'maya-chen');

    const panel = await findPanel();
    const status = within(panel).getByRole('region', { name: 'AI-written main context' });
    expect(within(status).getByText('None')).toBeInTheDocument();
    expect(status).toHaveTextContent('(rules-engine view): no version has been approved yet.');
    expect(status).toHaveTextContent(aiDocumentCopy);
    expect(within(panel).queryByRole('tablist')).not.toBeInTheDocument();
    expect(within(panel).getByText(rulesEngineCopy)).toBeInTheDocument();
    expect(within(panel).getByText('4 of 10 sections covered')).toBeInTheDocument();
    expect(panel).not.toHaveTextContent(automaticRegeneration);
  });

  it('shows the approved main context by default, with citations and the rules-engine part marked', async () => {
    mockApi({
      ...baseRoutes(),
      ...overviewWith({ active: activeVersion(), openDraft: null, generate: generateStatus({ allowed: false, reason: 'Only the Product Manager or the Engineering Manager can generate the main context.' }) }),
      'GET /api/products/bill/generated/MCD-001': activeDraft(),
    });
    const { user } = renderApp('/p/bill/overview', 'amara-nwosu');

    const panel = await findPanel();
    const status = within(panel).getByRole('region', { name: 'AI-written main context' });
    expect(within(status).getByText('Active · current')).toBeInTheDocument();
    expect(within(status).getByRole('link', { name: 'MCD-001' })).toHaveAttribute('href', '/p/bill/generated/MCD-001');
    // Only leads generate.
    expect(within(panel).queryByRole('button', { name: 'Generate main context' })).not.toBeInTheDocument();

    expect(within(panel).getByRole('tab', { name: 'Approved main context' })).toHaveAttribute('aria-selected', 'true');
    const view = within(panel).getByRole('tabpanel');
    expect(within(view).getByText('AI-written · approved')).toBeInTheDocument();
    expect(view).toHaveTextContent('approved by Maya Chen (Product Manager) and Marcus Lee (Engineering Manager)');
    expect(view).toHaveTextContent(identityNote);
    expect(await within(view).findByText('Duplicate payments are blocked for ten minutes.')).toBeInTheDocument();
    const rules = within(view).getByRole('region', { name: 'Business rules and decisions' });
    expect(within(rules).getByRole('link', { name: 'BR-002' })).toHaveAttribute('href', '/p/bill/items/BR-002');
    expect(rules).toHaveTextContent('[BR-002 v2]');
    const fromEngine = within(view).getByRole('region', { name: 'From the rules engine' });
    expect(fromEngine).toHaveTextContent('duplicate.window_minutes = 10 (BR-002 v3 · conflict, see below)');
    expect(within(view).queryByText(rulesEngineCopy)).not.toBeInTheDocument();

    await user.click(within(panel).getByRole('tab', { name: 'Rules-engine view' }));
    expect(within(panel).getByRole('tab', { name: 'Rules-engine view' })).toHaveAttribute('aria-selected', 'true');
    expect(within(panel).getByText(rulesEngineCopy)).toBeInTheDocument();
    expect(within(panel).getByText('4 of 10 sections covered')).toBeInTheDocument();

    expect(within(panel).getByRole('region', { name: 'Export' })).toHaveTextContent('the approved AI-written version MCD-001, exactly as approved');
    expect(panel).not.toHaveTextContent(automaticRegeneration);
  });

  it('shows people outside the product the rules-engine view, since versions are for members', async () => {
    const api = mockApi({ ...baseRoutes(), ...overviewWith({ active: activeVersion(), openDraft: null }) });
    const { user } = renderApp('/p/bill/overview', 'noah-kim');

    const panel = await findPanel();
    expect(within(panel).getByRole('tab', { name: 'Rules-engine view' })).toHaveAttribute('aria-selected', 'true');
    expect(within(panel).getByText(rulesEngineCopy)).toBeInTheDocument();
    await user.click(within(panel).getByRole('tab', { name: 'Approved main context' }));
    expect(within(panel).getByRole('tabpanel')).toHaveTextContent('Only members of Bill can read the approved main context.');
    expect(api.callsTo('GET', '/api/products/bill/generated/MCD-001')).toHaveLength(0);
  });

  it('says when the active version is outdated, and why, without replacing it', async () => {
    mockApi({
      ...baseRoutes(),
      ...overviewWith({ active: activeVersion({ freshness: { current: false, reasons: ['BR-002 v3 → v4', 'API-007 added'] } }), openDraft: null }),
      'GET /api/products/bill/generated/MCD-001': activeDraft(),
    });
    renderApp('/p/bill/overview', 'amara-nwosu');

    const panel = await findPanel();
    const status = within(panel).getByRole('region', { name: 'AI-written main context' });
    expect(within(status).getByText('Active · outdated')).toBeInTheDocument();
    expect(status).toHaveTextContent('Affected by: BR-002 v3 → v4; API-007 added');
    const view = within(panel).getByRole('tabpanel');
    expect(within(view).getByRole('note')).toHaveTextContent('Outdated: BR-002 v3 → v4; API-007 added.');
    expect(within(view).getByRole('note')).toHaveTextContent('until it is approved, this one stays active');
    expect(within(panel).getByRole('region', { name: 'Export' })).toHaveTextContent('marked outdated with the reasons');
  });

  it.each([
    {
      name: 'waiting for approval',
      draft: openDraft(),
      label: 'Waiting for approval',
      detail: '1 of 2: Maya Chen approved as Product Manager; waiting for Marcus Lee (Engineering Manager)',
    },
    {
      name: 'outdated',
      draft: openDraft({ label: 'draft_outdated', freshness: { current: false, reasons: ['BR-002 v3 → v4'] }, approvals: [], missing: [] }),
      label: 'Draft outdated',
      detail: 'BR-002 v3 → v4',
    },
    {
      name: 'rejected',
      draft: openDraft({
        label: 'rejected',
        missing: [],
        rejection: { person: actors.marcus!, at: '2026-10-17T09:00:00Z', feedback: 'The QA section picks a side in the conflict.' },
      }),
      label: 'Rejected',
      detail: 'Marcus Lee: The QA section picks a side in the conflict.',
    },
  ])('labels the newest draft when it is $name', async ({ draft, label, detail }) => {
    mockApi({
      ...baseRoutes(),
      ...overviewWith({ active: activeVersion(), openDraft: draft }),
      'GET /api/products/bill/generated/MCD-001': activeDraft(),
    });
    renderApp('/p/bill/overview', 'maya-chen');

    const status = within(await findPanel()).getByRole('region', { name: 'AI-written main context' });
    expect(within(status).getByText(label)).toBeInTheDocument();
    expect(status).toHaveTextContent(detail);
    expect(within(status).getByRole('link', { name: 'Review draft' })).toHaveAttribute('href', '/p/bill/generated/MCD-002');
    if (draft.label === 'waiting_for_approval') expect(status).toHaveTextContent(identityNote);
    else expect(status).not.toHaveTextContent(identityNote);
  });

  it('links activity about a draft to the draft', async () => {
    mockApi({
      ...baseRoutes(),
      'GET /api/products/bill/overview': overview({
        recentActivity: [
          { id: 'ev-1', at: '2026-10-17T08:00:00Z', actor: actors.maya!, kind: 'generated_draft_created', draftId: 'MCD-002', summary: 'Generated main-context draft MCD-002.' },
        ],
      }),
    });
    renderApp('/p/bill/overview', 'maya-chen');
    expect(await screen.findByRole('link', { name: 'MCD-002' })).toHaveAttribute('href', '/p/bill/generated/MCD-002');
    expect(screen.getByText('AI draft generated')).toBeInTheDocument();
  });
});

describe('generate main context', () => {
  it('shows what will be sent where before sending anything, then opens the new draft', async () => {
    const api = mockApi({
      ...draftRoutes(),
      ...overviewWith({ active: null, openDraft: null, generate: generateStatus() }),
      'POST /api/products/bill/main-context/drafts': () => ({ status: 201, body: draftView() }),
    });
    const { user } = renderApp('/p/bill/overview', 'maya-chen');

    await user.click(await screen.findByRole('button', { name: 'Generate main context' }));
    const notice = screen.getByRole('region', { name: 'Before you generate' });
    expect(notice).toHaveTextContent('Contexta sends 3 approved, merged items of Bill, its brief and the rules engine\'s findings to gemini (gemini-2.5-flash).');
    expect(notice).toHaveTextContent("people's names and emails, and keys are never sent");
    expect(notice).toHaveTextContent("On Gemini's unpaid tier, Google may use prompts and responses to improve its products");
    expect(within(notice).getByRole('link', { name: 'Gemini API terms' })).toHaveAttribute('href', 'https://ai.google.dev/gemini-api/terms');
    expect(notice).toHaveTextContent('only when the Product Manager and the Engineering Manager both approve it');
    expect(screen.getByRole('button', { name: 'Generate main context' })).toBeDisabled();
    expect(api.callsTo('POST', '/api/products/bill/main-context/drafts')).toHaveLength(0);

    await user.click(within(notice).getByRole('button', { name: 'Send and generate' }));
    await waitFor(() => expect(screen.getByTestId('location')).toHaveTextContent('/p/bill/generated/MCD-002'));
    expect(api.callsTo('POST', '/api/products/bill/main-context/drafts')[0]!.actor).toBe('maya-chen');
    expect(await screen.findByRole('heading', { level: 1, name: 'Main-context draft MCD-002' })).toBeInTheDocument();
  });

  it('can be canceled at the data notice', async () => {
    const api = mockApi({ ...baseRoutes(), ...overviewWith({ active: null, openDraft: null, generate: generateStatus({ provider: 'fake', model: 'fake-echo' }) }) });
    const { user } = renderApp('/p/bill/overview', 'marcus-lee');
    await user.click(await screen.findByRole('button', { name: 'Generate main context' }));
    const notice = screen.getByRole('region', { name: 'Before you generate' });
    expect(notice).toHaveTextContent('The fake provider runs inside Contexta: nothing leaves this machine');
    expect(notice).not.toHaveTextContent('Gemini');
    await user.click(within(notice).getByRole('button', { name: 'Cancel' }));
    expect(screen.queryByRole('region', { name: 'Before you generate' })).not.toBeInTheDocument();
    expect(api.callsTo('POST', '/api/products/bill/main-context/drafts')).toHaveLength(0);
  });

  it('is disabled with the reason when it is unavailable', async () => {
    mockApi({
      ...baseRoutes(),
      ...overviewWith({ active: null, openDraft: null, generate: generateStatus({ enabled: false, provider: 'off', model: undefined, allowed: false, reason: 'AI generation is off (see the README).' }) }),
    });
    renderApp('/p/bill/overview', 'maya-chen');
    const panel = await findPanel();
    expect(within(panel).getByRole('button', { name: 'Generate main context' })).toBeDisabled();
    expect(within(panel).getByText('AI generation is off (see the README).')).toBeInTheDocument();
    // Everything else keeps working.
    expect(within(panel).getByText('4 of 10 sections covered')).toBeInTheDocument();
    expect(within(panel).getByRole('region', { name: 'Export' })).toBeInTheDocument();
  });

  it.each([
    ['ai_disabled', 503, 'AI generation is off. An administrator can turn it on with CONTEXTA_AI_PROVIDER (see the README).'],
    ['ai_misconfigured', 503, "The AI provider refused Contexta's configuration (key, model, region or project)."],
    ['ai_unavailable', 503, 'The AI provider is unavailable right now. Try again later.'],
    ['ai_quota_exhausted', 429, "The AI provider's quota is used up. Try again after it resets, or ask an administrator to change the plan."],
    ['ai_input_too_large', 413, 'The approved context is too large for the model: 2000000 tokens, the model accepts 1048576.'],
    ['ai_timeout', 504, 'The AI provider did not answer within 2m0s. Try again.'],
    ['ai_blocked', 502, "The AI provider's safety filters blocked the request or the answer. Trying again will likely give the same result."],
    ['ai_output_truncated', 502, "The answer was cut off at the model's output limit, so nothing was saved. Try again."],
  ])('explains %s', async (code, status, message) => {
    mockApi({
      ...baseRoutes(),
      ...overviewWith({ active: null, openDraft: null, generate: generateStatus() }),
      'POST /api/products/bill/main-context/drafts': () => ({ status, body: { error: { code, message } } }),
    });
    const { user } = renderApp('/p/bill/overview', 'maya-chen');
    await user.click(await screen.findByRole('button', { name: 'Generate main context' }));
    await user.click(screen.getByRole('button', { name: 'Send and generate' }));

    const alert = await screen.findByRole('alert');
    expect(alert).toHaveTextContent(aiErrorTitle[code]!);
    expect(alert).toHaveTextContent(message);
    expect(alert).toHaveTextContent('No draft was saved, and the approved main context is unchanged.');
    expect(screen.getByTestId('location')).toHaveTextContent('/p/bill/overview');
    expect(screen.getByRole('button', { name: 'Generate main context' })).toBeEnabled();
  });

  it('lists the checks an invalid answer failed', async () => {
    mockApi({
      ...baseRoutes(),
      ...overviewWith({ active: null, openDraft: null, generate: generateStatus() }),
      'POST /api/products/bill/main-context/drafts': () => ({
        status: 502,
        body: {
          error: {
            code: 'ai_output_invalid',
            message: "The AI answer failed Contexta's checks, so nothing was saved. Generating again may help.",
            checks: ['backend.2: cites BR-999, which is not an approved item', 'section qa_acceptance is missing'],
          },
        },
      }),
    });
    const { user } = renderApp('/p/bill/overview', 'maya-chen');
    await user.click(await screen.findByRole('button', { name: 'Generate main context' }));
    await user.click(screen.getByRole('button', { name: 'Send and generate' }));

    const alert = await screen.findByRole('alert');
    expect(alert).toHaveTextContent("The answer failed Contexta's checks");
    expect(within(alert).getAllByRole('listitem').map((li) => li.textContent)).toEqual([
      'backend.2: cites BR-999, which is not an approved item',
      'section qa_acceptance is missing',
    ]);
  });

  it('waits as long as the provider asks after a rate limit', async () => {
    mockApi({
      ...baseRoutes(),
      ...overviewWith({ active: null, openDraft: null, generate: generateStatus() }),
      'POST /api/products/bill/main-context/drafts': () => ({
        status: 429,
        body: { error: { code: 'ai_rate_limited', message: 'The AI provider is rate-limiting requests. Try again in 30 s.', retryAfterSeconds: 30 } },
      }),
    });
    const { user } = renderApp('/p/bill/overview', 'maya-chen');
    await user.click(await screen.findByRole('button', { name: 'Generate main context' }));
    await user.click(screen.getByRole('button', { name: 'Send and generate' }));

    expect(await screen.findByRole('alert')).toHaveTextContent(aiErrorTitle.ai_rate_limited!);
    expect(screen.getByText(/Try again in 30 s\./, { selector: '[role="status"]' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Generate main context' })).toBeDisabled();
  });

  it('shows a precondition failure as it is', async () => {
    mockApi({
      ...baseRoutes(),
      ...overviewWith({ active: null, openDraft: null, generate: generateStatus() }),
      'POST /api/products/bill/main-context/drafts': () => ({
        status: 409,
        body: { error: { code: 'conflict', message: 'A generation is already running for Bill; wait for it to finish.' } },
      }),
    });
    const { user } = renderApp('/p/bill/overview', 'maya-chen');
    await user.click(await screen.findByRole('button', { name: 'Generate main context' }));
    await user.click(screen.getByRole('button', { name: 'Send and generate' }));
    const alert = await screen.findByRole('alert');
    expect(alert).toHaveTextContent('Generation failed');
    expect(alert).toHaveTextContent('A generation is already running for Bill; wait for it to finish.');
  });
});

describe('draft page', () => {
  it('shows the draft with its citations, warnings, changes, findings and history', async () => {
    mockApi(draftRoutes());
    const { user } = renderApp('/p/bill/generated/MCD-002', 'marcus-lee');

    expect(await screen.findByRole('heading', { level: 1, name: 'Main-context draft MCD-002' })).toBeInTheDocument();
    expect(within(pageHeader()).getByText('Waiting for approval')).toBeInTheDocument();
    expect(within(pageHeader()).getByText('Current')).toBeInTheDocument();
    expect(document.body).toHaveTextContent(aiDocumentCopy);

    const content = screen.getByRole('region', { name: 'Draft content' });
    expect(within(within(content).getByRole('region', { name: 'In short' })).getByText('Unchanged')).toBeInTheDocument();
    const qa = within(content).getByRole('region', { name: 'QA and acceptance criteria' });
    expect(within(qa).getByText('New')).toBeInTheDocument();
    expect(within(qa).getByRole('note')).toHaveTextContent('Takes a side in a conflict: Mentions 5 for duplicate.window_minutes');
    expect(within(qa).getByRole('link', { name: 'QA-002' })).toHaveAttribute('href', '/p/bill/items/QA-002');

    const rules = within(content).getByRole('region', { name: 'Business rules and decisions' });
    expect(within(rules).getByText('Changed')).toBeInTheDocument();
    await user.click(await within(rules).findByRole('button', { name: 'Compare with MCD-001' }));
    expect(within(rules).getByText('Active version MCD-001')).toBeInTheDocument();
    expect(within(rules).getByText('Duplicate payments are blocked for ten minutes.')).toBeInTheDocument();
    expect(within(rules).getByText('Duplicate payments are detected within a time window.')).toBeInTheDocument();
    expect(within(content).getByRole('region', { name: 'From the rules engine' })).toHaveTextContent('duplicate.window_minutes');

    const comparison = screen.getByRole('region', { name: 'Compared with the active version MCD-001' });
    expect(comparison).toHaveTextContent('1 section changed · 1 new · 1 unchanged');
    expect(comparison).toHaveTextContent('BR-002 v2 → v3');
    expect(screen.getByRole('region', { name: 'Warnings' })).toHaveTextContent('Uncited item: No paragraph cites BR-003.');

    const findings = screen.getByRole('region', { name: 'Unresolved when generated' });
    expect(findings).toHaveTextContent('duplicate.window_minutes: 10 in BR-002, 5 in QA-002');
    expect(findings).toHaveTextContent('May customers retry while processing? Owner: Maya Chen');

    const history = screen.getByRole('region', { name: 'History' });
    const rows = await within(history).findAllByRole('listitem');
    expect(rows[0]).toHaveAttribute('aria-current', 'page');
    expect(within(rows[0]!).getByText('Waiting for approval')).toBeInTheDocument();
    expect(rows[0]).toHaveTextContent('Ready · Current');
    expect(within(rows[1]!).getByRole('link', { name: 'MCD-001' })).toHaveAttribute('href', '/p/bill/generated/MCD-001');
    expect(rows[1]).toHaveTextContent('Active · current');
    expect(rows[1]).toHaveTextContent('Approved · Current');

    expect(document.body).not.toHaveTextContent(automaticRegeneration);
  });

  it('approves after a confirmation that says identities are simulated', async () => {
    const after = draftView({
      approvals: [approvals.supervisor],
      missing: [missingApprovers.pm],
      canApprove: false,
      permissions: { canApprove: false, canReject: true, reason: "You already approved MCD-002; it needs another person's approval." },
    });
    const api = mockApi(draftRoutes(draftView(), { 'POST /api/products/bill/generated/MCD-002/approve': () => ({ body: after }) }));
    const { user } = renderApp('/p/bill/generated/MCD-002', 'marcus-lee');

    const panel = await screen.findByRole('region', { name: 'Approvals' });
    expect(panel).toHaveTextContent('Product Manager: waiting (Maya Chen)');
    expect(panel).toHaveTextContent('Engineering Manager: waiting (Marcus Lee)');
    expect(panel).toHaveTextContent(identityNote);

    await user.click(within(panel).getByRole('button', { name: 'Approve' }));
    const confirm = within(panel).getByRole('group', { name: 'Approve MCD-002 as Engineering Manager?' });
    expect(confirm).toHaveTextContent(identityNote);
    expect(api.callsTo('POST', '/api/products/bill/generated/MCD-002/approve')).toHaveLength(0);
    await user.click(within(confirm).getByRole('button', { name: 'Confirm approval' }));

    expect(await screen.findByText('Approved MCD-002 (1 of 2). It needs one more approval.')).toBeInTheDocument();
    expect(api.callsTo('POST', '/api/products/bill/generated/MCD-002/approve')[0]!.actor).toBe('marcus-lee');
    expect(panel).toHaveTextContent('Engineering Manager ✓ Marcus Lee');
    expect(panel).toHaveTextContent('Product Manager: waiting (Maya Chen)');
    expect(within(panel).getByRole('button', { name: 'Approve' })).toBeDisabled();
    expect(panel).toHaveTextContent("You already approved MCD-002; it needs another person's approval.");
  });

  it('says when the second approval made the draft active', async () => {
    const before = draftView({ approvals: [approvals.pm], missing: [missingApprovers.supervisor], comparison: null, sections: draftView().sections.map((s) => ({ ...s, change: undefined })) });
    const after = { ...before, status: 'approved' as const, label: 'active' as const, active: true, approvedAt: '2026-10-17T10:00:00Z', approvals: [approvals.pm, approvals.supervisor], missing: [] };
    mockApi(draftRoutes(before, { 'POST /api/products/bill/generated/MCD-002/approve': () => ({ body: after }) }));
    const { user } = renderApp('/p/bill/generated/MCD-002', 'marcus-lee');

    const panel = await screen.findByRole('region', { name: 'Approvals' });
    await user.click(within(panel).getByRole('button', { name: 'Approve' }));
    await user.click(within(panel).getByRole('button', { name: 'Confirm approval' }));
    expect(await screen.findByText('MCD-002 is now the active main context.')).toBeInTheDocument();
    expect(within(panel).queryByRole('button', { name: 'Approve' })).not.toBeInTheDocument();
  });

  it("can't approve a draft that isn't approvable, and says why", async () => {
    const outdated = draftView({
      label: 'draft_outdated',
      freshness: { current: false, reasons: ['BR-002 v3 → v4'] },
      approvable: false,
      notApprovable: 'MCD-002 is outdated (BR-002 v3 → v4); generate a new draft.',
      canApprove: false,
      permissions: { canApprove: false, canReject: true, reason: 'MCD-002 is outdated (BR-002 v3 → v4); generate a new draft.' },
    });
    const api = mockApi(draftRoutes(outdated));
    renderApp('/p/bill/generated/MCD-002', 'maya-chen');

    const panel = await screen.findByRole('region', { name: 'Approvals' });
    expect(within(pageHeader()).getByText('Draft outdated')).toBeInTheDocument();
    expect(within(pageHeader()).getByText('Outdated')).toBeInTheDocument();
    expect(document.body).toHaveTextContent('Outdated: BR-002 v3 → v4. Generate a new draft from the current context.');
    expect(panel).toHaveTextContent("Can't be approved: MCD-002 is outdated (BR-002 v3 → v4); generate a new draft.");
    expect(within(panel).getByRole('button', { name: 'Approve' })).toBeDisabled();
    expect(api.callsTo('POST', '/api/products/bill/generated/MCD-002/approve')).toHaveLength(0);
  });

  it('offers no decision to people who may not approve or reject', async () => {
    mockApi(draftRoutes(draftView({ canApprove: false, permissions: { canApprove: false, canReject: false, reason: 'Only the Product Manager and the Engineering Manager approve the main context.' } })));
    renderApp('/p/bill/generated/MCD-002', 'daniel-okafor');
    const panel = await screen.findByRole('region', { name: 'Approvals' });
    expect(within(panel).queryByRole('button')).not.toBeInTheDocument();
    expect(panel).toHaveTextContent('Only the Product Manager and the Engineering Manager approve the main context.');
  });

  it('rejects only with feedback', async () => {
    const rejected = draftView({
      status: 'rejected',
      label: 'rejected',
      missing: [],
      approvable: false,
      canApprove: false,
      rejection: { person: actors.maya!, at: '2026-10-17T09:00:00Z', feedback: 'QA picks a side in the conflict.' },
      permissions: { canApprove: false, canReject: false, reason: 'MCD-002 was rejected and can\'t be approved.' },
    });
    const api = mockApi(draftRoutes(draftView(), { 'POST /api/products/bill/generated/MCD-002/reject': () => ({ body: rejected }) }));
    const { user } = renderApp('/p/bill/generated/MCD-002', 'maya-chen');

    const panel = await screen.findByRole('region', { name: 'Approvals' });
    await user.click(within(panel).getByRole('button', { name: 'Reject' }));
    await user.click(within(panel).getByRole('button', { name: 'Reject draft' }));
    expect(within(panel).getByText('Write feedback before rejecting the draft.')).toBeInTheDocument();
    expect(api.callsTo('POST', '/api/products/bill/generated/MCD-002/reject')).toHaveLength(0);

    await user.type(within(panel).getByRole('textbox', { name: /Feedback/ }), 'QA picks a side in the conflict.');
    await user.click(within(panel).getByRole('button', { name: 'Reject draft' }));
    expect(await screen.findByText('Rejected MCD-002.')).toBeInTheDocument();
    expect(api.callsTo('POST', '/api/products/bill/generated/MCD-002/reject')[0]!.body).toEqual({ feedback: 'QA picks a side in the conflict.' });
    expect(document.body).toHaveTextContent('Rejected by Maya Chen');
    expect(document.body).toHaveTextContent('QA picks a side in the conflict.');
    expect(within(panel).queryByRole('button', { name: 'Approve' })).not.toBeInTheDocument();
  });

  it('labels a superseded version and downloads it as approved', async () => {
    const superseded = activeDraft({ label: 'superseded', active: false, freshness: { current: false, reasons: ['BR-002 v2 → v3'] } });
    const api = mockApi({
      ...draftRoutes(superseded),
      'GET /api/products/bill/exports/main-context.md': () => ({ text: '---\ncontexta: main-context\nactive: false\n---\n' }),
    });
    const { user } = renderApp('/p/bill/generated/MCD-001', 'amara-nwosu');

    expect(await screen.findByRole('heading', { level: 1, name: 'Main-context draft MCD-001' })).toBeInTheDocument();
    expect(within(pageHeader()).getByText('Superseded')).toBeInTheDocument();
    expect(document.body).toHaveTextContent('Superseded. A later approved version is the active main context.');
    expect(screen.queryByRole('region', { name: 'Compared with the active version MCD-001' })).not.toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: 'Download MCD-001 (.md)' }));
    await waitFor(() => expect(saveTextFile).toHaveBeenLastCalledWith('bill-main-context.md', '---\ncontexta: main-context\nactive: false\n---\n', 'text/markdown'));
    expect(api.callsTo('GET', '/api/products/bill/exports/main-context.md')[0]!.query.get('draft')).toBe('MCD-001');
  });

  it('reports an unknown draft', async () => {
    mockApi({
      ...baseRoutes(),
      'GET /api/products/bill/generated/MCD-404': () => ({ status: 404, body: { error: { code: 'not_found', message: 'draft "MCD-404" of Bill was not found.' } } }),
    });
    renderApp('/p/bill/generated/MCD-404', 'maya-chen');
    expect(await screen.findByText('MCD-404 could not be loaded')).toBeInTheDocument();
  });
});

describe('waiting for your approval', () => {
  const routes = {
    ...baseRoutes(),
    'GET /api/products/bill/generated': () => ({
      body: { drafts: [draftSummary(draftView({ approvals: [approvals.pm], missing: [missingApprovers.supervisor] })), draftSummary(activeDraft())] },
    }),
    'GET /api/products/bill/contributions': { contributions: [] },
    'GET /api/products/bill/main-context': mainContext(),
    'GET /api/products/bill/features': { features: [] },
  };

  it('lists the drafts the supervisor may approve in the Supervisor panel', async () => {
    mockApi(routes);
    renderApp('/p/bill/supervisor', 'marcus-lee');
    const card = await screen.findByRole('region', { name: 'Waiting for your approval' });
    const rows = within(card).getAllByRole('listitem');
    expect(rows).toHaveLength(1);
    expect(within(rows[0]!).getByRole('link', { name: /MCD-002/ })).toHaveAttribute('href', '/p/bill/generated/MCD-002');
    expect(rows[0]).toHaveTextContent('1 of 2 approvals (Maya Chen, Product Manager)');
  });

  it('lists them in My work, and shows nothing when nothing waits', async () => {
    mockApi(routes);
    renderApp('/p/bill/contribute', 'maya-chen');
    expect(await screen.findByRole('region', { name: 'Waiting for your approval' })).toBeInTheDocument();
  });

  it('shows nothing to people who may not approve', async () => {
    const api = mockApi({ ...routes, 'GET /api/products/bill/generated': { drafts: [draftSummary(draftView({ canApprove: false }))] } });
    renderApp('/p/bill/contribute', 'daniel-okafor');
    await screen.findByRole('heading', { level: 1, name: 'My work' });
    await waitFor(() => expect(api.callsTo('GET', '/api/products/bill/generated')).toHaveLength(1));
    expect(screen.queryByRole('region', { name: 'Waiting for your approval' })).not.toBeInTheDocument();
  });
});
