import { vi } from 'vitest';
import { ACTOR_HEADER } from '../api/client';

export interface RecordedCall {
  method: string;
  path: string;
  query: URLSearchParams;
  body: unknown;
  actor: string | null;
}

export interface MockResponse {
  status?: number;
  body?: unknown;
  /** A plain-text body, such as an item's Markdown file, instead of JSON. */
  text?: string;
}

/** A route is a fixed JSON body, or a function of the request. */
export type Route = unknown | ((call: RecordedCall) => MockResponse);

/**
 * Replaces fetch with an in-memory API. Routes are keyed by "METHOD /path"
 * (without the query string). Unmatched requests answer 404 so tests fail
 * visibly instead of hanging.
 */
export function mockApi(routes: Record<string, Route>) {
  const calls: RecordedCall[] = [];
  const fetchMock = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
    const url = new URL(String(input), 'http://localhost');
    const method = (init?.method ?? 'GET').toUpperCase();
    const headers = new Headers(init?.headers);
    const call: RecordedCall = {
      method,
      path: url.pathname,
      query: url.searchParams,
      body: init?.body ? JSON.parse(String(init.body)) : undefined,
      actor: headers.get(ACTOR_HEADER),
    };
    calls.push(call);
    const route = routes[`${method} ${url.pathname}`];
    if (route === undefined) {
      return json({ error: { code: 'not_found', message: `No mock for ${method} ${url.pathname}` } }, 404);
    }
    const result: MockResponse = typeof route === 'function' ? (route as (c: RecordedCall) => MockResponse)(call) : { body: route };
    if (result.text !== undefined) {
      return new Response(result.text, { status: result.status ?? 200, headers: { 'Content-Type': 'text/markdown; charset=utf-8' } });
    }
    return json(result.body, result.status ?? 200);
  });
  vi.stubGlobal('fetch', fetchMock);
  return {
    calls,
    /** Calls matching a method and path, in order. */
    callsTo: (method: string, path: string) => calls.filter((c) => c.method === method && c.path === path),
  };
}

function json(body: unknown, status: number): Response {
  return new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } });
}
