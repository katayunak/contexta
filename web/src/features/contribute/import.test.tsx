import { screen, waitFor, within } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import type { ImportDraft, ItemFields } from '../../api/types';
import { baseRoutes, contributionDetail, emptyItemFields, featureDetail, scheduledPayments } from '../../test/fixtures';
import { mockApi, type RecordedCall } from '../../test/mockApi';
import { renderApp } from '../../test/renderApp';

function parsed(partial: Partial<ItemFields> = {}, draft: Partial<ImportDraft> = {}): ImportDraft {
  return {
    fileName: '',
    item: { ...emptyItemFields, capability: '', category: '', title: 'Payment retries', summary: 'Only connection errors are retried.', body: '## Rules', ...partial },
    warnings: [],
    declaredRelations: [],
    foundRelations: [],
    relationWarnings: [],
    ...draft,
  };
}

/** A preview route that answers with one parsed draft per uploaded file, in order. */
function previewOf(...drafts: ImportDraft[]) {
  return (call: RecordedCall) => {
    const files = (call.body as { files: { name: string }[] }).files;
    return { body: { drafts: files.map((f, i) => ({ ...drafts[i]!, fileName: f.name })) } };
  };
}

describe('adding context from files', () => {
  it('turns pasted text into a draft in the chosen platform section and saves it', async () => {
    const api = mockApi({
      ...baseRoutes(),
      'POST /api/products/bill/imports/preview': previewOf(parsed({ platforms: ['backend'] })),
      'POST /api/products/bill/imports': () => ({ status: 201, body: { contributions: [contributionDetail()] } }),
      'GET /api/products/bill/contributions': { contributions: [] },
    });
    const { user } = renderApp('/p/bill/contribute/import', 'daniel-okafor');
    await screen.findByRole('heading', { name: 'Add context' });

    // Daniel is a Backend Developer, so the Backend section opens first.
    expect(screen.getByRole('tab', { name: /Backend/ })).toHaveAttribute('aria-selected', 'true');

    await user.type(screen.getByRole('textbox', { name: 'Paste text' }), '# Payment retries');
    await user.click(screen.getByRole('button', { name: 'Add as draft' }));

    await waitFor(() => expect(api.callsTo('POST', '/api/products/bill/imports/preview')).toHaveLength(1));
    expect(api.callsTo('POST', '/api/products/bill/imports/preview')[0]!.body).toEqual({
      files: [{ name: '', content: '# Payment retries' }],
      platforms: ['backend'],
    });
    const card = await screen.findByRole('article', { name: 'Pasted text' });
    expect(within(card).getByRole('textbox', { name: 'Title' })).toHaveValue('Payment retries');
    expect(within(card).getByRole('checkbox', { name: 'Backend' })).toBeChecked();
    expect(screen.getByRole('textbox', { name: 'Paste text' })).toHaveValue('');

    // In the Backend section, backend categories are listed first.
    const category = within(card).getByRole('combobox', { name: 'Category' });
    expect(Array.from(category.querySelectorAll('optgroup')).map((g) => g.label)).toEqual([
      'Backend',
      'Engineering practices',
      'Product',
      'Frontend and mobile',
      'QA',
    ]);
    await user.selectOptions(category, 'integration');
    expect(within(card).getByText(/External providers and services/)).toBeInTheDocument();
    await user.selectOptions(within(card).getByRole('combobox', { name: 'Capability' }), 'payments');
    await user.click(screen.getByRole('button', { name: 'Save as drafts' }));

    await waitFor(() => expect(api.callsTo('POST', '/api/products/bill/imports')).toHaveLength(1));
    const call = api.callsTo('POST', '/api/products/bill/imports')[0]!;
    expect(call.actor).toBe('daniel-okafor');
    expect(call.body).toMatchObject({
      submit: false,
      drafts: [{ fileName: '', item: { title: 'Payment retries', category: 'integration', capability: 'payments', platforms: ['backend'] } }],
    });
    await waitFor(() => expect(screen.getByTestId('location')).toHaveTextContent('/p/bill/contribute?imported=1'));
    expect(await screen.findByText(/Imported 1 draft\./)).toBeInTheDocument();
  });

  it('uploads files in a section, lists files it cannot use and saves only the rest', async () => {
    const api = mockApi({
      ...baseRoutes(),
      'POST /api/products/bill/imports/preview': previewOf(
        parsed({ title: 'Offline queue', category: 'client_behavior', capability: 'payments', platforms: ['ios'] }, { warnings: ['Add a summary: one or two sentences.'] }),
        parsed({}, { error: 'the file is empty', item: { ...emptyItemFields, category: '', title: '' } }),
      ),
      'POST /api/products/bill/imports': () => ({ status: 201, body: { contributions: [contributionDetail()] } }),
      'GET /api/products/bill/contributions': { contributions: [] },
    });
    const { user } = renderApp('/p/bill/contribute/import?platform=ios', 'daniel-okafor');
    await screen.findByRole('heading', { name: 'Add context' });
    expect(screen.getByRole('tab', { name: /iOS/ })).toHaveAttribute('aria-selected', 'true');

    await user.upload(screen.getByLabelText('Upload iOS context files'), [
      new File(['# Offline queue\n\nQueue until online.'], 'offline.md', { type: 'text/markdown' }),
      new File([''], 'empty.md', { type: 'text/markdown' }),
    ]);

    await waitFor(() => expect(api.callsTo('POST', '/api/products/bill/imports/preview')).toHaveLength(1));
    expect(api.callsTo('POST', '/api/products/bill/imports/preview')[0]!.body).toMatchObject({
      files: [{ name: 'offline.md', content: '# Offline queue\n\nQueue until online.' }, { name: 'empty.md', content: '' }],
      platforms: ['ios'],
    });
    const good = await screen.findByRole('article', { name: 'offline.md' });
    expect(within(good).getByText('Add a summary: one or two sentences.')).toBeInTheDocument();
    const bad = screen.getByRole('article', { name: 'empty.md' });
    expect(within(bad).getByRole('alert')).toHaveTextContent('the file is empty');
    expect(screen.getByText('1 draft in 1 section · 1 file could not be used')).toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: 'Save and submit for review' }));
    await waitFor(() => expect(api.callsTo('POST', '/api/products/bill/imports')).toHaveLength(1));
    const body = api.callsTo('POST', '/api/products/bill/imports')[0]!.body as { submit: boolean; drafts: { fileName: string }[] };
    expect(body.submit).toBe(true);
    expect(body.drafts.map((d) => d.fileName)).toEqual(['offline.md']);
    await waitFor(() => expect(screen.getByTestId('location')).toHaveTextContent('/p/bill/contribute?imported=1&submitted=1'));
  });

  it('checks drafts before saving and shows server errors on the right draft', async () => {
    const api = mockApi({
      ...baseRoutes(),
      'POST /api/products/bill/imports/preview': previewOf(parsed()),
      'POST /api/products/bill/imports': () => ({
        status: 422,
        body: { error: { code: 'validation_failed', message: 'Some fields need attention.', fields: [{ field: 'drafts[0].summary', message: 'is required' }] } },
      }),
    });
    const { user } = renderApp('/p/bill/contribute/import?platform=shared', 'maya-chen');
    await screen.findByRole('heading', { name: 'Add context' });
    await user.type(screen.getByRole('textbox', { name: 'Paste text' }), 'Some rule');
    await user.click(screen.getByRole('button', { name: 'Add as draft' }));
    const card = await screen.findByRole('article', { name: 'Pasted text' });

    await user.click(screen.getByRole('button', { name: 'Save as drafts' }));
    expect(within(card).getByText('Choose a category.')).toBeInTheDocument();
    expect(api.callsTo('POST', '/api/products/bill/imports')).toHaveLength(0);

    // A default category fills every draft that has none.
    await user.selectOptions(screen.getByRole('combobox', { name: 'Default category' }), 'business_rule');
    expect(within(card).getByRole('combobox', { name: 'Category' })).toHaveValue('business_rule');

    await user.click(screen.getByRole('button', { name: 'Save and submit for review' }));
    expect(await within(card).findByText('is required')).toBeInTheDocument();
    expect(screen.getByText(/Nothing was saved/)).toBeInTheDocument();
    expect(screen.getByTestId('location')).toHaveTextContent('/p/bill/contribute/import');
  });

  it('only lets product members add context', async () => {
    mockApi(baseRoutes());
    renderApp('/p/bill/contribute/import', 'noah-kim');
    expect(await screen.findByText('Only members of Bill can add context')).toBeInTheDocument();
  });

  it('links every platform section from My work, to upload or to paste', async () => {
    mockApi({ ...baseRoutes(), 'GET /api/products/bill/contributions': { contributions: [] } });
    renderApp('/p/bill/contribute', 'daniel-okafor');
    const card = await screen.findByRole('region', { name: 'Add context' });
    for (const [name, platform] of [
      ['Shared', 'shared'],
      ['Backend', 'backend'],
      ['Frontend', 'frontend'],
      ['Android', 'android'],
      ['iOS', 'ios'],
    ]) {
      expect(within(card).getByRole('link', { name: `Upload ${name} context` })).toHaveAttribute('href', `/p/bill/contribute/import?platform=${platform}`);
      expect(within(card).getByRole('link', { name: `Paste ${name} context` })).toHaveAttribute(
        'href',
        `/p/bill/contribute/import?platform=${platform}&mode=paste`,
      );
    }
    expect(within(card).getByRole('link', { name: 'Open the editor' })).toHaveAttribute('href', '/p/bill/contribute/new');
    expect(screen.getByRole('link', { name: 'Upload or paste context' })).toHaveAttribute('href', '/p/bill/contribute/import?platform=backend');
  });
});

describe('platforms in the editor', () => {
  it('starts with the platform of the section the contributor came from', async () => {
    const api = mockApi({
      ...baseRoutes(),
      'GET /api/products/bill/items': { items: [], total: 0 },
      'POST /api/products/bill/contributions': () => ({ status: 201, body: contributionDetail() }),
      'GET /api/products/bill/contributions/CTR-009': contributionDetail(),
    });
    const { user } = renderApp('/p/bill/contribute/new?platform=android', 'daniel-okafor');
    await screen.findByRole('heading', { name: 'New contribution' });
    expect(screen.getByRole('checkbox', { name: 'Android' })).toBeChecked();
    await user.click(screen.getByRole('checkbox', { name: 'iOS' }));

    await user.selectOptions(screen.getByRole('combobox', { name: 'Category' }), 'push_background');
    expect(screen.getByText(/Notifications, background refresh and app lifecycle/)).toBeInTheDocument();
    // A capability is optional: by default the item applies to the whole product.
    expect(screen.getByRole('combobox', { name: 'Capability' })).toHaveValue('');
    expect(screen.getByRole('option', { name: 'Whole product (no capability)' })).toBeInTheDocument();
    await user.type(screen.getByRole('textbox', { name: 'Title' }), 'Background refresh');
    await user.click(screen.getByRole('button', { name: 'Save draft' }));

    await waitFor(() => expect(api.callsTo('POST', '/api/products/bill/contributions')).toHaveLength(1));
    expect(api.callsTo('POST', '/api/products/bill/contributions')[0]!.body).toMatchObject({
      item: { category: 'push_background', capability: '', platforms: ['android', 'ios'] },
    });
  });
});

describe('adding context to a feature branch', () => {
  it('saves the drafts in the feature and returns to the feature page', async () => {
    const api = mockApi({
      ...baseRoutes(),
      'GET /api/products/bill/features/scheduled-payments': featureDetail(),
      'POST /api/products/bill/imports/preview': previewOf(parsed({ platforms: ['ios'], category: 'client_behavior', capability: 'payments' })),
      'POST /api/products/bill/imports': () => ({
        status: 201,
        body: { contributions: [contributionDetail({ feature: scheduledPayments })] },
      }),
    });
    const { user } = renderApp('/p/bill/contribute/import?platform=ios&feature=scheduled-payments', 'daniel-okafor');
    expect(await screen.findByText(/Adding to feature branch/)).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'Write manually' })).toHaveAttribute(
      'href',
      '/p/bill/contribute/new?platform=ios&feature=scheduled-payments',
    );

    await user.type(screen.getByRole('textbox', { name: 'Paste text' }), '# Schedule screen');
    await user.click(screen.getByRole('button', { name: 'Add as draft' }));
    await screen.findByRole('article', { name: 'Pasted text' });
    await user.click(screen.getByRole('button', { name: 'Save as drafts' }));

    await waitFor(() => expect(api.callsTo('POST', '/api/products/bill/imports')).toHaveLength(1));
    expect(api.callsTo('POST', '/api/products/bill/imports')[0]!.body).toMatchObject({ feature: 'scheduled-payments', submit: false });
    await waitFor(() =>
      expect(screen.getByTestId('location')).toHaveTextContent('/p/bill/features/scheduled-payments?imported=1'),
    );
  });

  it('refuses closed feature branches', async () => {
    mockApi({ ...baseRoutes(), 'GET /api/products/bill/features/scheduled-payments': featureDetail({ status: 'closed', context: undefined }) });
    renderApp('/p/bill/contribute/import?feature=scheduled-payments', 'daniel-okafor');
    expect(await screen.findByText('Scheduled payments is closed')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Save as drafts' })).not.toBeInTheDocument();
  });
});

describe('relationships in imported files', () => {
  it('shows what Contexta found in the file and sends the declared relations back', async () => {
    const api = mockApi({
      ...baseRoutes(),
      'POST /api/products/bill/imports/preview': previewOf(
        parsed(
          { category: 'client_networking', capability: 'payments', platforms: ['ios'] },
          {
            declaredRelations: [
              { type: 'depends_on', target: 'API-002' },
              { type: 'depends_on', target: 'API-404' },
            ],
            foundRelations: [
              {
                type: 'depends_on',
                target: 'API-002',
                targetItem: { id: 'API-002', title: 'Submit payment', category: 'api_contract', lifecycle: 'active' },
                types: ['depends_on', 'implements'],
                sources: ['declared'],
                reasons: ['Declared in the file: depends on API-002'],
                status: 'proposed',
              },
            ],
            relationWarnings: ['API-404 is not an approved item in Bill, so the relation to it was dropped.'],
          },
        ),
      ),
      'POST /api/products/bill/imports': () => ({ status: 201, body: { contributions: [contributionDetail()] } }),
      'GET /api/products/bill/contributions': { contributions: [] },
    });
    const { user } = renderApp('/p/bill/contribute/import?platform=ios', 'daniel-okafor');
    await user.type(await screen.findByRole('textbox', { name: 'Paste text' }), 'Calls API-002.');
    await user.click(screen.getByRole('button', { name: 'Add as draft' }));

    const card = await screen.findByRole('article', { name: 'Pasted text' });
    const found = within(card).getByRole('region', { name: 'Relationships Contexta found' });
    expect(within(found).getByText('Declared in the file: depends on API-002')).toBeInTheDocument();
    expect(within(found).getByText(/API-404 is not an approved item in Bill/)).toBeInTheDocument();
    // The preview already answered for the file as it is.
    expect(api.callsTo('POST', '/api/products/bill/relation-suggestions')).toHaveLength(0);

    await user.click(screen.getByRole('button', { name: 'Save and submit for review' }));
    await waitFor(() => expect(api.callsTo('POST', '/api/products/bill/imports')).toHaveLength(1));
    expect(api.callsTo('POST', '/api/products/bill/imports')[0]!.body).toMatchObject({
      submit: true,
      drafts: [{ declaredRelations: [{ type: 'depends_on', target: 'API-002' }, { type: 'depends_on', target: 'API-404' }] }],
    });
  });
});
