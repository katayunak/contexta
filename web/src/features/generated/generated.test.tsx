import { act, screen, waitFor, within } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { DraftView, MainContext } from '../../api/types';
import { saveTextFile } from '../../lib/download';
import {
  activeDraft,
  activeVersion,
  actors,
  aiRun,
  approvals,
  baseRoutes,
  draftSummary,
  draftView,
  generateStatus,
  mainContext,
  missingApprovers,
  openDraft,
  overview,
  requestSize,
  roleDraftView,
} from '../../test/fixtures';
import { mockApi } from '../../test/mockApi';
import { renderApp } from '../../test/renderApp';
import { rulesEngineCopy } from '../overview/MainContextPanel';
import { runPollMs } from './AIRunStatus';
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

/** Lets the page check its run once more. */
async function nextRunCheck() {
  await act(() => vi.advanceTimersByTimeAsync(runPollMs));
}

describe('generate main context', () => {
  afterEach(() => {
    vi.useRealTimers();
  });

  it('shows what will be sent where before sending anything, then follows the run and opens the new draft', async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    let run = aiRun();
    const api = mockApi({
      ...draftRoutes(),
      ...overviewWith({ active: null, openDraft: null, generate: generateStatus() }),
      'POST /api/products/bill/main-context/drafts': () => ({ status: 202, body: run }),
      'GET /api/products/bill/ai-run': () => ({ body: { run } }),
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
    expect(api.callsTo('POST', '/api/products/bill/main-context/drafts')[0]!.actor).toBe('maya-chen');
    const status = await screen.findByText(/Generating the main context with gemini \(gemini-2\.5-flash\) · 1 min 1\d s · started by Maya Chen/);
    expect(status).toHaveAttribute('role', 'status');
    expect(screen.getByText(/The run continues on the server: you can leave this page/)).toBeInTheDocument();
    expect(screen.queryByText(/Keep this page open/)).not.toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Generate main context' })).toBeDisabled();

    // Waiting to try again.
    run = aiRun({ try: 2, retries: [{ at: run.startedAt, kind: 'unavailable', httpStatus: 503 }], nextTryAt: new Date(Date.now() + 60_000).toISOString() });
    await nextRunCheck();
    expect(await screen.findByText(/The AI provider is unavailable\. Trying again at .* \(try 2 of 4\)\./)).toBeInTheDocument();

    run = aiRun({ state: 'done', try: 2, endedAt: new Date().toISOString(), result: { draft: 'MCD-002', revision: 1 } });
    await nextRunCheck();
    await waitFor(() => expect(screen.getByTestId('location')).toHaveTextContent('/p/bill/generated/MCD-002'));
    expect(await screen.findByRole('heading', { level: 1, name: 'Main-context draft MCD-002' })).toBeInTheDocument();
  });

  it('shows a run started elsewhere, which leads may cancel', async () => {
    const running = aiRun({ by: actors.marcus!, canCancel: true });
    const api = mockApi({
      ...baseRoutes(),
      ...overviewWith({ active: null, openDraft: null, generate: generateStatus({ allowed: false, running: true, reason: 'Generating the main context is running for Bill, started by Marcus Lee.' }), run: running }),
      'POST /api/products/bill/ai-run/cancel': () => ({ body: { ...running, state: 'canceled', canCancel: false, endedAt: new Date().toISOString(), endedBy: actors.maya } }),
    });
    const { user } = renderApp('/p/bill/overview', 'maya-chen');
    const panel = await findPanel();
    expect(within(panel).getByText(/Generating the main context with gemini .* started by Marcus Lee/)).toBeInTheDocument();
    expect(within(panel).getByRole('button', { name: 'Generate main context' })).toBeDisabled();

    await user.click(within(panel).getByRole('button', { name: 'Cancel' }));
    expect(api.callsTo('POST', '/api/products/bill/ai-run/cancel')[0]!.body).toEqual({ id: running.id });
    expect(await within(panel).findByText(/Generating the main context was canceled by Maya Chen .*\. Nothing was saved\./)).toBeInTheDocument();
  });

  it('shows why the latest run failed, and waits as long as the provider asked', async () => {
    const failed = aiRun({
      state: 'failed',
      try: 1,
      endedAt: new Date().toISOString(),
      error: { code: 'ai_rate_limited', message: 'The AI provider\'s per-minute limit was reached. Try again in 180 seconds.', retryAfterSeconds: 180 },
    });
    mockApi({ ...baseRoutes(), ...overviewWith({ active: null, openDraft: null, generate: generateStatus(), run: failed }) });
    renderApp('/p/bill/overview', 'maya-chen');
    const alert = await screen.findByRole('alert');
    expect(alert).toHaveTextContent(aiErrorTitle.ai_rate_limited!);
    expect(alert).toHaveTextContent('Try again in 180 seconds.');
    expect(alert).toHaveTextContent('Generating the main context failed just now, after 1 try.');
    expect(alert).toHaveTextContent('Nothing was saved, and the approved main context is unchanged.');
    expect(screen.getByText(/Try again in 1[78]\d s\./, { selector: '[role="status"]' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Generate main context' })).toBeDisabled();
  });

  it('says that a run the server stopped saved nothing', async () => {
    mockApi({
      ...baseRoutes(),
      ...overviewWith({ active: null, openDraft: null, generate: generateStatus(), run: aiRun({ state: 'interrupted', canCancel: false, endedAt: new Date().toISOString() }) }),
    });
    renderApp('/p/bill/overview', 'marcus-lee');
    expect(await screen.findByText(/Generating the main context was interrupted: the server stopped .*\. Nothing was saved\./)).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Generate main context' })).toBeEnabled();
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

  it('explains why the request was refused', async () => {
    mockApi({
      ...baseRoutes(),
      ...overviewWith({ active: null, openDraft: null, generate: generateStatus() }),
      'POST /api/products/bill/main-context/drafts': () => ({
        status: 503,
        body: { error: { code: 'ai_disabled', message: 'AI generation is off. An administrator can turn it on with CONTEXTA_AI_PROVIDER (see the README).' } },
      }),
    });
    const { user } = renderApp('/p/bill/overview', 'maya-chen');
    await user.click(await screen.findByRole('button', { name: 'Generate main context' }));
    await user.click(screen.getByRole('button', { name: 'Send and generate' }));

    const alert = await screen.findByRole('alert');
    expect(alert).toHaveTextContent(aiErrorTitle.ai_disabled!);
    expect(alert).toHaveTextContent('AI generation is off. An administrator can turn it on with CONTEXTA_AI_PROVIDER (see the README).');
    expect(alert).toHaveTextContent('Nothing was saved, and the approved main context is unchanged.');
    expect(screen.getByTestId('location')).toHaveTextContent('/p/bill/overview');
    expect(screen.getByRole('button', { name: 'Generate main context' })).toBeEnabled();
  });

  it.each([
    ['ai_misconfigured', "The AI provider refused Contexta's configuration (key, model, region or project)."],
    ['ai_unavailable', 'The AI provider is unavailable right now. Try again later.'],
    ['ai_quota_exhausted', "The AI provider's quota is used up. Try again after it resets, or ask an administrator to change the plan."],
    ['ai_input_too_large', 'The approved context is too large for the model: 2000000 tokens, the model accepts 1048576.'],
    ['ai_timeout', 'The AI provider did not answer within 5m0s. Try again.'],
    ['ai_blocked', "The AI provider's safety filters blocked the request or the answer. Trying again will likely give the same result."],
    ['ai_output_truncated', "The answer was cut off at the model's output limit, so nothing was saved. Try again."],
  ])('explains a run that failed with %s', async (code, message) => {
    mockApi({
      ...baseRoutes(),
      ...overviewWith({
        active: null,
        openDraft: null,
        generate: generateStatus(),
        run: aiRun({ state: 'failed', try: code === 'ai_unavailable' ? 4 : 1, endedAt: new Date().toISOString(), error: { code, message } }),
      }),
    });
    renderApp('/p/bill/overview', 'maya-chen');
    const alert = await screen.findByRole('alert');
    expect(alert).toHaveTextContent(aiErrorTitle[code]!);
    expect(alert).toHaveTextContent(message);
    expect(alert).toHaveTextContent(code === 'ai_unavailable' ? 'after 4 tries' : 'after 1 try');
    expect(screen.getByRole('button', { name: 'Generate main context' })).toBeEnabled();
  });

  it('lists the checks an invalid answer failed', async () => {
    mockApi({
      ...baseRoutes(),
      ...overviewWith({
        active: null,
        openDraft: null,
        generate: generateStatus(),
        run: aiRun({
          state: 'failed',
          endedAt: new Date().toISOString(),
          error: {
            code: 'ai_output_invalid',
            message: "The AI answer failed Contexta's checks, so nothing was saved. Generating again may help.",
            checks: ['backend.2: cites BR-999, which is not an approved item', 'section qa_acceptance is missing'],
          },
        }),
      }),
    });
    renderApp('/p/bill/overview', 'maya-chen');
    const alert = await screen.findByRole('alert');
    expect(alert).toHaveTextContent("The answer failed Contexta's checks");
    expect(within(alert).getAllByRole('listitem').map((li) => li.textContent)).toEqual([
      'backend.2: cites BR-999, which is not an approved item',
      'section qa_acceptance is missing',
    ]);
  });

  it('shows a precondition failure as it is', async () => {
    mockApi({
      ...baseRoutes(),
      ...overviewWith({ active: null, openDraft: null, generate: generateStatus() }),
      'POST /api/products/bill/main-context/drafts': () => ({
        status: 409,
        body: { error: { code: 'conflict', message: 'Generating the main context is running for Bill, started by Marcus Lee; wait for it to finish or cancel it.' } },
      }),
    });
    const { user } = renderApp('/p/bill/overview', 'maya-chen');
    await user.click(await screen.findByRole('button', { name: 'Generate main context' }));
    await user.click(screen.getByRole('button', { name: 'Send and generate' }));
    const alert = await screen.findByRole('alert');
    expect(alert).toHaveTextContent('Generation failed');
    expect(alert).toHaveTextContent('Generating the main context is running for Bill, started by Marcus Lee; wait for it to finish or cancel it.');
  });
});

describe('draft page', () => {
  it('shows a fix running on the draft, and approval waits for it', async () => {
    const fixing = aiRun({ action: 'fix', what: 'Fixing MCD-002', draft: 'MCD-002', revision: 1, by: actors.marcus!, canCancel: false });
    mockApi(
      draftRoutes(
        draftView({
          run: fixing,
          canApprove: false,
          permissions: { canApprove: false, canFix: true, canUpdate: false, reason: 'MCD-002 is being fixed; approve its next revision.' },
        }),
      ),
    );
    renderApp('/p/bill/generated/MCD-002', 'maya-chen');
    expect(await screen.findByText(/Fixing MCD-002 with gemini \(gemini-2\.5-flash\) · .* · started by Marcus Lee/)).toBeInTheDocument();
    expect(screen.getByText('MCD-002 is being fixed; approve its next revision.')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Approve' })).toBeDisabled();
    expect(screen.queryByRole('button', { name: 'Cancel' })).not.toBeInTheDocument();
  });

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
      permissions: { canApprove: false, canFix: true, canUpdate: false, reason: "You already approved MCD-002; it needs another person's approval." },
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
    expect(api.callsTo('POST', '/api/products/bill/generated/MCD-002/approve')[0]!.body).toEqual({ revision: 1 });
    expect(panel).toHaveTextContent('Engineering Manager ✓ Marcus Lee');
    expect(panel).toHaveTextContent('Product Manager: waiting (Maya Chen)');
    expect(within(panel).getByRole('button', { name: 'Approve' })).toBeDisabled();
    expect(panel).toHaveTextContent("You already approved MCD-002; it needs another person's approval.");
  });

  it('says when the second approval made the draft active', async () => {
    const before = draftView({ approvals: [approvals.pm], missing: [missingApprovers.supervisor], comparison: null, sections: draftView().sections.map((s) => ({ ...s, change: undefined })) });
    const after: DraftView = {
      ...before,
      status: 'approved',
      label: 'active',
      active: true,
      approvedAt: '2026-10-17T10:00:00Z',
      approvals: [approvals.pm, approvals.supervisor],
      missing: [],
      canApprove: false,
      approvable: false,
      permissions: { canApprove: false, canFix: false, canUpdate: false },
    };
    let current = before;
    mockApi(
      draftRoutes(before, {
        'GET /api/products/bill/generated/MCD-002': () => ({ body: current }),
        'POST /api/products/bill/generated/MCD-002/approve': () => {
          current = after;
          return { body: after };
        },
      }),
    );
    const { user } = renderApp('/p/bill/generated/MCD-002', 'marcus-lee');

    const panel = await screen.findByRole('region', { name: 'Approvals' });
    expect(within(pageHeader()).getByText('Waiting for approval')).toBeInTheDocument();
    await user.click(within(panel).getByRole('button', { name: 'Approve' }));
    await user.click(within(panel).getByRole('button', { name: 'Confirm approval' }));
    expect(await screen.findByText('MCD-002 is now the active main context.')).toBeInTheDocument();
    expect(within(panel).queryByRole('button', { name: 'Approve' })).not.toBeInTheDocument();
    // The page header follows: the label, the description and the download of the approved version.
    expect(await within(pageHeader()).findByText('Active · current')).toBeInTheDocument();
    expect(pageHeader()).toHaveTextContent('Approved by Maya Chen (Product Manager) and Marcus Lee (Engineering Manager).');
    expect(screen.getByRole('button', { name: 'Download MCD-002 (.md)' })).toBeInTheDocument();
  });

  it("can't approve a draft that isn't approvable, and says why", async () => {
    const outdated = draftView({
      label: 'draft_outdated',
      freshness: { current: false, reasons: ['BR-002 v3 → v4'] },
      approvable: false,
      notApprovable: 'MCD-002 is outdated (BR-002 v3 → v4); update it first.',
      canApprove: false,
      permissions: { canApprove: false, canFix: false, canUpdate: true, reason: 'MCD-002 is outdated (BR-002 v3 → v4); update it first.' },
    });
    const api = mockApi(draftRoutes(outdated));
    renderApp('/p/bill/generated/MCD-002', 'maya-chen');

    const panel = await screen.findByRole('region', { name: 'Approvals' });
    expect(within(pageHeader()).getByText('Draft outdated')).toBeInTheDocument();
    expect(within(pageHeader()).getByText('Outdated')).toBeInTheDocument();
    expect(document.body).toHaveTextContent('Outdated: BR-002 v3 → v4. The Product Manager or the Engineering Manager can update it from the current context.');
    expect(panel).toHaveTextContent("Can't be approved: MCD-002 is outdated (BR-002 v3 → v4); update it first.");
    expect(within(panel).getByRole('button', { name: 'Approve' })).toBeDisabled();
    expect(api.callsTo('POST', '/api/products/bill/generated/MCD-002/approve')).toHaveLength(0);
  });

  it('offers no decision to people who may not approve or fix', async () => {
    mockApi(
      draftRoutes(
        draftView({
          canApprove: false,
          permissions: { canApprove: false, canFix: false, canUpdate: false, reason: 'Only the Product Manager and the Engineering Manager approve the main context.' },
        }),
      ),
    );
    renderApp('/p/bill/generated/MCD-002', 'daniel-okafor');
    const panel = await screen.findByRole('region', { name: 'Approvals' });
    expect(within(panel).queryByRole('button')).not.toBeInTheDocument();
    expect(panel).toHaveTextContent('Only the Product Manager and the Engineering Manager approve the main context.');
  });

  it('shows a draft rejected before fixes replaced Reject, with no decision left', async () => {
    const rejected = draftView({
      status: 'rejected',
      label: 'rejected',
      missing: [],
      approvable: false,
      canApprove: false,
      rejection: { person: actors.maya!, at: '2026-10-17T09:00:00Z', feedback: 'QA picks a side in the conflict.' },
      permissions: { canApprove: false, canFix: false, canUpdate: false, reason: "MCD-002 was rejected and can't be approved." },
    });
    mockApi(draftRoutes(rejected));
    renderApp('/p/bill/generated/MCD-002', 'maya-chen');

    const panel = await screen.findByRole('region', { name: 'Approvals' });
    expect(document.body).toHaveTextContent('Rejected by Maya Chen');
    expect(document.body).toHaveTextContent('QA picks a side in the conflict.');
    expect(within(panel).queryByRole('button')).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: /Reject/ })).not.toBeInTheDocument();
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

describe('update an outdated draft', () => {
  it('shows the data notice, then updates in a run; approval waits for it', async () => {
    const outdated = draftView({
      label: 'draft_outdated',
      freshness: { current: false, reasons: ['BR-002 v3 → v4'] },
      approvable: false,
      notApprovable: 'MCD-002 is outdated (BR-002 v3 → v4); update it first.',
      permissions: { canApprove: false, canFix: true, canUpdate: true, reason: 'MCD-002 is outdated; update it first.' },
      notice: { provider: 'gemini', model: 'gemini-2.5-flash' },
    });
    const run = aiRun({ action: 'update', what: 'Updating MCD-002', draft: 'MCD-002', revision: 1 });
    const api = mockApi(
      draftRoutes(outdated, {
        // Sizes are measured only when the notice opens.
        'GET /api/products/bill/generated/MCD-002/notice': {
          provider: 'gemini',
          model: 'gemini-2.5-flash',
          update: requestSize({ text: '6 items in full, 0 as summaries, 31 KB' }),
        },
        'POST /api/products/bill/generated/MCD-002/update': () => ({ status: 202, body: run }),
        'GET /api/products/bill/ai-run': { run },
      }),
    );
    const { user } = renderApp('/p/bill/generated/MCD-002', 'maya-chen');

    expect((await screen.findByText('Outdated:')).parentElement).toHaveTextContent('BR-002 v3 → v4');
    expect(api.callsTo('GET', '/api/products/bill/generated/MCD-002/notice')).toHaveLength(0);
    await user.click(screen.getByRole('button', { name: 'Update MCD-002' }));
    const notice = screen.getByRole('region', { name: 'Before you update' });
    expect(await within(notice).findByText(/Request:/)).toBeInTheDocument();
    expect(notice).toHaveTextContent('Request: 6 items in full, 0 as summaries, 31 KB');
    expect(notice).toHaveTextContent('The AI rewrites only the sections whose sources changed and "In short"');
    expect(notice).toHaveTextContent('approvals given to revision 1 are cleared');
    expect(api.callsTo('POST', '/api/products/bill/generated/MCD-002/update')).toHaveLength(0);

    await user.click(within(notice).getByRole('button', { name: 'Send and update' }));
    expect(api.callsTo('POST', '/api/products/bill/generated/MCD-002/update')[0]!.body).toEqual({ revision: 1 });
    expect(await screen.findByText(/Updating MCD-002 with gemini/)).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Update MCD-002' })).not.toBeInTheDocument();
    expect(screen.queryByRole('region', { name: 'Fix selected parts' })).not.toBeInTheDocument();
  });

  it('says why a person may not update', async () => {
    mockApi(
      draftRoutes(
        draftView({
          label: 'draft_outdated',
          freshness: { current: false, reasons: ['BR-002 v3 → v4'] },
          permissions: { canApprove: false, canFix: false, canUpdate: false, updateReason: 'Only the Product Manager or the Engineering Manager can update the main context.' },
        }),
      ),
    );
    renderApp('/p/bill/generated/MCD-002', 'daniel-okafor');
    expect(await screen.findByText('Only the Product Manager or the Engineering Manager can update the main context.')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: /Update/ })).not.toBeInTheDocument();
    expect(screen.queryByRole('checkbox')).not.toBeInTheDocument();
  });
});

describe('data notice for a new main context', () => {
  it('shows the request size, the largest items, and what a draft based on the active version keeps', async () => {
    mockApi({
      ...baseRoutes(),
      ...overviewWith({
        active: activeVersion({ freshness: { current: false, reasons: ['BR-002 v2 → v3'] } }),
        openDraft: null,
        generate: generateStatus({
          request: requestSize({ text: '5 items in full, 0 as summaries, 24 KB' }),
          basedOn: 'MCD-001',
          keep: [{ id: 'purpose', title: 'Purpose and goals' }],
          rewrite: [
            { id: 'summary', title: 'In short' },
            { id: 'business_rules', title: 'Business rules and decisions' },
          ],
        }),
      }),
      'GET /api/products/bill/generated/MCD-001': activeDraft(),
    });
    const { user } = renderApp('/p/bill/overview', 'maya-chen');
    await user.click(await screen.findByRole('button', { name: 'Generate main context' }));
    const notice = screen.getByRole('region', { name: 'Before you generate' });
    expect(notice).toHaveTextContent('Request: 5 items in full, 0 as summaries, 24 KB, computed by Contexta before sending.');
    expect(notice).toHaveTextContent('BR-002 is 31% of this request');
    expect(notice).toHaveTextContent('The new draft starts from the active version MCD-001. Kept exactly as approved: Purpose and goals. The AI rewrites: In short, Business rules and decisions.');
  });
});

describe('waiting for your approval: role instructions', () => {
  it("lists role instructions for their team's supervisor, linked to the role's page", async () => {
    mockApi({
      ...baseRoutes(),
      'GET /api/products/bill/generated': { drafts: [draftSummary(roleDraftView())] },
      'GET /api/products/bill/contributions': { contributions: [] },
      'GET /api/products/bill/main-context': mainContext(),
      'GET /api/products/bill/features': { features: [] },
    });
    renderApp('/p/bill/supervisor', 'marcus-lee');
    const card = await screen.findByRole('region', { name: 'Waiting for your approval' });
    const row = within(card).getByRole('listitem');
    expect(within(row).getByRole('link', { name: /RID-003 Backend Developer instructions/ })).toHaveAttribute(
      'href',
      '/p/bill/instructions/backend-developer?draft=RID-003',
    );
    expect(row).toHaveTextContent('revision 1 · 0 of 1 approval');
  });
});
