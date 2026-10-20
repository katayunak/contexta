import { screen, waitFor, within } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import type { CategoryGuide, Guide, RelationSuggestions, RoleGuideDetail } from '../../api/types';
import { baseRoutes, contributionDetail, itemSummary } from '../../test/fixtures';
import { mockApi, type RecordedCall } from '../../test/mockApi';
import { renderApp } from '../../test/renderApp';

const ruleGuide: CategoryGuide = {
  category: 'business_rule',
  purpose: 'A rule the product must enforce.',
  when: 'Write one rule per item.',
  questions: ['What exactly is the rule?', 'Which values does it use?', 'What happens when it is broken?', 'Why does the rule exist?'],
  template: '## Rule\n## Values',
  facts: ['limit.max_amount'],
  relations: [{ type: 'implements', targets: ['product_decision'], why: 'A rule puts a decision into practice.' }],
};

const apiGuide: CategoryGuide = {
  category: 'api_contract',
  purpose: 'Endpoints, requests, responses and errors.',
  when: 'Write one per endpoint.',
  questions: ['Which method and path?', 'What does the request contain?', 'Which errors can it return?', 'Is it idempotent?'],
  template: '## Endpoint\n## Errors',
  facts: ['api.path'],
  relations: [],
};

const guide: Guide = {
  source: 'product',
  problems: [],
  categories: [ruleGuide, apiGuide],
  roles: [{ role: { id: 'backend-developer', name: 'Backend Developer' }, fallback: false, categories: ['api_contract'], reads: ['business_rule'], start: ['Write an API contract for each endpoint you own.'] }],
};

function roleGuide(role: string, name: string, partial: Partial<RoleGuideDetail> = {}): RoleGuideDetail {
  return {
    role: { id: role, name },
    fallback: false,
    categories: ['api_contract', 'business_rule'],
    reads: ['acceptance_criteria'],
    start: [`Start as ${name}.`],
    guides: [apiGuide, ruleGuide],
    instructions: `# Write ${name} context for Bill\n\n| API-002 | Submit payment |`,
    fileName: `contexta-bill-${role}-agent-instructions.md`,
    ...partial,
  };
}

const roleRoute = (call: RecordedCall) => {
  const role = call.path.split('/').pop()!;
  const names: Record<string, string> = { 'backend-developer': 'Backend Developer', 'qa-engineer': 'QA Engineer' };
  return { body: roleGuide(role, names[role] ?? role) };
};

describe('the context guide page', () => {
  it('shows the acting person’s role guide with agent instructions to copy or download', async () => {
    const api = mockApi({
      ...baseRoutes(),
      'GET /api/products/bill/guide': guide,
      'GET /api/products/bill/guide/roles/backend-developer': roleRoute,
      'GET /api/products/bill/guide/roles/qa-engineer': roleRoute,
    });
    const { user } = renderApp('/p/bill/guide', 'daniel-okafor');

    expect(await screen.findByRole('heading', { name: 'Context guide' })).toBeInTheDocument();
    expect(within(screen.getByRole('navigation', { name: 'Bill sections' })).getByRole('link', { name: /Context guide/ })).toHaveAttribute(
      'aria-current',
      'page',
    );
    expect(await screen.findByText('Start as Backend Developer.')).toBeInTheDocument();
    expect(screen.getByRole('list', { name: 'Questions for API contract' })).toHaveTextContent('Which errors can it return?');
    expect(screen.getByLabelText('Template for API contract')).toHaveTextContent('## Endpoint');
    const instructions = screen.getByLabelText('Agent instructions (Markdown)');
    expect(instructions).toHaveTextContent('# Write Backend Developer context for Bill');

    await user.click(screen.getByRole('button', { name: 'Copy' }));
    expect(await screen.findByText('Copied to the clipboard.')).toBeInTheDocument();
    expect(await navigator.clipboard.readText()).toBe('# Write Backend Developer context for Bill\n\n| API-002 | Submit payment |');
    const download = screen.getByRole('link', { name: /Download \(\.md\)/ });
    expect(download).toHaveAttribute('download', 'contexta-bill-backend-developer-agent-instructions.md');
    expect(download.getAttribute('href')).toBe(
      `data:text/markdown;charset=utf-8,${encodeURIComponent('# Write Backend Developer context for Bill\n\n| API-002 | Submit payment |')}`,
    );

    // The acting person's roles come first; any role can be chosen.
    const picker = screen.getByRole('combobox', { name: 'Role' });
    expect(Array.from(picker.querySelectorAll('optgroup')).map((g) => g.label)).toEqual(['Your roles', 'Other roles']);
    await user.selectOptions(picker, 'qa-engineer');
    expect(await screen.findByText('Start as QA Engineer.')).toBeInTheDocument();
    expect(api.callsTo('GET', '/api/products/bill/guide/roles/qa-engineer')[0]!.actor).toBe('daniel-okafor');
    expect(screen.getByTestId('location')).toHaveTextContent('/p/bill/guide?role=qa-engineer');
  });

  it('says when a custom role uses the general guide and when the guide file has problems', async () => {
    mockApi({
      ...baseRoutes(),
      'GET /api/products/bill/guide': { ...guide, source: 'base', problems: ['categories[0].questions: list 4 to 8 questions; there are 1'] },
      'GET /api/products/bill/guide/roles/qa-engineer': roleGuide('qa-engineer', 'QA Engineer', { fallback: true }),
    });
    renderApp('/p/bill/guide?role=qa-engineer', 'amara-nwosu');
    expect(await screen.findByText(/guide.yaml has problems, so the base guide is used/)).toBeInTheDocument();
    expect(screen.getByText('categories[0].questions: list 4 to 8 questions; there are 1')).toBeInTheDocument();
    expect(await screen.findByText('QA Engineer has no guide of its own, so the general guide is used.')).toBeInTheDocument();
  });
});

describe('guidance while writing', () => {
  it('shows the category’s questions, inserts its template and adds suggested facts', async () => {
    mockApi({
      ...baseRoutes(),
      'GET /api/products/bill/items': { items: [], total: 0 },
      'GET /api/products/bill/guide': guide,
    });
    const { user } = renderApp('/p/bill/contribute/new', 'daniel-okafor');
    await screen.findByRole('heading', { name: 'New contribution' });

    const panel = await screen.findByRole('region', { name: 'Guide' });
    expect(within(panel).getByText(/Choose a category/)).toBeInTheDocument();
    await user.selectOptions(screen.getByRole('combobox', { name: 'Category' }), 'business_rule');
    const ruleBox = screen.getByRole('region', { name: 'Guide: Business rule' });
    expect(within(ruleBox).getByText('What happens when it is broken?')).toBeInTheDocument();
    expect(within(ruleBox).getByText(/A rule puts a decision into practice/)).toBeInTheDocument();

    await user.click(within(ruleBox).getByRole('button', { name: 'Insert template' }));
    expect(screen.getByRole('textbox', { name: 'Content (Markdown)' })).toHaveValue('## Rule\n## Values');
    expect(within(ruleBox).queryByRole('button', { name: 'Insert template' })).not.toBeInTheDocument();

    await user.click(within(ruleBox).getByRole('button', { name: 'Add fact limit.max_amount' }));
    expect(screen.getByRole('textbox', { name: 'Fact 1 key' })).toHaveValue('limit.max_amount');
    expect(within(ruleBox).getByRole('button', { name: 'limit.max_amount is already a fact' })).toBeDisabled();

    // The panel collapses.
    await user.click(within(ruleBox).getByRole('button', { name: /Guide: Business rule/ }));
    expect(within(ruleBox).queryByText('What happens when it is broken?')).not.toBeInTheDocument();
  });

  it('finds relationships as the contributor writes and adds suggestions as their own', async () => {
    const suggestions: RelationSuggestions = {
      found: [
        {
          type: 'depends_on',
          target: 'API-002',
          targetItem: { id: 'API-002', title: 'Submit payment', category: 'api_contract', lifecycle: 'active' },
          types: ['depends_on', 'implements'],
          sources: ['mentioned'],
          reasons: ['Mentions API-002 in the body'],
          status: 'proposed',
        },
      ],
      warnings: [],
      suggestions: [
        {
          target: 'BR-002',
          targetItem: { id: 'BR-002', title: 'Duplicate payment window', category: 'business_rule', lifecycle: 'active' },
          types: ['depends_on', 'implements'],
          reasons: ['Also states the fact duplicate.window_minutes'],
        },
      ],
    };
    const api = mockApi({
      ...baseRoutes(),
      'GET /api/products/bill/items': { items: [itemSummary({ id: 'BR-002', title: 'Duplicate payment window' })], total: 1 },
      'POST /api/products/bill/relation-suggestions': suggestions,
      'POST /api/products/bill/contributions': () => ({ status: 201, body: contributionDetail() }),
      'GET /api/products/bill/contributions/CTR-009': contributionDetail(),
    });
    const { user } = renderApp('/p/bill/contribute/new', 'daniel-okafor');
    await screen.findByRole('heading', { name: 'New contribution' });
    await user.selectOptions(screen.getByRole('combobox', { name: 'Category' }), 'client_networking');
    await user.type(screen.getByRole('textbox', { name: 'Title' }), 'Payment client');
    await user.type(screen.getByRole('textbox', { name: 'Content (Markdown)' }), 'Calls API-002.');

    const found = await screen.findByRole('region', { name: 'Relationships Contexta found' }, { timeout: 3000 });
    expect(within(found).getByText('Mentions API-002 in the body')).toBeInTheDocument();
    expect(within(found).getByText(/Maya Chen or Marcus Lee accepts or rejects them after you submit/)).toBeInTheDocument();
    expect(within(found).getByText('Waiting for a decision')).toBeInTheDocument();
    const lookup = api.callsTo('POST', '/api/products/bill/relation-suggestions').at(-1)!;
    expect(lookup.body).toMatchObject({ item: { category: 'client_networking', body: 'Calls API-002.' } });

    const suggested = screen.getByRole('region', { name: 'Suggested relationships' });
    await user.click(within(suggested).getByRole('button', { name: 'Add depends on BR-002' }));
    expect(screen.getByRole('combobox', { name: 'Relationship 1 item' })).toHaveValue('BR-002');

    await user.type(screen.getByRole('textbox', { name: 'Summary' }), 'Calls the payments API.');
    await user.click(screen.getByRole('button', { name: 'Save draft' }));
    await waitFor(() => expect(api.callsTo('POST', '/api/products/bill/contributions')).toHaveLength(1));
    expect(api.callsTo('POST', '/api/products/bill/contributions')[0]!.body).toMatchObject({
      item: { relations: [{ type: 'depends_on', target: 'BR-002' }] },
    });
  });
});
