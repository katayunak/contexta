import { screen, waitFor, within } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import type { ProductDetail } from '../../api/types';
import { baseRoutes, billDetail } from '../../test/fixtures';
import { mockApi, type RecordedCall } from '../../test/mockApi';
import { renderApp } from '../../test/renderApp';

const withLegacyRole: ProductDetail = {
  ...billDetail,
  roles: [
    ...billDetail.roles,
    { id: 'payments-analyst', name: 'Payments Analyst', description: '', custom: true, team: '', teamTitle: 'No team', memberCount: 0 },
  ],
};

describe('team and roles', () => {
  it('lets a lead pick the team of a custom role saved without one', async () => {
    let product = withLegacyRole;
    const api = mockApi({
      ...baseRoutes(),
      'GET /api/products/bill': () => ({ body: product }),
      'PUT /api/products/bill/roles/payments-analyst/team': () => {
        product = { ...withLegacyRole, roles: withLegacyRole.roles.map((r) => (r.id === 'payments-analyst' ? { ...r, team: 'tech', teamTitle: 'Tech team' } : r)) };
        return { body: product };
      },
    });
    const { user } = renderApp('/p/bill/team', 'marcus-lee');
    const roles = await screen.findByRole('region', { name: 'Roles' });
    expect(within(roles).getByText('No team')).toBeInTheDocument();
    const form = within(roles).getByRole('form', { name: 'Pick the team of Payments Analyst' });
    expect(within(form).getByRole('button', { name: 'Set team' })).toBeDisabled();
    await user.selectOptions(within(form).getByRole('combobox', { name: /Team of Payments Analyst/ }), 'tech');
    await user.click(within(form).getByRole('button', { name: 'Set team' }));
    await waitFor(() => expect(api.callsTo('PUT', '/api/products/bill/roles/payments-analyst/team')).toHaveLength(1));
    expect(api.callsTo('PUT', '/api/products/bill/roles/payments-analyst/team')[0]!.body).toEqual({ team: 'tech' });
    await waitFor(() => expect(within(roles).queryByRole('form', { name: 'Pick the team of Payments Analyst' })).not.toBeInTheDocument());
  });

  it("tells other members that a lead picks the role's team", async () => {
    mockApi({ ...baseRoutes(), 'GET /api/products/bill': withLegacyRole });
    renderApp('/p/bill/team', 'daniel-okafor');
    const roles = await screen.findByRole('region', { name: 'Roles' });
    expect(roles).toHaveTextContent('A lead picks its team before its instructions can be generated.');
    expect(within(roles).queryByRole('form', { name: /Pick the team/ })).not.toBeInTheDocument();
  });

  it('adds a template role the product does not have yet', async () => {
    const api = mockApi({ ...baseRoutes(), 'POST /api/products/bill/roles': () => ({ status: 201, body: { ...billDetail, missingTemplates: [] } }) });
    const { user } = renderApp('/p/bill/team', 'maya-chen');
    const roles = await screen.findByRole('region', { name: 'Roles' });
    expect(roles).toHaveTextContent('Template roles not in Bill yet');
    await user.click(within(roles).getByRole('button', { name: 'Add the Associate Product Manager role' }));
    await waitFor(() => expect(api.callsTo('POST', '/api/products/bill/roles')).toHaveLength(1));
    expect(api.callsTo('POST', '/api/products/bill/roles')[0]!.body).toEqual({ template: 'associate-product-manager' });
  });

  it('marks the product local-only, and asks before allowing AI providers again', async () => {
    let product = billDetail;
    const api = mockApi({
      ...baseRoutes(),
      'GET /api/products/bill': () => ({ body: product }),
      'PUT /api/products/bill/local-only': (call: RecordedCall) => {
        product = { ...billDetail, localOnly: (call.body as { localOnly: boolean }).localOnly };
        return { body: product };
      },
    });
    const { user } = renderApp('/p/bill/team', 'marcus-lee');
    const card = await screen.findByRole('region', { name: 'Local-only' });
    expect(card).toHaveTextContent('Bill can be sent to the configured AI provider');
    await user.click(within(card).getByRole('button', { name: 'Make it local-only' }));
    expect(api.callsTo('PUT', '/api/products/bill/local-only')[0]!.body).toEqual({ localOnly: true });
    expect(await within(card).findByText('Bill is local-only.')).toBeInTheDocument();

    await user.click(within(card).getByRole('button', { name: 'Allow AI providers…' }));
    expect(card).toHaveTextContent('Its approved context is sent to the configured provider');
    await user.click(within(card).getByRole('button', { name: 'Allow AI providers' }));
    await waitFor(() => expect(api.callsTo('PUT', '/api/products/bill/local-only')).toHaveLength(2));
    expect(api.callsTo('PUT', '/api/products/bill/local-only')[1]!.body).toEqual({ localOnly: false });
  });

  it('shows local-only to members without letting them change it', async () => {
    mockApi({ ...baseRoutes(), 'GET /api/products/bill': { ...billDetail, localOnly: true } });
    renderApp('/p/bill/team', 'daniel-okafor');
    const card = await screen.findByRole('region', { name: 'Local-only' });
    expect(card).toHaveTextContent('Bill is local-only.');
    expect(within(card).queryByRole('button')).not.toBeInTheDocument();
  });
});
