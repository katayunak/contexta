import { useCallback, useState } from 'react';
import { toApiError, type ApiError } from './client';

export interface SubmitState {
  submitting: boolean;
  error: ApiError | undefined;
  /** Runs an API call, tracking progress and errors. Resolves to undefined on failure. */
  run: <T>(action: () => Promise<T>) => Promise<T | undefined>;
  clearError: () => void;
}

export function useSubmit(): SubmitState {
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState<ApiError>();

  const run = useCallback(async <T,>(action: () => Promise<T>): Promise<T | undefined> => {
    setSubmitting(true);
    setError(undefined);
    try {
      return await action();
    } catch (err) {
      setError(toApiError(err));
      return undefined;
    } finally {
      setSubmitting(false);
    }
  }, []);

  const clearError = useCallback(() => setError(undefined), []);
  return { submitting, error, run, clearError };
}

/** A field error from the server, or a client-side one. */
export function fieldError(error: ApiError | undefined, field: string, local?: Record<string, string>): string | undefined {
  return local?.[field] ?? error?.fieldMessage(field);
}
