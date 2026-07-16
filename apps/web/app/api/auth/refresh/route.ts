import { NextRequest, NextResponse } from 'next/server';

import {
  backendUrl,
  setAuthCookie,
  setRefreshCookie,
  clearAuthCookie,
  clearRefreshCookie,
  refreshTokenFromRequest,
  setEditionCookie,
} from '@/lib/server/backend';

// Silent session refresh (P3.5). The access token hard-expires at 15 minutes;
// auth-context calls this on a timer so working sessions never log out
// mid-task. The refresh token lives in its own httpOnly cookie scoped to
// /api/auth and is rotated on every use.
export async function POST(request: NextRequest) {
  const refreshToken = refreshTokenFromRequest(request);
  if (!refreshToken) {
    return NextResponse.json(
      { success: false, error: { code: 'NO_REFRESH_TOKEN', message: 'No refresh token' } },
      { status: 401 }
    );
  }

  try {
    const response = await fetch(backendUrl('/auth/refresh'), {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ refresh_token: refreshToken }),
    });
    const data = await response.json();

    if (response.ok && data.data?.access_token) {
      const res = NextResponse.json({ success: true, data: { refreshed: true } }, { status: 200 });
      setAuthCookie(res, data.data.access_token);
      if (data.data.refresh_token) {
        setRefreshCookie(res, data.data.refresh_token);
      }
      if (data.data.account_type) {
        setEditionCookie(res, data.data.account_type);
      }
      return res;
    }

    // Refresh rejected (revoked/expired session): drop both cookies so the
    // client falls back to the login screen instead of looping.
    const res = NextResponse.json(data, { status: response.status });
    clearAuthCookie(res);
    clearRefreshCookie(res);
    return res;
  } catch {
    return NextResponse.json(
      { success: false, error: { code: 'PROXY_ERROR', message: 'Refresh service unavailable' } },
      { status: 502 }
    );
  }
}
