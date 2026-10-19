export interface FieldError {
  field: string;
  message: string;
}

/** An error reported by the Contexta API, or a failure to reach it. */
export class ApiError extends Error {
  readonly status: number;
  readonly code: string;
  readonly fields: FieldError[];
  /** The answer checks that failed (ai_output_invalid). */
  readonly checks: string[];
  /** How long to wait before trying again (ai_rate_limited), when the provider said. */
  readonly retryAfterSeconds: number | undefined;

  constructor(
    status: number,
    code: string,
    message: string,
    fields: FieldError[] = [],
    extra: { checks?: string[]; retryAfterSeconds?: number } = {},
  ) {
    super(message);
    this.name = 'ApiError';
    this.status = status;
    this.code = code;
    this.fields = fields;
    this.checks = extra.checks ?? [];
    this.retryAfterSeconds = extra.retryAfterSeconds;
  }

  /** The message for one field, if the server reported one. */
  fieldMessage(field: string): string | undefined {
    return this.fields.find((f) => f.field === field)?.message;
  }
}

interface ErrorEnvelope {
  error?: { code?: string; message?: string; fields?: FieldError[]; checks?: string[]; retryAfterSeconds?: number };
}

const unreachable =
  'The Contexta API is not responding. Start it from the repository root with: go run ./cmd/contexta';

/** Header carrying the acting person. Contexta has no authentication yet. */
export const ACTOR_HEADER = 'X-Contexta-Actor';

let currentActor: string | null = null;

/** Sets the person subsequent requests act as. */
export function setActor(personId: string | null) {
  currentActor = personId;
}

export function getActor(): string | null {
  return currentActor;
}

function headers(json: boolean): HeadersInit {
  const h: Record<string, string> = { Accept: 'application/json' };
  if (json) h['Content-Type'] = 'application/json';
  if (currentActor) h[ACTOR_HEADER] = currentActor;
  return h;
}

export async function apiGet<T>(path: string, signal?: AbortSignal): Promise<T> {
  return request<T>('GET', path, undefined, signal);
}

/** Fetches a text resource, such as an item's stored Markdown file. Errors arrive as JSON. */
export async function apiGetText(path: string, signal?: AbortSignal): Promise<string> {
  let response: Response;
  try {
    response = await fetch(path, { signal, headers: currentActor ? { [ACTOR_HEADER]: currentActor } : {} });
  } catch (err) {
    if (signal?.aborted) throw err;
    throw new ApiError(0, 'network_error', unreachable);
  }
  if (!response.ok) return parseResponse<string>(response);
  return response.text();
}

export async function apiSend<T>(method: 'POST' | 'PUT' | 'DELETE', path: string, body?: unknown): Promise<T> {
  return request<T>(method, path, body);
}

async function request<T>(method: string, path: string, body?: unknown, signal?: AbortSignal): Promise<T> {
  let response: Response;
  try {
    response = await fetch(path, {
      method,
      signal,
      headers: headers(body !== undefined),
      body: body === undefined ? undefined : JSON.stringify(body),
    });
  } catch (err) {
    if (signal?.aborted) throw err;
    throw new ApiError(0, 'network_error', unreachable);
  }
  return parseResponse<T>(response);
}

async function parseResponse<T>(response: Response): Promise<T> {
  const text = await response.text();
  let body: unknown;
  if (text) {
    try {
      body = JSON.parse(text);
    } catch {
      body = undefined;
    }
  }

  if (!response.ok) {
    const err = (body as ErrorEnvelope | undefined)?.error;
    if (!err && response.status >= 500) {
      // The dev proxy answers with a plain-text 5xx when the API is down.
      throw new ApiError(response.status, 'unreachable', unreachable);
    }
    throw new ApiError(
      response.status,
      err?.code ?? 'http_error',
      err?.message ?? `Request failed with status ${response.status}.`,
      err?.fields ?? [],
      { checks: err?.checks, retryAfterSeconds: err?.retryAfterSeconds ?? retryAfter(response) },
    );
  }
  if (body === undefined) {
    throw new ApiError(response.status, 'invalid_response', 'The server returned an empty or invalid response.');
  }
  return body as T;
}

/** The Retry-After header in seconds, when it is a number. */
function retryAfter(response: Response): number | undefined {
  const seconds = Number(response.headers.get('Retry-After') ?? '');
  return Number.isFinite(seconds) && seconds > 0 ? seconds : undefined;
}

export function toApiError(err: unknown): ApiError {
  if (err instanceof ApiError) return err;
  const message = err instanceof Error ? err.message : String(err);
  return new ApiError(0, 'unknown', message);
}
