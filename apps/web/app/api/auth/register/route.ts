import { NextRequest, NextResponse } from 'next/server';

import { backendUrl, setAuthCookie, setRefreshCookie, setEditionCookie } from '@/lib/server/backend';

export async function POST(request: NextRequest) {
  try {
    const body = await request.json();
    const response = await fetch(backendUrl('/auth/register'), {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(body),
    });
    const data = await response.json();

    // Registration returns a session; log the user straight in.
    if (response.ok && data.data?.access_token) {
      const res = NextResponse.json(data, { status: response.status });
      setAuthCookie(res, data.data.access_token);
      if (data.data.refresh_token) {
        setRefreshCookie(res, data.data.refresh_token);
      }
      if (data.data.account_type) {
        setEditionCookie(res, data.data.account_type);
      }
      return res;
    }
    return NextResponse.json(data, { status: response.status });
  } catch {
    return NextResponse.json(
      { success: false, error: { code: 'PROXY_ERROR', message: 'Registration service unavailable' } },
      { status: 502 }
    );
  }
}
