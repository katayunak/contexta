import { render } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { MemoryRouter, useLocation } from 'react-router';
import { AppRoutes } from '../App';
import { ActorProvider } from '../app/actor';

function LocationProbe() {
  const location = useLocation();
  return <output data-testid="location">{location.pathname + location.search}</output>;
}

/** Renders the whole app at `path`, acting as `actorId`. */
export function renderApp(path: string, actorId = 'maya-chen') {
  window.localStorage.setItem('contexta.actor', actorId);
  const user = userEvent.setup();
  const result = render(
    <MemoryRouter initialEntries={[path]}>
      <ActorProvider>
        <AppRoutes />
        <LocationProbe />
      </ActorProvider>
    </MemoryRouter>,
  );
  return { user, ...result };
}
