import { NextRequest, NextResponse } from 'next/server';

import {
  backendUrl,
  authHeaders,
  setAuthCookie,
  setRefreshCookie,
  setEditionCookie,
} from '@/lib/server/backend';

// GET /api/organizations — the orgs the caller belongs to (switcher data).
export async function GET(request: NextRequest) {
  try {
    const response = await fetch(backendUrl('/organizations/'), {
      method: 'GET',
      headers: authHeaders(request),
    });
    const data = await response.json();
    return NextResponse.json(data, { status: response.status });
  } catch {
    return NextResponse.json(
      { success: false, error: { code: 'PROXY_ERROR', message: 'Failed to list organizations' } },
      { status: 502 }
    );
  }
}

// POST /api/organizations — create a new org and switch into it. The backend
// returns a fresh session for the new org, so we re-set the session + edition
// cookies just like login: the middleware home route (/library vs /dashboard)
// must follow the org the caller just landed in.
export async function POST(request: NextRequest) {
  try {
    const body = await request.json();
    const response = await fetch(backendUrl('/organizations/'), {
      method: 'POST',
      headers: authHeaders(request),
      body: JSON.stringify(body),
    });
    const data = await response.json();
    if (response.ok && data.data) {
      const res = NextResponse.json(data, { status: response.status });
      setAuthCookie(res, data.data.access_token);
      if (data.data.refresh_token) setRefreshCookie(res, data.data.refresh_token);
      if (data.data.account_type) setEditionCookie(res, data.data.account_type);
      return res;
    }
    return NextResponse.json(data, { status: response.status });
  } catch {
    return NextResponse.json(
      { success: false, error: { code: 'PROXY_ERROR', message: 'Failed to create organization' } },
      { status: 502 }
    );
  }
}
