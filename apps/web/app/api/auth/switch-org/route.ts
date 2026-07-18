import { NextRequest, NextResponse } from 'next/server';

import {
  backendUrl,
  authHeaders,
  setAuthCookie,
  setRefreshCookie,
  setEditionCookie,
} from '@/lib/server/backend';

// POST /api/auth/switch-org — switch the session to another org the user belongs
// to. The backend re-verifies membership and mints a new session; we swap the
// httpOnly token and the sirmx_edition cookie so both the API credential and the
// middleware's edition routing follow the new org.
export async function POST(request: NextRequest) {
  try {
    const body = await request.json();
    const response = await fetch(backendUrl('/auth/switch-org'), {
      method: 'POST',
      headers: authHeaders(request),
      body: JSON.stringify(body),
    });
    const data = await response.json();
    if (response.ok && data.data) {
      const res = NextResponse.json(data, { status: 200 });
      setAuthCookie(res, data.data.access_token);
      if (data.data.refresh_token) setRefreshCookie(res, data.data.refresh_token);
      if (data.data.account_type) setEditionCookie(res, data.data.account_type);
      return res;
    }
    return NextResponse.json(data, { status: response.status });
  } catch {
    return NextResponse.json(
      { success: false, error: { code: 'PROXY_ERROR', message: 'Failed to switch organization' } },
      { status: 502 }
    );
  }
}
