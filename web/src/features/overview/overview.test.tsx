import { screen, waitFor, within } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import { saveTextFile } from '../../lib/download';
import { baseRoutes, overview } from '../../test/fixtures';
import { mockApi } from '../../test/mockApi';
import { renderApp } from '../../test/renderApp';

vi.mock('../../lib/download', () => ({ saveTextFile: vi.fn() }));

describe('main context (rules-engine view)', () => {
  it('links every entry to its source and reports conflicts and gaps', async () => {
    mockApi({ ...baseRoutes(), 'GET /api/products/bill/overview': overview() });
    renderApp('/p/bill/overview', 'maya-chen');

    const panel = await screen.findByRole('region', { name: 'Main context' });
    expect(within(panel).getByText(/Revision 4/)).toBeInTheDocument();

    // Conflicts are listed with both values, never resolved.
    expect(within(panel).getByText('1 conflicting decision')).toBeInTheDocument();
    const conflictLinks = within(panel).getAllByRole('link', { name: /BR-002/ });
    expect(conflictLinks[0]).toHaveAttribute('href', '/p/bill/items/BR-002');

    expect(within(panel).getByText('No approved context')).toBeInTheDocument(); // biller management capability
    expect(within(panel).getByText('May customers retry while processing?')).toBeInTheDocument();
    expect(within(panel).getByText(/changed from v2 to v3/)).toBeInTheDocument();
    expect(within(panel).getByText(/Sources: 3 item versions/)).toBeInTheDocument();
  });

  it('shows only covered sections and lists the others as not covered yet', async () => {
    mockApi({ ...baseRoutes(), 'GET /api/products/bill/overview': overview() });
    renderApp('/p/bill/overview', 'maya-chen');

    const panel = await screen.findByRole('region', { name: 'Main context' });
    expect(within(panel).getByText('4 of 10 sections covered')).toBeInTheDocument();
    for (const title of ['Product purpose', 'Business rules and decisions', 'Capabilities', 'QA and acceptance criteria']) {
      expect(within(panel).getByRole('region', { name: title })).toBeInTheDocument();
    }
    expect(within(panel).queryByRole('region', { name: 'Users and needs' })).not.toBeInTheDocument();
    expect(within(panel).queryByText('Missing')).not.toBeInTheDocument();

    // Uncovered sections are listed once, with a way to contribute, not as problems.
    const uncovered = within(panel).getByRole('region', { name: 'Not covered yet' });
    expect(within(uncovered).getAllByRole('listitem')).toHaveLength(6);
    expect(within(uncovered).getByRole('link', { name: 'Contribute to Users and needs' })).toHaveAttribute(
      'href',
      '/p/bill/contribute/new?category=user_need',
    );
  });

  it('says the view comes from the rules engine and offers no regeneration', async () => {
    mockApi({ ...baseRoutes(), 'GET /api/products/bill/overview': overview() });
    renderApp('/p/bill/overview', 'amara-nwosu');

    const panel = await screen.findByRole('region', { name: 'Main context' });
    expect(within(panel).getByText('Rules engine · recalculated automatically from merged items. No AI.')).toBeInTheDocument();
    expect(within(panel).queryByRole('button', { name: /Regenerate/ })).not.toBeInTheDocument();
    expect(panel).not.toHaveTextContent(/regenerat/i);
  });

  it('exports the main context, a role view and the manifest as the acting person', async () => {
    const api = mockApi({
      ...baseRoutes(),
      'GET /api/products/bill/overview': overview(),
      'GET /api/products/bill/exports/main-context.md': () => ({ text: '---\ncontexta: main-context\n---\n\n# Bill: main context\n' }),
      'GET /api/products/bill/exports/roles/qa-engineer.md': () => ({ text: '---\ncontexta: role-instructions\n---\n' }),
      'GET /api/products/bill/exports/manifest.json': () => ({ text: '{"contexta":"manifest"}' }),
    });
    const saved = vi.mocked(saveTextFile);
    const { user } = renderApp('/p/bill/overview', 'amara-nwosu');

    const exportsRegion = await screen.findByRole('region', { name: 'Export' });
    expect(exportsRegion).toHaveTextContent('labelled as the rules-engine view (not an approved AI document)');

    await user.click(within(exportsRegion).getByRole('button', { name: 'Download main context (.md)' }));
    await waitFor(() =>
      expect(saved).toHaveBeenLastCalledWith('bill-main-context.md', '---\ncontexta: main-context\n---\n\n# Bill: main context\n', 'text/markdown'),
    );
    expect(api.callsTo('GET', '/api/products/bill/exports/main-context.md')[0]!.actor).toBe('amara-nwosu');

    // The acting person's own role is preselected.
    expect(within(exportsRegion).getByRole('combobox', { name: 'Role view' })).toHaveValue('qa-engineer');
    await user.click(within(exportsRegion).getByRole('button', { name: 'Download role view (.md)' }));
    await waitFor(() => expect(saved).toHaveBeenLastCalledWith('bill-qa-engineer-instructions.md', '---\ncontexta: role-instructions\n---\n', 'text/markdown'));

    await user.click(within(exportsRegion).getByRole('button', { name: 'Download manifest (.json)' }));
    await waitFor(() => expect(saved).toHaveBeenLastCalledWith('bill-contexta-manifest.json', '{"contexta":"manifest"}', 'application/json'));

    await user.click(within(exportsRegion).getByRole('button', { name: 'Copy' }));
    expect(await within(exportsRegion).findByText('Copied the main context to the clipboard.')).toBeInTheDocument();
    expect(await navigator.clipboard.readText()).toBe('---\ncontexta: main-context\n---\n\n# Bill: main context\n');
  });

  it('shows export errors', async () => {
    vi.mocked(saveTextFile).mockClear();
    mockApi({
      ...baseRoutes(),
      'GET /api/products/bill/overview': overview(),
      'GET /api/products/bill/exports/manifest.json': () => ({
        status: 500,
        body: { error: { code: 'internal', message: 'Something went wrong on the server. Check the server log for details.' } },
      }),
    });
    const { user } = renderApp('/p/bill/overview', 'maya-chen');
    const exportsRegion = await screen.findByRole('region', { name: 'Export' });
    await user.click(within(exportsRegion).getByRole('button', { name: 'Download manifest (.json)' }));
    expect(await within(exportsRegion).findByRole('alert')).toHaveTextContent('Something went wrong on the server.');
    expect(saveTextFile).not.toHaveBeenCalled();
  });

  it('hides exports from people outside the product', async () => {
    mockApi({ ...baseRoutes(), 'GET /api/products/bill/overview': overview() });
    renderApp('/p/bill/overview', 'noah-kim');
    await screen.findByRole('region', { name: 'Main context' });
    expect(screen.queryByRole('region', { name: 'Export' })).not.toBeInTheDocument();
  });

  it('lets only the Product Manager edit the brief', async () => {
    mockApi({ ...baseRoutes(), 'GET /api/products/bill/overview': overview() });
    renderApp('/p/bill/overview', 'marcus-lee');
    const brief = await screen.findByRole('region', { name: 'Product brief' });
    expect(within(brief).queryByRole('button', { name: 'Edit' })).not.toBeInTheDocument();
  });
});
