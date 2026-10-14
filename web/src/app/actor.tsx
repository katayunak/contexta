import { createContext, useCallback, useContext, useEffect, useMemo, useState, type ReactNode } from 'react';
import { setActor } from '../api/client';
import type { Person } from '../api/types';
import { useApi } from '../api/useApi';

const STORAGE_KEY = 'contexta.actor';

interface ActorContextValue {
  people: Person[];
  actorId: string | null;
  actor: Person | undefined;
  setActorId: (id: string) => void;
  reloadPeople: () => void;
  loading: boolean;
  error: string | undefined;
}

const ActorContext = createContext<ActorContextValue | null>(null);

function readStored(): string | null {
  try {
    return window.localStorage.getItem(STORAGE_KEY);
  } catch {
    return null;
  }
}

function writeStored(id: string) {
  try {
    window.localStorage.setItem(STORAGE_KEY, id);
  } catch {
    // Storage can be unavailable (private mode); the choice then lasts for this tab only.
  }
}

/**
 * Tracks who the user is acting as. There is no sign-in yet: the choice is a
 * demo identity, sent with every request, and the server enforces what that
 * person may do.
 */
export function ActorProvider({ children }: { children: ReactNode }) {
  const peopleResult = useApi<{ people: Person[] }>('/api/people');
  const [actorId, setActorIdState] = useState<string | null>(() => {
    const stored = readStored();
    setActor(stored);
    return stored;
  });

  const setActorId = useCallback((id: string) => {
    setActor(id);
    writeStored(id);
    setActorIdState(id);
  }, []);

  const people = useMemo(() => peopleResult.data?.people ?? [], [peopleResult.data]);

  // Default to a Product Manager the first time, or when the stored person no longer exists.
  useEffect(() => {
    if (people.length === 0) return;
    if (actorId && people.some((p) => p.id === actorId)) return;
    const fallback =
      people.find((p) => p.kind === 'human' && p.products.some((pp) => pp.isProductManager)) ??
      people.find((p) => p.kind === 'human') ??
      people[0];
    if (fallback) setActorId(fallback.id);
  }, [people, actorId, setActorId]);

  const value = useMemo<ActorContextValue>(
    () => ({
      people,
      actorId,
      actor: people.find((p) => p.id === actorId),
      setActorId,
      reloadPeople: peopleResult.refresh,
      loading: peopleResult.loading,
      error: peopleResult.error?.message,
    }),
    [people, actorId, setActorId, peopleResult.refresh, peopleResult.loading, peopleResult.error],
  );

  return <ActorContext.Provider value={value}>{children}</ActorContext.Provider>;
}

export function useActor(): ActorContextValue {
  const value = useContext(ActorContext);
  if (!value) throw new Error('useActor must be used inside <ActorProvider>');
  return value;
}
