import { screen, waitFor, within } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import { baseRoutes, billDetail } from '../../test/fixtures';
import { mockApi } from '../../test/mockApi';
import { renderApp } from '../../test/renderApp';

describe('product catalog', () => {
  it('lists products with their leads and status', async () => {
    mockApi(baseRoutes());
    renderApp('/products');

    const list = await screen.findByRole('list', { name: 'Products' });
    const bill = within(list).getByRole('link', { name: /^Bill/ });
    expect(bill).toHaveAttribute('href', '/p/bill/overview');
    expect(within(bill).getByText('Maya Chen')).toBeInTheDocument();
    expect(within(bill).getByText('Marcus Lee')).toBeInTheDocument();
    expect(within(bill).getByText('Needs attention')).toBeInTheDocument();
    expect(within(list).getByRole('link', { name: /^Rewards/ })).toHaveAttribute('href', '/p/rewards/overview');
  });

  it('redirects the root to the catalog', async () => {
    mockApi(baseRoutes());
    renderApp('/');
    expect(await screen.findByRole('heading', { name: 'Product catalog' })).toBeInTheDocument();
  });
});

describe('creating a product', () => {
  it('checks required fields before calling the API', async () => {
    const api = mockApi(baseRoutes());
    const { user } = renderApp('/products/new');
    await user.click(await screen.findByRole('button', { name: 'Create product' }));

    expect(screen.getByText('Name the product.')).toBeInTheDocument();
    expect(screen.getByText('Describe the problem the product solves.')).toBeInTheDocument();
    expect(screen.getByText('List at least one goal.')).toBeInTheDocument();
    expect(screen.getByText('Choose the Product Manager.')).toBeInTheDocument();
    expect(api.callsTo('POST', '/api/products')).toHaveLength(0);
  });

  it('requires a supervisor who is not the Product Manager', async () => {
    mockApi(baseRoutes());
    const { user } = renderApp('/products/new');
    await screen.findAllByRole('option', { name: 'Maya Chen' });
    await user.selectOptions(screen.getByRole('combobox', { name: 'Product Manager' }), 'maya-chen');
    await user.selectOptions(screen.getByRole('combobox', { name: 'Supervisor' }), 'maya-chen');
    await user.click(screen.getByRole('button', { name: 'Create product' }));
    expect(screen.getByText(/supervisor must be a different person/)).toBeInTheDocument();
  });

  it('creates the product with its brief and leadership, then opens it', async () => {
    const api = mockApi({
      ...baseRoutes(),
      'POST /api/products': () => ({ status: 201, body: { ...billDetail, id: 'wallet', name: 'Wallet' } }),
    });
    const { user } = renderApp('/products/new', 'maya-chen');
    await screen.findAllByRole('option', { name: 'Marcus Lee' });

    await user.type(screen.getByRole('textbox', { name: 'Name' }), 'Wallet');
    await user.type(screen.getByRole('textbox', { name: 'Description' }), 'Keep cards in one place.');
    await user.type(screen.getByRole('textbox', { name: 'Problem it solves' }), 'Cards are scattered.');
    await user.type(screen.getByRole('textbox', { name: 'Target users' }), 'Card holders.');
    await user.type(screen.getByRole('textbox', { name: 'Goals' }), 'One wallet{enter}Fewer support calls');
    await user.type(screen.getByRole('textbox', { name: 'Capabilities' }), 'Cards{enter}Payments');
    await user.selectOptions(screen.getByRole('combobox', { name: 'Product Manager' }), 'maya-chen');
    await user.selectOptions(screen.getByRole('combobox', { name: 'Supervisor' }), 'marcus-lee');
    await user.click(screen.getByRole('button', { name: 'Create product' }));

    await waitFor(() => expect(api.callsTo('POST', '/api/products')).toHaveLength(1));
    const call = api.callsTo('POST', '/api/products')[0]!;
    expect(call.actor).toBe('maya-chen');
    expect(call.body).toMatchObject({
      name: 'Wallet',
      problem: 'Cards are scattered.',
      targetUsers: 'Card holders.',
      goals: ['One wallet', 'Fewer support calls'],
      productManagerId: 'maya-chen',
      supervisorId: 'marcus-lee',
      supervisorTitle: 'Engineering Manager',
      capabilities: [
        { name: 'Cards', description: '' },
        { name: 'Payments', description: '' },
      ],
    });
    await waitFor(() => expect(screen.getByTestId('location')).toHaveTextContent('/p/wallet/overview'));
  });

  it('shows field errors returned by the server', async () => {
    mockApi({
      ...baseRoutes(),
      'POST /api/products': () => ({
        status: 422,
        body: { error: { code: 'validation_failed', message: 'Some fields need attention.', fields: [{ field: 'name', message: 'must contain letters or digits' }] } },
      }),
    });
    const { user } = renderApp('/products/new');
    await screen.findAllByRole('option', { name: 'Marcus Lee' });
    await user.type(screen.getByRole('textbox', { name: 'Name' }), '!!!');
    await user.type(screen.getByRole('textbox', { name: 'Description' }), 'd');
    await user.type(screen.getByRole('textbox', { name: 'Problem it solves' }), 'p');
    await user.type(screen.getByRole('textbox', { name: 'Target users' }), 'u');
    await user.type(screen.getByRole('textbox', { name: 'Goals' }), 'g');
    await user.selectOptions(screen.getByRole('combobox', { name: 'Product Manager' }), 'maya-chen');
    await user.selectOptions(screen.getByRole('combobox', { name: 'Supervisor' }), 'marcus-lee');
    await user.click(screen.getByRole('button', { name: 'Create product' }));

    expect(await screen.findByText('must contain letters or digits')).toBeInTheDocument();
    expect(screen.getByTestId('location')).toHaveTextContent('/products/new');
  });
});
