import { NextRequest, NextResponse } from 'next/server';

import { backendUrl, authHeaders } from '@/lib/server/backend';

// OAuth consent for remote MCP clients (Claude.ai, ChatGPT…). The consent page
// talks to the Go authorization server only through here, with the httpOnly
// session cookie — the browser never holds a bearer token.

const noStore = { 'Cache-Control': 'no-store' };

// GET /api/oauth/consent?request=… — the pending request plus a fresh,
// server-generated nonce bound to it and to this user.
export async function GET(request: NextRequest) {
  const handle = request.nextUrl.searchParams.get('request') || '';
  try {
    const response = await fetch(backendUrl(`/oauth/consent?request=${encodeURIComponent(handle)}`), {
      method: 'GET',
      headers: authHeaders(request),
      cache: 'no-store',
    });
    const data = await response.json();
    return NextResponse.json(data, { status: response.status, headers: noStore });
  } catch {
    return NextResponse.json(
      { success: false, error: { code: 'PROXY_ERROR', message: 'Failed to load the authorization request' } },
      { status: 502, headers: noStore },
    );
  }
}

// sameOrigin is the CSRF gate for the decision: the POST must come from this
// app's own pages (Origin, or Sec-Fetch-Site when Origin is absent). The
// backend additionally requires the nonce it issued for this request.
function sameOrigin(request: NextRequest): boolean {
  const origin = request.headers.get('origin');
  if (origin) return origin === request.nextUrl.origin;
  return request.headers.get('sec-fetch-site') === 'same-origin';
}

// POST /api/oauth/consent — { request, approve, nonce, org_id, scopes }.
export async function POST(request: NextRequest) {
  if (!sameOrigin(request)) {
    return NextResponse.json(
      { success: false, error: { code: 'FORBIDDEN', message: 'Cross-site request refused' } },
      { status: 403, headers: noStore },
    );
  }
  try {
    const body = await request.json();
    const response = await fetch(backendUrl('/oauth/consent'), {
      method: 'POST',
      headers: authHeaders(request),
      body: JSON.stringify({
        request: String(body?.request ?? ''),
        approve: body?.approve === true,
        nonce: String(body?.nonce ?? ''),
        org_id: String(body?.org_id ?? ''),
        scopes: Array.isArray(body?.scopes) ? body.scopes.map(String) : [],
      }),
    });
    const data = await response.json();
    return NextResponse.json(data, { status: response.status, headers: noStore });
  } catch {
    return NextResponse.json(
      { success: false, error: { code: 'PROXY_ERROR', message: 'Failed to record your decision' } },
      { status: 502, headers: noStore },
    );
  }
}
