import { screen, waitFor, within } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import type { GraphItem, ItemDetail } from '../../api/types';
import { baseRoutes, contextGraph, overview } from '../../test/fixtures';
import { mockApi, type RecordedCall } from '../../test/mockApi';
import { renderApp } from '../../test/renderApp';

const graphPath = '/api/products/bill/context-graph';

function detail(item: GraphItem, body: string): ItemDetail {
  return {
    ...item,
    body,
    references: [],
    assumptions: [],
    openQuestions: [],
    provenance: { kind: 'human', author: item.owner },
    outgoing: [],
    incoming: [],
    contributions: [],
    history: [],
    permissions: { canProposeChange: false, canArchive: false, canVerifyLinks: false },
  };
}

function graphRoutes(extra: Record<string, unknown> = {}) {
  const plain = contextGraph();
  const rule = plain.items.find((it) => it.id === 'BR-002')!;
  const ghost = contextGraph(true).items.find((it) => it.id === 'BR-004')!;
  return {
    ...baseRoutes(),
    [`GET ${graphPath}`]: (call: RecordedCall) => ({ body: contextGraph(call.query.get('drafts') === 'true') }),
    'GET /api/products/bill/items/BR-002': detail(rule, '## Window\n\nPayments to the same biller within ten minutes are duplicates.'),
    'GET /api/products/bill/items/BR-002/file': () => ({ text: '---\nid: BR-002\ntitle: Duplicate payment detection\n---\n\n## Window\n' }),
    'GET /api/products/bill/items/BR-004': detail(ghost, '## Cut-off'),
    ...extra,
  };
}

const canvas = () => screen.findByRole('group', { name: 'Context graph' });
/** The card's summary line (the test router's location probe is also a status). */
const summary = () => within(screen.getByRole('region', { name: /^Main context, revision/ })).getByRole('status');

describe('context graph', () => {
  it('shows the main context, its sections and their items, in keyboard order', async () => {
    const api = mockApi(graphRoutes());
    renderApp('/p/bill/graph');

    const graph = await canvas();
    const buttons = within(graph).getAllByRole('button');
    expect(buttons[0]).toHaveAccessibleName('Main context, revision 4, 5 items. Needs attention.');
    // Then the ten sections in main-context order, then the items section by section.
    expect(buttons.slice(1, 11).map((b) => b.getAttribute('aria-label')!.split(' section')[0])).toEqual([
      'Product purpose',
      'Users and needs',
      'Scope',
      'Business rules and decisions',
      'Capabilities',
      'UI/UX and user flows',
      'Engineering practices',
      'Backend',
      'Frontend and mobile',
      'QA and acceptance criteria',
    ]);
    expect(buttons.slice(11).map((b) => b.getAttribute('aria-label')!.split(',')[0])).toEqual(['GOAL-001', 'BR-002', 'API-003', 'MOB-001', 'QA-002']);

    expect(within(graph).getByRole('button', { name: 'Users and needs section. Missing. No approved context.' })).toHaveAttribute('data-missing');
    expect(within(graph).getByRole('button', { name: 'Capabilities section. 2 capabilities.' })).toBeInTheDocument();
    expect(within(graph).getByRole('button', { name: /^MOB-001, Payment confirmation screen\. .* For Android and iOS\.$/ })).toBeInTheDocument();
    expect(within(graph).getByRole('button', { name: /^QA-002, .*1 stale link/ })).toHaveAttribute('data-stale');
    expect(summary()).toHaveTextContent('5 approved items · 10 sections · 3 relationships');
    expect(api.callsTo('GET', graphPath)[0]!.query.get('drafts')).toBeNull();
  });

  it('opens an item with its rendered content, raw file, facts and relationships', async () => {
    const api = mockApi(graphRoutes());
    const { user } = renderApp('/p/bill/graph');
    await user.click(within(await canvas()).getByRole('button', { name: /^BR-002,/ }));

    const inspector = await screen.findByRole('complementary', { name: 'Duplicate payment detection' });
    expect(await within(inspector).findByRole('heading', { name: 'Window' })).toBeInTheDocument();
    expect(within(inspector).getByText('duplicate.window_minutes')).toBeInTheDocument();
    expect(within(inspector).getByText('Validated by')).toBeInTheDocument();
    expect(within(inspector).getByText('Implemented by')).toBeInTheDocument();
    expect(within(inspector).getByRole('link', { name: /Open full details/ })).toHaveAttribute('href', '/p/bill/items/BR-002');
    expect(screen.getByTestId('location')).toHaveTextContent('/p/bill/graph?item=BR-002');

    await user.click(within(inspector).getByRole('button', { name: 'Raw file' }));
    expect(await within(inspector).findByLabelText('BR-002.md as stored')).toHaveTextContent('id: BR-002 title: Duplicate payment detection');
    expect(api.callsTo('GET', '/api/products/bill/items/BR-002/file')).toHaveLength(1);

    // Following a relationship selects the other item.
    await user.click(within(inspector).getByRole('button', { name: /QA-002/ }));
    expect(screen.getByTestId('location')).toHaveTextContent('item=QA-002');

    within(await canvas()).getByRole('button', { name: /^QA-002,/ }).focus();
    await user.keyboard('{Escape}');
    expect(screen.queryByRole('complementary', { name: 'Duplicate payment scenarios' })).not.toBeInTheDocument();
  });

  it('highlights a section’s items and lists them', async () => {
    mockApi(graphRoutes());
    const { user } = renderApp('/p/bill/graph');
    const graph = await canvas();
    await user.click(within(graph).getByRole('button', { name: /^Business rules and decisions section/ }));

    expect(within(graph).getByRole('button', { name: /^BR-002,/ })).not.toHaveAttribute('data-dimmed');
    expect(within(graph).getByRole('button', { name: /^GOAL-001,/ })).toHaveAttribute('data-dimmed');
    const panel = screen.getByRole('complementary', { name: 'Business rules and decisions' });
    expect(within(panel).getByText('Built from 1 approved item:')).toBeInTheDocument();
    expect(within(panel).getByRole('button', { name: /BR-002.*Duplicate payment detection/ })).toBeInTheDocument();

    await user.click(within(graph).getByRole('button', { name: /^Capabilities section/ }));
    const caps = screen.getByRole('complementary', { name: 'Capabilities' });
    expect(within(caps).getByText('Biller management')).toBeInTheDocument();
    expect(within(caps).getByText('No approved context')).toBeInTheDocument();
  });

  it('opens a main-context summary from the center', async () => {
    mockApi(graphRoutes());
    const { user } = renderApp('/p/bill/graph');
    await user.click(within(await canvas()).getByRole('button', { name: /^Main context, revision 4/ }));

    const panel = screen.getByRole('complementary', { name: 'Main context' });
    expect(within(panel).getByText('CTR-001 merged', { exact: false })).toBeInTheDocument();
    expect(within(panel).getByText('1 stale relationship')).toBeInTheDocument();
    expect(within(panel).getByText('Sections without context').nextElementSibling).toHaveTextContent('4');
    expect(within(panel).getByRole('link', { name: /Overview/ })).toHaveAttribute('href', '/p/bill/overview');
  });

  it('filters by platform and capability, and hides relationships', async () => {
    mockApi(graphRoutes());
    const { user, container } = renderApp('/p/bill/graph');
    const graph = await canvas();
    expect(container.querySelectorAll('path[data-type]')).toHaveLength(3);

    await user.selectOptions(screen.getByRole('combobox', { name: 'Platform' }), 'android');
    expect(within(graph).getAllByRole('button', { name: /^[A-Z]+-\d+,/ }).map((b) => b.getAttribute('aria-label')!.split(',')[0])).toEqual(['MOB-001']);
    expect(within(graph).getByRole('button', { name: /^Backend section\. 0 of 1\./ })).toBeInTheDocument();
    expect(summary()).toHaveTextContent('1 of 5 approved items match the filters');

    await user.selectOptions(screen.getByRole('combobox', { name: 'Platform' }), '');
    await user.selectOptions(screen.getByRole('combobox', { name: 'Capability' }), '_none');
    expect(within(graph).getAllByRole('button', { name: /^[A-Z]+-\d+,/ })).toHaveLength(1); // API-003 applies to the whole product

    await user.selectOptions(screen.getByRole('combobox', { name: 'Capability' }), '');
    await user.click(screen.getByRole('checkbox', { name: 'Relationships' }));
    expect(container.querySelectorAll('path[data-type]')).toHaveLength(0);
    expect(screen.getByTestId('location')).toHaveTextContent('relations=off');
  });

  it('shows drafts and pending items as faded ghosts that never count', async () => {
    const api = mockApi(graphRoutes());
    const { user, container } = renderApp('/p/bill/graph');
    await canvas();
    await user.click(screen.getByRole('checkbox', { name: 'Drafts and pending, faded' }));

    const graph = await canvas();
    const ghost = await within(graph).findByRole('button', { name: /^BR-004, Biller cut-off times\. .* Proposed, draft\./ });
    expect(ghost).toHaveAttribute('data-ghost');
    expect(api.callsTo('GET', graphPath).at(-1)!.query.get('drafts')).toBe('true');
    expect(within(graph).getByRole('button', { name: /^Main context, revision 4, 5 items/ })).toBeInTheDocument();
    expect(within(graph).getByRole('button', { name: /^Business rules and decisions section\. 1 item\./ })).toBeInTheDocument();
    expect(container.querySelector('path[data-ghost][data-type]')).not.toBeNull();
    expect(summary()).toHaveTextContent('1 proposed item, faded');

    await user.click(ghost);
    const inspector = await screen.findByRole('complementary', { name: 'Biller cut-off times' });
    expect(within(inspector).getByText(/Proposed in CTR-002/)).toBeInTheDocument();
    await user.click(within(inspector).getByRole('button', { name: 'Raw file' }));
    expect(within(inspector).getByText(/No file yet/)).toBeInTheDocument();
    expect(api.callsTo('GET', '/api/products/bill/items/BR-004/file')).toHaveLength(0);
  });

  it('pans with the arrow keys and zooms with the buttons', async () => {
    mockApi(graphRoutes());
    const { user } = renderApp('/p/bill/graph');
    const graph = await canvas();
    const stage = () => graph.querySelector<HTMLElement>('[style*="translate"]')!;
    const before = stage().style.transform;

    graph.focus();
    await user.keyboard('{ArrowLeft}');
    expect(stage().style.transform).not.toBe(before);
    expect(stage().style.transform).toMatch(/translate\(60px, 0px\)/);

    await user.click(screen.getByRole('button', { name: 'Zoom in' }));
    expect(stage().style.transform).toMatch(/scale\(1\.25\)/);
  });

  it('offers a list of the same content', async () => {
    mockApi(graphRoutes());
    const { user } = renderApp('/p/bill/graph');
    await canvas();
    await user.click(screen.getByRole('button', { name: 'List' }));

    expect(screen.queryByRole('group', { name: 'Context graph' })).not.toBeInTheDocument();
    const users = screen.getByRole('heading', { name: /Users and needs/ });
    expect(within(users).getByText('Missing')).toBeInTheDocument();
    expect(screen.getByRole('link', { name: /BR-002.*Duplicate payment detection/ })).toHaveAttribute('href', '/p/bill/items/BR-002');
    expect(screen.getByText('no approved context').closest('li')).toHaveTextContent('Biller management: no approved context');
    expect(screen.getByTestId('location')).toHaveTextContent('view=list');
  });

  it('starts with the list on narrow screens, with a Show graph toggle', async () => {
    const original = window.matchMedia.bind(window);
    vi.spyOn(window, 'matchMedia').mockImplementation((query: string) => ({ ...original(query), matches: query === '(max-width: 760px)' }));
    mockApi(graphRoutes());
    const { user } = renderApp('/p/bill/graph');

    await user.click(await screen.findByRole('button', { name: 'Show graph' }));
    expect(await canvas()).toBeInTheDocument();
    expect(screen.getByTestId('location')).toHaveTextContent('view=graph');
  });

  it('reports a graph that cannot be loaded', async () => {
    mockApi({ ...baseRoutes(), [`GET ${graphPath}`]: () => ({ status: 404, body: { error: { code: 'not_found', message: 'product "bill": not found' } } }) });
    renderApp('/p/bill/graph');
    expect(await screen.findByText('The context graph could not be loaded')).toBeInTheDocument();
  });

  it('is linked from the Overview and the Explorer', async () => {
    mockApi({ ...graphRoutes(), 'GET /api/products/bill/overview': overview(), 'GET /api/products/bill/items': { items: [], total: 0 } });
    const { unmount } = renderApp('/p/bill/overview');
    const panel = await screen.findByRole('region', { name: 'Main context' });
    expect(within(panel).getByRole('link', { name: 'View as graph' })).toHaveAttribute('href', '/p/bill/graph');
    unmount();

    renderApp('/p/bill/explorer');
    const views = await screen.findByRole('group', { name: 'View' });
    await waitFor(() => expect(within(views).getByRole('link', { name: 'Graph' })).toHaveAttribute('href', '/p/bill/graph'));
  });
});
