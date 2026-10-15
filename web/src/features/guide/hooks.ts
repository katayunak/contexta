import { useEffect, useRef, useState } from 'react';
import { apiSend, toApiError, type ApiError } from '../../api/client';
import type { Guide, RelationSuggestionInput, RelationSuggestions } from '../../api/types';
import { useApi } from '../../api/useApi';

/** The product's context guide. Pages fetch it once and pass it down. */
export function useProductGuide(productId: string) {
  return useApi<Guide>(`/api/products/${productId}/guide`);
}

/** How long typing must pause before relationships are looked up again. */
export const SUGGEST_DELAY_MS = 500;

interface SuggestionState {
  data?: RelationSuggestions;
  error?: ApiError;
  loading: boolean;
}

/**
 * Finds relationships for draft content about half a second after it stops
 * changing. Pass null to skip. With `initial`, the first content is not
 * looked up again: the server already answered for it (Add context preview).
 */
export function useRelationSuggestions(
  productId: string,
  input: RelationSuggestionInput | null,
  initial?: RelationSuggestions,
): SuggestionState {
  const key = input ? JSON.stringify(input) : null;
  const firstKey = useRef(key);
  const [state, setState] = useState<SuggestionState>({ data: initial, loading: false });

  useEffect(() => {
    if (key === null || (initial && key === firstKey.current)) return;
    let current = true;
    setState((s) => ({ ...s, loading: true }));
    const timer = setTimeout(() => {
      apiSend<RelationSuggestions>('POST', `/api/products/${productId}/relation-suggestions`, JSON.parse(key)).then(
        (data) => current && setState({ data, loading: false }),
        (err: unknown) => current && setState((s) => ({ data: s.data, error: toApiError(err), loading: false })),
      );
    }, SUGGEST_DELAY_MS);
    return () => {
      current = false;
      clearTimeout(timer);
    };
  }, [productId, key]); // `initial` only matters for the first content

  return state;
}
