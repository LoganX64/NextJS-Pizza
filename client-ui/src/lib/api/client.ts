import type {
  ApiEnvelope,
  ApiErrorBody,
  ApiErrorDetail,
  ApiErrorEnvelope,
  AuthResponse,
  AuthSession,
} from './types';

export const DEFAULT_API_BASE_URL = 'http://localhost:8080';

export const REFRESH_PATH = '/api/v1/auth/refresh';

/** Auth endpoints where a 401 means bad credentials, not an expired access token. */
const CREDENTIAL_ONLY_PATHS = new Set<string>([
  '/api/v1/auth/login',
  '/api/v1/auth/register',
  '/api/v1/auth/refresh',
  '/api/v1/auth/verify-email',
  '/api/v1/auth/resend-verification',
  '/api/v1/auth/forgot-password',
  '/api/v1/auth/reset-password',
]);

export type HttpMethod = 'GET' | 'POST' | 'PUT' | 'PATCH' | 'DELETE';

export type QueryValue = string | number | boolean | null | undefined;

export interface RequestOptions {
  method?: HttpMethod;
  body?: unknown;
  query?: Record<string, QueryValue | QueryValue[]>;
  headers?: HeadersInit;
  /** Attach the in-memory access token (default true) and allow cookie-based refresh on 401. */
  auth?: boolean;
  signal?: AbortSignal;
  idempotencyKey?: string;
}

export type FetchLike = (input: RequestInfo | URL, init?: RequestInit) => Promise<Response>;

export interface ApiClientOptions {
  /** Defaults to `NEXT_PUBLIC_API_URL` and falls back to `http://localhost:8080`. */
  baseUrl?: string;
  /** Injectable fetch implementation for tests. Defaults to `globalThis.fetch`. */
  fetchImpl?: FetchLike;
  /** Called whenever the in-memory access token changes (login, refresh, logout). */
  onAccessTokenChange?: (token: string | null) => void;
}

/** Error thrown for non-2xx API responses, mapped from the standard error envelope. */
export class ApiError extends Error {
  readonly status: number;
  readonly code: string;
  readonly details?: ApiErrorDetail[];
  readonly requestId?: string;

  constructor(status: number, body: ApiErrorBody) {
    super(body.message || `Request failed with status ${status}`);
    this.name = 'ApiError';
    this.status = status;
    this.code = body.code;
    this.details = body.details;
    this.requestId = body.requestId;
  }

  get isUnauthenticated(): boolean {
    return this.status === 401;
  }

  get isRateLimited(): boolean {
    return this.status === 429;
  }
}

function resolveBaseUrl(explicit?: string): string {
  const raw = explicit ?? process.env.NEXT_PUBLIC_API_URL ?? DEFAULT_API_BASE_URL;
  return raw.trim().replace(/\/+$/, '') || DEFAULT_API_BASE_URL;
}

function normalizePath(path: string): string {
  return path.startsWith('/') ? path : `/${path}`;
}

function buildQuery(query: RequestOptions['query']): string {
  if (!query) return '';
  const params = new URLSearchParams();
  for (const [key, value] of Object.entries(query)) {
    if (Array.isArray(value)) {
      for (const item of value) {
        if (item !== undefined && item !== null && item !== '') {
          params.append(key, String(item));
        }
      }
    } else if (value !== undefined && value !== null && value !== '') {
      params.append(key, String(value));
    }
  }
  const serialized = params.toString();
  return serialized ? `?${serialized}` : '';
}

/**
 * Fetch wrapper for the Pizzaiolo API.
 *
 * The browser never stores refresh tokens: `credentials: 'include'` sends the
 * HttpOnly `refresh_token` cookie set by `/api/v1/auth/login` (and rotated by
 * `/api/v1/auth/refresh`). Access tokens live in memory only and are attached
 * as `Authorization: Bearer <token>`.
 */
export class ApiClient {
  readonly baseUrl: string;
  private readonly fetchImpl: FetchLike;
  private readonly onAccessTokenChange?: (token: string | null) => void;
  private accessToken: string | null = null;
  private refreshPromise: Promise<AuthSession | null> | null = null;

  constructor(options: ApiClientOptions = {}) {
    this.baseUrl = resolveBaseUrl(options.baseUrl);
    this.fetchImpl = options.fetchImpl ?? ((input, init) => globalThis.fetch(input, init));
    this.onAccessTokenChange = options.onAccessTokenChange;
  }

  getAccessToken(): string | null {
    return this.accessToken;
  }

  setAccessToken(token: string | null): void {
    const next = token?.trim() || null;
    if (next === this.accessToken) return;
    this.accessToken = next;
    this.onAccessTokenChange?.(next);
  }

  /**
   * Calls `POST /api/v1/auth/refresh` (cookie or native `refreshToken` body),
   * stores the rotated access token, and returns the new session. Concurrent
   * callers share one in-flight refresh. Returns `null` when the refresh fails.
   */
  refreshSession(): Promise<AuthSession | null> {
    if (!this.refreshPromise) {
      this.refreshPromise = (async () => {
        try {
          const response = await this.fetchRaw(REFRESH_PATH, { method: 'POST', body: {}, auth: false });
          if (!response.ok) {
            this.setAccessToken(null);
            return null;
          }
          const payload = await this.parse<AuthResponse>(response);
          this.setAccessToken(payload.data.accessToken);
          return payload.data;
        } catch {
          this.setAccessToken(null);
          return null;
        } finally {
          this.refreshPromise = null;
        }
      })();
    }
    return this.refreshPromise;
  }

  /**
   * Sends a request and returns the parsed JSON body as `T` (use this for
   * envelopes with `meta`). On a 401 from a protected endpoint it attempts a
   * single cookie-based refresh and retries the request once.
   */
  request<T>(path: string, options: RequestOptions = {}): Promise<T> {
    return this.execute<T>(path, options, false);
  }

  /** Sends a request and unwraps the standard `{ data: ... }` envelope. */
  async requestData<T>(path: string, options: RequestOptions = {}): Promise<T> {
    const envelope = await this.execute<ApiEnvelope<T>>(path, options, false);
    return envelope.data;
  }

  private async execute<T>(path: string, options: RequestOptions, retried: boolean): Promise<T> {
    const response = await this.fetchRaw(path, options);
    const pathname = normalizePath(path).split('?')[0];
    if (
      response.status === 401 &&
      options.auth !== false &&
      !retried &&
      !CREDENTIAL_ONLY_PATHS.has(pathname)
    ) {
      const session = await this.refreshSession();
      if (session) {
        return this.execute<T>(path, options, true);
      }
    }
    return this.parse<T>(response);
  }

  private async fetchRaw(path: string, options: RequestOptions): Promise<Response> {
    const normalized = normalizePath(path);
    const url = `${this.baseUrl}${normalized}${buildQuery(options.query)}`;
    const headers = new Headers(options.headers);
    if (!headers.has('Accept')) {
      headers.set('Accept', 'application/json');
    }
    if (options.body !== undefined && !headers.has('Content-Type')) {
      headers.set('Content-Type', 'application/json');
    }
    if (options.auth !== false && this.accessToken && !headers.has('Authorization')) {
      headers.set('Authorization', `Bearer ${this.accessToken}`);
    }
    if (options.idempotencyKey) {
      headers.set('Idempotency-Key', options.idempotencyKey);
    }

    const init: RequestInit = {
      method: options.method ?? 'GET',
      headers,
      credentials: 'include',
      signal: options.signal,
    };
    if (options.body !== undefined) {
      init.body = JSON.stringify(options.body);
    }
    return this.fetchImpl(url, init);
  }

  private async parse<T>(response: Response): Promise<T> {
    if (response.status === 204) {
      return undefined as T;
    }
    const text = await response.text();
    let payload: unknown = undefined;
    if (text) {
      try {
        payload = JSON.parse(text) as unknown;
      } catch {
        payload = text;
      }
    }
    if (!response.ok) {
      if (payload && typeof payload === 'object' && 'error' in payload) {
        const envelope = payload as Partial<ApiErrorEnvelope>;
        if (envelope.error && typeof envelope.error.message === 'string') {
          throw new ApiError(response.status, envelope.error);
        }
      }
      throw new ApiError(response.status, {
        code: 'HTTP_ERROR',
        message:
          typeof payload === 'string' && payload
            ? payload.slice(0, 300)
            : `Request failed with status ${response.status}`,
      });
    }
    return payload as T;
  }
}

/** Shared client used by the storefront once pages are wired (see frontend-wiring.md). */
export const api = new ApiClient();

export function createApiClient(options: ApiClientOptions = {}): ApiClient {
  return new ApiClient(options);
}
