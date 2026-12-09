import { NextResponse } from 'next/server';

/**
 * Chrome DevTools requests this well-known URL on every page load to discover
 * workspace folders. Responding with an empty JSON object acknowledges the
 * request instead of logging a 404 in the dev server.
 */
export function GET() {
    return NextResponse.json({});
}
