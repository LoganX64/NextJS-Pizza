/**
 * API configuration loaded from Next.js env files (`.env.local`, `.env`).
 * Copy `client-ui/.env.example` to `client-ui/.env.local` and set the values.
 */

const DEFAULT_API_PREFIX = '/api/v1';

function normalizeBaseUrl(raw: string): string {
  return raw.trim().replace(/\/+$/, '');
}

function normalizePrefix(raw: string): string {
  const trimmed = raw.trim().replace(/\/+$/, '');
  if (!trimmed) return '';
  return trimmed.startsWith('/') ? trimmed : `/${trimmed}`;
}

/** API origin from `NEXT_PUBLIC_API_URL` (no trailing slash). */
export function getEnvApiBaseUrl(): string {
  const raw = process.env.NEXT_PUBLIC_API_URL;
  if (!raw || !raw.trim()) {
    throw new Error(
      'NEXT_PUBLIC_API_URL is not set. Copy client-ui/.env.example to client-ui/.env.local and configure the API base URL.',
    );
  }
  return normalizeBaseUrl(raw);
}

/** API path prefix from `NEXT_PUBLIC_API_PREFIX` (defaults to `/api/v1`). */
export function getApiPrefix(): string {
  const raw = process.env.NEXT_PUBLIC_API_PREFIX;
  return normalizePrefix(raw && raw.trim() ? raw : DEFAULT_API_PREFIX);
}

/** Builds an endpoint path from the configured prefix, e.g. `apiPath('/cart/items')`. */
export function apiPath(path: string): string {
  const suffix = path.startsWith('/') ? path : `/${path}`;
  return `${getApiPrefix()}${suffix}`;
}
