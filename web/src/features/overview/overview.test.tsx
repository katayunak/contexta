import { screen, waitFor, within } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import { baseRoutes, mainContext, overview } from '../../test/fixtures';
import { mockApi } from '../../test/mockApi';
import { renderApp } from '../../test/renderApp';

describe('generated main context', () => {
  it('links every entry to its source and reports conflicts and gaps', async () => {
    mockApi({ ...baseRoutes(), 'GET /api/products/bill/overview': overview() });
    renderApp('/p/bill/overview', 'maya-chen');

    const panel = await screen.findByRole('region', { name: 'Main context' });
    expect(within(panel).getByText(/Revision 4/)).toBeInTheDocument();

    // Conflicts are listed with both values, never resolved.
    expect(within(panel).getByText('1 conflicting decision')).toBeInTheDocument();
    const conflictLinks = within(panel).getAllByRole('link', { name: /BR-002/ });
    expect(conflictLinks[0]).toHaveAttribute('href', '/p/bill/items/BR-002');

    // Missing sections say so and invite a contribution in the right category.
    const users = within(panel).getByRole('region', { name: /Users and needs/ });
    expect(within(users).getByText(/No approved context yet/)).toBeInTheDocument();
    expect(within(users).getByRole('link', { name: /Contribute/ })).toHaveAttribute('href', '/p/bill/contribute/new?category=user_need');

    expect(within(panel).getByText('No approved context')).toBeInTheDocument(); // biller management capability
    expect(within(panel).getByText('May customers retry while processing?')).toBeInTheDocument();
    expect(within(panel).getByText(/changed from v2 to v3/)).toBeInTheDocument();
    expect(within(panel).getByText(/Sources: 3 item versions/)).toBeInTheDocument();
  });

  it('regenerates on request as the acting person', async () => {
    const api = mockApi({
      ...baseRoutes(),
      'GET /api/products/bill/overview': overview(),
      'POST /api/products/bill/main-context/regenerate': { changed: false, mainContext: mainContext() },
    });
    const { user } = renderApp('/p/bill/overview', 'amara-nwosu');
    const panel = await screen.findByRole('region', { name: 'Main context' });
    await user.click(within(panel).getByRole('button', { name: 'Regenerate' }));
    await waitFor(() => expect(api.callsTo('POST', '/api/products/bill/main-context/regenerate')).toHaveLength(1));
    expect(api.callsTo('POST', '/api/products/bill/main-context/regenerate')[0]!.actor).toBe('amara-nwosu');
  });

  it('lets only the Product Manager edit the brief', async () => {
    mockApi({ ...baseRoutes(), 'GET /api/products/bill/overview': overview() });
    renderApp('/p/bill/overview', 'marcus-lee');
    const brief = await screen.findByRole('region', { name: 'Product brief' });
    expect(within(brief).queryByRole('button', { name: 'Edit' })).not.toBeInTheDocument();
  });
});
