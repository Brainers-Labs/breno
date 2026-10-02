import { NextRequest, NextResponse } from 'next/server';

import { backendUrl, setAuthCookie, setRefreshCookie } from '@/lib/server/backend';

export async function POST(request: NextRequest) {
  try {
    const body = await request.json();
    const response = await fetch(backendUrl('/auth/login'), {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(body),
    });
    const data = await response.json();

    // Two-factor accounts get a challenge, not a session: no cookies yet.
    if (response.ok && data.data?.mfa_required) {
      return NextResponse.json(
        { success: true, data: { mfa_required: true, mfa_token: data.data.mfa_token } },
        { status: 200 }
      );
    }
    if (response.ok && data.data) {
      const res = NextResponse.json(data, { status: 200 });
      setAuthCookie(res, data.data.access_token);
      if (data.data.refresh_token) {
        setRefreshCookie(res, data.data.refresh_token);
      }
      return res;
    }
    return NextResponse.json(data, { status: response.status });
  } catch {
    return NextResponse.json(
      { success: false, error: { code: 'PROXY_ERROR', message: 'Failed to authenticate login context' } },
      { status: 502 }
    );
  }
}
