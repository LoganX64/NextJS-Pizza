const FALLBACK_SITE_URL = 'https://nextjs-pizza-sage.vercel.app';

export const SITE_NAME = 'Pizzaiolo';
export const SITE_TITLE = 'Pizzaiolo - Crafted with Passion, Baked with Tradition.';
export const SITE_DESCRIPTION =
  'Italian heritage meets modern pizzeria. Wood-fired pizzas crafted with passion and delivered fresh in 45 minutes.';

/** Resolves the canonical site origin from Vercel/public environment variables. */
export function getSiteUrl(): string {
  if (process.env.NEXT_PUBLIC_SITE_URL) {
    return process.env.NEXT_PUBLIC_SITE_URL.replace(/\/+$/, '');
  }
  if (process.env.VERCEL_PROJECT_PRODUCTION_URL) {
    return `https://${process.env.VERCEL_PROJECT_PRODUCTION_URL}`;
  }
  if (process.env.VERCEL_URL) {
    return `https://${process.env.VERCEL_URL}`;
  }
  return FALLBACK_SITE_URL;
}
