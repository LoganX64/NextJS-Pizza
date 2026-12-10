const FALLBACK_SITE_URL =
  'https://nextjs-pizza-loganxtream-gmailcoms-projects.vercel.app';

export const SITE_NAME = 'Pizza';
export const SITE_TITLE = 'Pizza - Fresh Pizza in 45 Minutes';
export const SITE_DESCRIPTION =
  'Hot, fresh wood-fired pizza delivered in 45 minutes. Customize your pizza, choose toppings, and order online.';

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
