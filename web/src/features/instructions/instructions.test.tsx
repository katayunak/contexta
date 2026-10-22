import { act, screen, waitFor, within } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import type { RoleInstructionsRow, RoleStatus } from '../../api/types';
import { saveTextFile } from '../../lib/download';
import {
  actors,
  aiRun,
  approvals,
  baseRoutes,
  draftSummary,
  generateStatus,
  requestSize,
  roleDraftView,
  roleInstructionsView,
  roleRow,
} from '../../test/fixtures';
import { mockApi } from '../../test/mockApi';
import { renderApp } from '../../test/renderApp';
import { runPollMs } from '../generated/AIRunStatus';
import { roleStatusText } from '../generated/documentText';

vi.mock('../../lib/download', () => ({ saveTextFile: vi.fn() }));

const list = '/api/products/bill/role-instructions';

/** Routes of the Backend Developer's page, with RID-003 waiting for Marcus. */
function roleRoutes(draft = roleDraftView(), extra: Record<string, unknown> = {}) {
  return {
    ...baseRoutes(),
    [`GET ${list}`]: roleInstructionsView(),
    'GET /api/products/bill/generated': { drafts: [draftSummary(draft)] },
    [`GET /api/products/bill/generated/${draft.id}`]: draft,
    ...extra,
  };
}

async function nextRunCheck() {
  await act(() => vi.advanceTimersByTimeAsync(runPollMs));
}

describe('role instructions page', () => {
  it("lists the roles the person is shown, with each one's label, notice, Generate, Export and Review and approve", async () => {
    const api = mockApi({
      ...baseRoutes(),
      [`GET ${list}`]: roleInstructionsView(),
      'GET /api/products/bill/exports/roles/backend-developer.md': () => ({ text: '---\ncontexta: role-instructions\n---\n' }),
    });
    const { user } = renderApp('/p/bill/instructions', 'marcus-lee');

    expect(await screen.findByRole('heading', { level: 1, name: 'Role instructions' })).toBeInTheDocument();
    expect(within(screen.getByRole('navigation', { name: 'Bill sections' })).getByRole('link', { name: 'Role instructions' })).toHaveAttribute(
      'href',
      '/p/bill/instructions',
    );
    expect(await screen.findByText(/Without sign-in, anyone can act as anyone, so this only decides what each person is shown\./)).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'MCD-001' })).toHaveAttribute('href', '/p/bill/generated/MCD-001');

    const tech = screen.getByRole('region', { name: 'Tech team' });
    expect(screen.queryByRole('region', { name: 'Product team' })).not.toBeInTheDocument();
    const [backend, qa] = within(tech).getAllByRole('listitem');
    expect(within(backend!).getByText('Waiting for approval')).toBeInTheDocument();
    expect(backend).toHaveTextContent('by the Engineering Manager, RID-003 revision 1');
    expect(backend).toHaveTextContent('2 items it writes · 3 items it reads · 1 linked item');
    expect(within(backend!).getByRole('link', { name: 'Review and approve' })).toHaveAttribute('href', '/p/bill/instructions/backend-developer?draft=RID-003');
    expect(within(backend!).queryByRole('button', { name: /^Generate/ })).not.toBeInTheDocument();

    expect(within(qa!).getByText('New main context: Generate')).toBeInTheDocument();
    expect(within(qa!).getByRole('note')).toHaveTextContent('MCD-001 was approved on 2026-10-16. Generate the QA Engineer instructions for it.');
    expect(within(qa!).getByRole('button', { name: 'Generate QA Engineer instructions' })).toBeEnabled();

    await user.click(within(backend!).getByRole('button', { name: 'Export Backend Developer role view (.md)' }));
    await waitFor(() =>
      expect(saveTextFile).toHaveBeenLastCalledWith('bill-backend-developer-instructions.md', '---\ncontexta: role-instructions\n---\n', 'text/markdown'),
    );
    expect(api.callsTo('GET', '/api/products/bill/exports/roles/backend-developer.md')[0]!.actor).toBe('marcus-lee');
  });

  it('shows what will be sent before generating, then follows the run and opens the new draft', async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    let run = aiRun({ document: 'role_instructions', role: 'qa-engineer', what: 'Generating QA Engineer instructions from MCD-001', by: actors.marcus! });
    const draft = roleDraftView({ id: 'RID-004', role: 'qa-engineer' });
    const api = mockApi({
      ...roleRoutes(draft),
      [`POST ${list}/qa-engineer/drafts`]: () => ({ status: 202, body: run }),
      'GET /api/products/bill/ai-run': () => ({ body: { run } }),
    });
    const { user } = renderApp('/p/bill/instructions', 'marcus-lee');

    await user.click(await screen.findByRole('button', { name: 'Generate QA Engineer instructions' }));
    const notice = screen.getByRole('region', { name: 'Before you generate the QA Engineer instructions' });
    expect(notice).toHaveTextContent('Contexta sends 4 approved items for the QA Engineer role');
    expect(notice).toHaveTextContent('the sections of the approved main context MCD-001 that matter to it');
    expect(notice).toHaveTextContent('to gemini (gemini-2.5-flash)');
    expect(notice).toHaveTextContent('Request: 1 item in full, 3 as summaries, 6 KB, computed by Contexta before sending.');
    expect(within(notice).getByRole('list', { name: 'Largest items in this request' })).toHaveTextContent('BR-002 is 31% of this request');
    expect(notice).toHaveTextContent('once the Engineering Manager approves it');
    expect(api.callsTo('POST', `${list}/qa-engineer/drafts`)).toHaveLength(0);

    try {
      await user.click(within(notice).getByRole('button', { name: 'Send and generate' }));
      expect(api.callsTo('POST', `${list}/qa-engineer/drafts`)[0]!.actor).toBe('marcus-lee');
      expect(await screen.findByText(/Generating QA Engineer instructions from MCD-001 with gemini/)).toBeInTheDocument();
      expect(screen.getByRole('button', { name: 'Generate QA Engineer instructions' })).toBeDisabled();

      run = aiRun({ ...run, state: 'done', endedAt: new Date().toISOString(), result: { draft: 'RID-004', revision: 1 } });
      await nextRunCheck();
      await waitFor(() => expect(screen.getByTestId('location')).toHaveTextContent('/p/bill/instructions/qa-engineer?draft=RID-004'));
      expect(await screen.findByRole('heading', { level: 2, name: 'RID-004' })).toBeInTheDocument();
    } finally {
      vi.useRealTimers();
    }
  });

  it('reaches every label of section 4', async () => {
    const statuses: [RoleStatus, Partial<RoleInstructionsRow>][] = [
      ['none', { draft: undefined, note: 'No main context has been approved yet.' }],
      ['no_context', { draft: undefined, note: 'The Backend Developer role has no approved context yet.' }],
      ['new_main_context', { draft: undefined }],
      ['waiting_for_approval', {}],
      ['approved_current', { canApprove: false }],
      ['approved_outdated', { draft: undefined, approved: 'RID-001', builtFrom: 'MCD-000' }],
    ];
    mockApi({
      ...baseRoutes(),
      [`GET ${list}`]: roleInstructionsView({ roles: statuses.map(([status, p], i) => roleRow({ ...p, status, role: `role-${i}`, name: `Role ${i}` })) }),
    });
    renderApp('/p/bill/instructions', 'marcus-lee');
    const tech = await screen.findByRole('region', { name: 'Tech team' });
    for (const [status] of statuses) expect(within(tech).getByText(roleStatusText[status])).toBeInTheDocument();
    expect(tech).toHaveTextContent('(rules-engine view)');
    expect(tech).toHaveTextContent('RID-001, built from MCD-000');
    expect(screen.queryByRole('button', { name: /Reject/ })).not.toBeInTheDocument();
  });

  it('lists custom roles without a team apart, and says why they wait', async () => {
    mockApi({
      ...baseRoutes(),
      [`GET ${list}`]: roleInstructionsView({
        roles: [roleRow({ role: 'payments-analyst', name: 'Payments Analyst', custom: true, team: '', status: 'new_main_context', draft: undefined, generate: generateStatus({ allowed: false, reason: 'The Payments Analyst role has no team yet; a lead picks one on Team & Roles before its instructions can be generated.' }) })],
      }),
    });
    renderApp('/p/bill/instructions', 'maya-chen');
    const none = await screen.findByRole('region', { name: 'No team' });
    expect(within(none).getByRole('button', { name: 'Generate Payments Analyst instructions' })).toBeDisabled();
    expect(none).toHaveTextContent('a lead picks one on Team & Roles');
  });

  it('says when no main context is approved yet', async () => {
    mockApi({ ...baseRoutes(), [`GET ${list}`]: roleInstructionsView({ mainContext: null, roles: [roleRow({ status: 'none', draft: undefined })] }) });
    renderApp('/p/bill/instructions', 'marcus-lee');
    expect(await screen.findByText(/No main context has been approved yet\. Role instructions are generated from the main context/)).toBeInTheDocument();
    expect(screen.getByText('No approved main context yet')).toBeInTheDocument();
  });

  it('is for product members only', async () => {
    const api = mockApi({ ...baseRoutes() });
    renderApp('/p/wallet/instructions', 'amara-nwosu');
    expect(await screen.findByText('Role instructions are for members of Wallet')).toBeInTheDocument();
    expect(api.callsTo('GET', '/api/products/wallet/role-instructions')).toHaveLength(0);
  });
});

describe("one role's page", () => {
  it('shows the draft for the active main context without "In short", and the team supervisor approves it', async () => {
    const approved = roleDraftView({
      status: 'approved',
      label: 'current',
      approvals: [approvals.supervisor],
      missing: [],
      canApprove: false,
      approvable: false,
      permissions: { canApprove: false, canFix: false, canUpdate: false },
    });
    let current = roleDraftView();
    let view = roleInstructionsView();
    const api = mockApi(
      roleRoutes(current, {
        'GET /api/products/bill/generated/RID-003': () => ({ body: current }),
        [`GET ${list}`]: () => ({ body: view }),
        'POST /api/products/bill/generated/RID-003/approve': () => {
          current = approved;
          view = roleInstructionsView({
            roles: [roleRow({ status: 'approved_current', canApprove: false, approved: 'RID-003', builtFrom: 'MCD-001', note: 'AI-written from the approved main context MCD-001; approved by Marcus Lee (Engineering Manager) on 2026-10-16.' })],
          });
          return { body: approved };
        },
      }),
    );
    const { user } = renderApp('/p/bill/instructions/backend-developer', 'marcus-lee');

    expect(await screen.findByRole('heading', { level: 1, name: 'Backend Developer instructions' })).toBeInTheDocument();
    expect(screen.getByRole('navigation', { name: 'Breadcrumb' })).toHaveTextContent('Backend Developer');
    expect(await screen.findByRole('heading', { level: 2, name: 'RID-003' })).toBeInTheDocument();
    const content = screen.getByRole('region', { name: 'Draft content' });
    expect(within(content).queryByRole('region', { name: 'In short' })).not.toBeInTheDocument();
    expect(within(content).getByRole('region', { name: 'Requirements and decisions' })).toHaveTextContent('Retry failed payments three times.');
    expect(screen.getByText(/Built from 2 items the role writes, sent in full; 3 items it reads and 1 linked item, sent as summaries\./)).toBeInTheDocument();

    const panel = screen.getByRole('region', { name: 'Approvals' });
    expect(panel).toHaveTextContent('Engineering Manager: waiting (Marcus Lee)');
    await user.click(within(panel).getByRole('button', { name: 'Approve' }));
    expect(within(panel).getByText('Approve RID-003 as Engineering Manager?')).toBeInTheDocument();
    expect(panel).toHaveTextContent('Once approved, the Backend Developer export uses these instructions exactly as shown (revision 1)');
    await user.click(within(panel).getByRole('button', { name: 'Confirm approval' }));
    await waitFor(() => expect(api.callsTo('POST', '/api/products/bill/generated/RID-003/approve')).toHaveLength(1));
    expect(api.callsTo('POST', '/api/products/bill/generated/RID-003/approve')[0]!.body).toEqual({ revision: 1 });
    expect(await screen.findByText('Approved RID-003. The Backend Developer export now uses these instructions.')).toBeInTheDocument();
    // The page header, the draft's label and the draft's export follow.
    const header = screen.getByRole('heading', { level: 1 }).parentElement!.parentElement!;
    expect(await within(header).findByText('Approved · current')).toBeInTheDocument();
    expect(header).toHaveTextContent('approved by Marcus Lee (Engineering Manager)');
    expect(await screen.findByRole('button', { name: 'Export Backend Developer RID-003 (.md)' })).toBeInTheDocument();
  });

  it('opens a role-instructions draft linked from elsewhere on its role page', async () => {
    mockApi(roleRoutes());
    renderApp('/p/bill/generated/RID-003', 'marcus-lee');
    await waitFor(() => expect(screen.getByTestId('location')).toHaveTextContent('/p/bill/instructions/backend-developer?draft=RID-003'));
    expect(await screen.findByRole('heading', { level: 1, name: 'Backend Developer instructions' })).toBeInTheDocument();
  });

  it("says when a role's instructions aren't shown to the person", async () => {
    mockApi(roleRoutes());
    renderApp('/p/bill/instructions/designer', 'marcus-lee');
    expect(await screen.findByText("The Product Designer instructions aren't shown to you")).toBeInTheDocument();
    expect(screen.getByText(/this only decides what each person is shown/)).toBeInTheDocument();
  });
});

describe('fix selected parts', () => {
  it('removes entries without AI, and the draft gets its next revision', async () => {
    const next = roleDraftView({
      revision: 2,
      answer: { ...roleDraftView().answer, sections: roleDraftView().answer.sections.map((s) => ({ ...s, paragraphs: s.paragraphs.filter((p) => p.entry !== 'requirements.2') })) },
    });
    let current = roleDraftView();
    const api = mockApi(
      roleRoutes(current, {
        'GET /api/products/bill/generated/RID-003': () => ({ body: current }),
        'POST /api/products/bill/generated/RID-003/fixes': () => {
          current = next;
          return { body: next };
        },
      }),
    );
    const { user } = renderApp('/p/bill/instructions/backend-developer', 'marcus-lee');

    const fix = await screen.findByRole('region', { name: 'Fix selected parts' });
    expect(fix).toHaveTextContent('Nothing selected yet.');
    await user.click(screen.getByRole('checkbox', { name: 'Select requirements.2' }));
    await user.click(within(fix).getByRole('radio', { name: 'Remove' }));
    await user.type(within(fix).getByRole('textbox', { name: 'Why remove requirements.2? (optional, not sent)' }), 'Not a backend rule');
    await user.click(within(fix).getByRole('button', { name: 'Remove 1 entry' }));

    await waitFor(() => expect(api.callsTo('POST', '/api/products/bill/generated/RID-003/fixes')).toHaveLength(1));
    expect(api.callsTo('POST', '/api/products/bill/generated/RID-003/fixes')[0]!.body).toEqual({
      revision: 1,
      entries: [{ ref: 'requirements.2', action: 'remove', note: 'Not a backend rule' }],
    });
    expect(await screen.findByText('Removed 1 entry. RID-003 is now at revision 2; approvals given to revision 1 were cleared.')).toBeInTheDocument();
    expect(screen.queryByText('Retry failed payments three times.')).not.toBeInTheDocument();
    // The draft's header shows the new revision.
    const head = screen.getByRole('heading', { level: 2, name: 'RID-003' }).parentElement!;
    await waitFor(() => expect(head).toHaveTextContent('Revision 2'));
  });

  it('asks for a note, shows the data notice, and fixes with AI in a run', async () => {
    const run = aiRun({ document: 'role_instructions', action: 'fix', role: 'backend-developer', draft: 'RID-003', revision: 1, what: 'Fixing RID-003', by: actors.marcus! });
    const api = mockApi(
      roleRoutes(roleDraftView(), {
        'GET /api/products/bill/generated/RID-003/notice': { provider: 'gemini', model: 'gemini-2.5-flash', fix: requestSize() },
        'POST /api/products/bill/generated/RID-003/fixes': () => ({ status: 202, body: run }),
        'GET /api/products/bill/ai-run': { run },
      }),
    );
    const { user } = renderApp('/p/bill/instructions/backend-developer', 'marcus-lee');

    await user.click(await screen.findByRole('checkbox', { name: 'Select requirements.1' }));
    await user.click(screen.getByRole('checkbox', { name: 'Select requirements.2' }));
    const fix = screen.getByRole('region', { name: 'Fix selected parts' });
    await user.click(within(fix).getAllByRole('radio', { name: 'Remove' })[1]!);
    expect(fix).toHaveTextContent("Your notes are sent to gemini gemini-2.5-flash with the selected parts. Don't include names, emails or secrets.");
    await user.click(within(fix).getByRole('button', { name: 'Fix 1 entry, remove 1' }));
    expect(within(fix).getByText('Say what is wrong, so the AI can fix it.')).toBeInTheDocument();
    expect(api.callsTo('POST', '/api/products/bill/generated/RID-003/fixes')).toHaveLength(0);

    await user.type(within(fix).getByRole('textbox', { name: 'What is wrong with requirements.1?' }), 'The window is five minutes in BR-002 v4.');
    await user.click(within(fix).getByRole('button', { name: 'Fix 1 entry, remove 1' }));
    const notice = within(fix).getByRole('region', { name: 'Before you fix' });
    expect(await within(notice).findByText(/Request:/)).toBeInTheDocument();
    expect(notice).toHaveTextContent('Request: 2 items in full, 3 as summaries, 9 KB');
    expect(notice).toHaveTextContent('The entry you remove is dropped without AI.');
    await user.click(within(notice).getByRole('button', { name: 'Send and fix' }));

    await waitFor(() => expect(api.callsTo('POST', '/api/products/bill/generated/RID-003/fixes')).toHaveLength(1));
    expect(api.callsTo('POST', '/api/products/bill/generated/RID-003/fixes')[0]!.body).toEqual({
      revision: 1,
      entries: [
        { ref: 'requirements.1', action: 'fix', note: 'The window is five minutes in BR-002 v4.' },
        { ref: 'requirements.2', action: 'remove', note: '' },
      ],
    });
    expect(await screen.findByText(/Fixing RID-003 with gemini/)).toBeInTheDocument();
    expect(screen.queryByRole('checkbox', { name: 'Select requirements.1' })).not.toBeInTheDocument();
    expect(screen.getByText('RID-003 is being revised; approve its next revision.')).toBeInTheDocument();
  });

  it("shows the server's reason on the entry when a note names a member", async () => {
    mockApi(
      roleRoutes(roleDraftView(), {
        'POST /api/products/bill/generated/RID-003/fixes': () => ({
          status: 422,
          body: {
            error: {
              code: 'validation_failed',
              message: 'Some fields are invalid.',
              fields: [{ field: 'entries[0].note', message: 'names Maya Chen, a member of Bill; notes are sent to gemini, so leave names and emails out' }],
            },
          },
        }),
      }),
    );
    const { user } = renderApp('/p/bill/instructions/backend-developer', 'marcus-lee');
    await user.click(await screen.findByRole('checkbox', { name: 'Select role_scope.1' }));
    const fix = screen.getByRole('region', { name: 'Fix selected parts' });
    await user.type(within(fix).getByRole('textbox', { name: 'What is wrong with role_scope.1?' }), 'Ask Maya Chen');
    await user.click(within(fix).getByRole('button', { name: 'Fix 1 entry' }));
    await user.click(within(fix).getByRole('button', { name: 'Send and fix' }));
    expect(await within(fix).findByText(/names Maya Chen, a member of Bill/)).toBeInTheDocument();
  });

  it('blocks fixes while any run is running for the product', async () => {
    mockApi(
      roleRoutes(
        roleDraftView({
          running: true,
          permissions: {
            canApprove: true,
            canFix: true,
            canUpdate: false,
            aiReason: 'Generating the QA Engineer instructions is running for Bill, started by Marcus Lee; wait for it to finish. You can remove entries, but not fix them.',
          },
        }),
      ),
    );
    const { user } = renderApp('/p/bill/instructions/backend-developer', 'marcus-lee');
    await user.click(await screen.findByRole('checkbox', { name: 'Select requirements.2' }));
    const fix = screen.getByRole('region', { name: 'Fix selected parts' });
    expect(fix).toHaveTextContent('A generation is running for Bill. Wait for it to finish before fixing.');
    expect(within(fix).getByRole('button', { name: 'Remove 1 entry' })).toBeDisabled();
  });

  it('only removes when AI is off, and says why', async () => {
    mockApi(
      roleRoutes(
        roleDraftView({
          notice: undefined,
          permissions: { canApprove: true, canFix: true, canUpdate: false, aiReason: 'AI generation is off (see the README). You can remove entries, but not fix them.' },
        }),
      ),
    );
    const { user } = renderApp('/p/bill/instructions/backend-developer', 'marcus-lee');
    await user.click(await screen.findByRole('checkbox', { name: 'Select requirements.2' }));
    const fix = screen.getByRole('region', { name: 'Fix selected parts' });
    expect(fix).toHaveTextContent('AI generation is off (see the README). You can remove entries, but not fix them.');
    expect(within(fix).getByRole('radio', { name: 'Fix with AI' })).toBeDisabled();
    expect(within(fix).getByRole('radio', { name: 'Remove' })).toBeChecked();
    expect(within(fix).getByRole('button', { name: 'Remove 1 entry' })).toBeEnabled();
  });

  it('lists the revisions with what they changed and their tokens', async () => {
    const draft = roleDraftView({
      revision: 2,
      revisions: [
        {
          revision: 1,
          kind: 'generated',
          at: '2026-10-17T08:00:00Z',
          by: actors.daniel!,
          sections: [],
          dropped: [],
          entries: [],
          generation: { provider: 'gemini', model: 'gemini-2.5-flash', modelVersion: 'gemini-2.5-flash-001', promptVersion: 'role-instructions-v3', usage: { input: 5400, output: 900, thinking: 120 }, durationMs: 8000 },
          approvals: [],
          current: false,
        },
        {
          revision: 2,
          kind: 'fix',
          at: '2026-10-17T09:00:00Z',
          by: actors.marcus!,
          sections: [],
          dropped: [],
          entries: [{ ref: 'requirements.1', action: 'fix', note: 'The window is five minutes.', before: { entry: 'requirements.1', text: 'Block duplicate payments within ten minutes.', sources: ['BR-002'] } }],
          generation: { provider: 'gemini', model: 'gemini-2.5-flash', modelVersion: 'gemini-2.5-flash-001', promptVersion: 'role-instructions-fix-v1', usage: { input: 6100, output: 140, thinking: 30 }, durationMs: 3000 },
          approvals: [],
          current: true,
        },
      ],
    });
    mockApi(roleRoutes(draft));
    renderApp('/p/bill/instructions/backend-developer', 'marcus-lee');
    const revisions = await screen.findByRole('region', { name: 'Revisions' });
    const [second, first] = within(revisions).getAllByRole('listitem').filter((li) => li.parentElement?.parentElement === revisions);
    expect(second).toHaveTextContent('Revision 2FixedCurrent');
    expect(second).toHaveTextContent('requirements.1 fixed: “The window is five minutes.”');
    expect(second).toHaveTextContent('Before: Block duplicate payments within ten minutes.');
    expect(second).toHaveTextContent('6100 tokens in · 140 out · 30 thinking');
    expect(first).toHaveTextContent('Revision 1Generated');
    expect(first).toHaveTextContent('by Daniel Okafor');
    expect(first).toHaveTextContent('5400 tokens in · 900 out · 120 thinking');
  });
});
