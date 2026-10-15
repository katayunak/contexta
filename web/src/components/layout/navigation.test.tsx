import { screen, waitFor, within } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import { baseRoutes } from '../../test/fixtures';
import { mockApi } from '../../test/mockApi';
import { renderApp } from '../../test/renderApp';

describe('product navigation', () => {
  it('scopes every section to the selected product', async () => {
    mockApi(baseRoutes());
    renderApp('/p/bill/team');
    expect(await screen.findByRole('heading', { name: 'Team & Roles' })).toBeInTheDocument();

    const nav = screen.getByRole('navigation', { name: 'Bill sections' });
    const expected: [RegExp, string][] = [
      [/Overview/, '/p/bill/overview'],
      [/Team & Roles/, '/p/bill/team'],
      [/Context Explorer/, '/p/bill/explorer'],
      [/My work/, '/p/bill/contribute'],
      [/Context guide/, '/p/bill/guide'],
      [/Feature branches/, '/p/bill/features'],
      [/Review Queue/, '/p/bill/reviews'],
      [/Changes & Impact/, '/p/bill/impact'],
      [/Activity/, '/p/bill/activity'],
    ];
    for (const [name, href] of expected) {
      expect(within(nav).getByRole('link', { name })).toHaveAttribute('href', href);
    }
    expect(screen.getByRole('link', { name: /All products/ })).toHaveAttribute('href', '/products');
    // Maya is the Product Manager, not the supervisor.
    expect(within(nav).queryByRole('link', { name: /Supervisor panel/ })).not.toBeInTheDocument();
  });

  it('shows the Supervisor panel only to the supervisor', async () => {
    mockApi(baseRoutes());
    renderApp('/p/bill/team', 'marcus-lee');
    const nav = await screen.findByRole('navigation', { name: 'Bill sections' });
    expect(within(nav).getByRole('link', { name: /Supervisor panel/ })).toHaveAttribute('href', '/p/bill/supervisor');
  });

  it('keeps the current section when switching product', async () => {
    mockApi(baseRoutes());
    const { user } = renderApp('/p/bill/team');
    await screen.findByRole('heading', { name: 'Team & Roles' });

    await user.selectOptions(screen.getByRole('combobox', { name: 'Product' }), 'rewards');

    await waitFor(() => expect(screen.getByTestId('location')).toHaveTextContent('/p/rewards/team'));
    expect(await screen.findByRole('navigation', { name: 'Rewards sections' })).toBeInTheDocument();
    expect(screen.getAllByText('Noah Kim').length).toBeGreaterThan(0);
  });

  it('shows a not-found state for unknown products', async () => {
    mockApi(baseRoutes());
    renderApp('/p/unknown/overview');
    expect(await screen.findByText('Product not found')).toBeInTheDocument();
  });
});

describe('acting as a person', () => {
  it('decides what the person may change and is sent with requests', async () => {
    const api = mockApi({ ...baseRoutes(), 'GET /api/products/bill/contributions': { contributions: [] } });
    const { user } = renderApp('/p/bill/team', 'maya-chen');
    await screen.findByRole('heading', { name: 'Team & Roles' });

    // Maya is the Product Manager, so she manages the team.
    expect(screen.getByRole('button', { name: 'Add member' })).toBeInTheDocument();
    expect(screen.queryByText(/can change the team/)).not.toBeInTheDocument();

    await user.selectOptions(screen.getByRole('combobox', { name: 'Acting as' }), 'daniel-okafor');

    expect(await screen.findByText(/Only the Product Manager \(Maya Chen\)/)).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Add member' })).not.toBeInTheDocument();
    expect(window.localStorage.getItem('contexta.actor')).toBe('daniel-okafor');

    await user.click(within(screen.getByRole('navigation', { name: 'Bill sections' })).getByRole('link', { name: /My work/ }));
    await waitFor(() => expect(api.callsTo('GET', '/api/products/bill/contributions')).toHaveLength(1));
    expect(api.callsTo('GET', '/api/products/bill/contributions')[0]!.actor).toBe('daniel-okafor');
    expect(await screen.findByRole('heading', { name: 'My work' })).toBeInTheDocument();
  });
});
