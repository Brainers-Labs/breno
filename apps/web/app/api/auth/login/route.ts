import { NextRequest, NextResponse } from 'next/server';

import { backendUrl, setAuthCookie, setRefreshCookie, setEditionCookie } from '@/lib/server/backend';

export async function POST(request: NextRequest) {
  try {
    const body = await request.json();
    const response = await fetch(backendUrl('/auth/login'), {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(body),
    });
    const data = await response.json();

    if (response.ok && data.data) {
      const res = NextResponse.json(data, { status: 200 });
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
      { success: false, error: { code: 'PROXY_ERROR', message: 'Failed to authenticate login context' } },
      { status: 502 }
    );
  }
}
