import { useCallback, useEffect, useState } from 'react';
import { apiGet, toApiError, type ApiError } from './client';

interface State<T> {
  path: string | null;
  data?: T;
  error?: ApiError;
}

export interface ApiResult<T> {
  data: T | undefined;
  error: ApiError | undefined;
  loading: boolean;
  /** Clears the data and fetches again (for "Try again"). */
  reload: () => void;
  /** Fetches again in the background, keeping the current data visible. */
  refresh: () => void;
}

/**
 * Fetches JSON from the API whenever `path` (or `actorKey`) changes. Pass
 * null to skip. Responses for an earlier path are never returned for a newer one.
 */
export function useApi<T>(path: string | null, actorKey?: string | null): ApiResult<T> {
  const [state, setState] = useState<State<T>>({ path: null });
  const [attempt, setAttempt] = useState(0);

  useEffect(() => {
    if (path === null) return;
    const controller = new AbortController();
    apiGet<T>(path, controller.signal).then(
      (data) => setState({ path, data }),
      (err: unknown) => {
        if (!controller.signal.aborted) setState({ path, error: toApiError(err) });
      },
    );
    return () => controller.abort();
  }, [path, attempt, actorKey]);

  const reload = useCallback(() => {
    setState({ path: null });
    setAttempt((n) => n + 1);
  }, []);

  const refresh = useCallback(() => {
    setAttempt((n) => n + 1);
  }, []);

  const settled = path !== null && state.path === path;
  return {
    data: settled ? state.data : undefined,
    error: settled ? state.error : undefined,
    loading: path !== null && !settled,
    reload,
    refresh,
  };
}
