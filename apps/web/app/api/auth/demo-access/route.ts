import { NextRequest, NextResponse } from 'next/server';

import { API_ORIGIN as API_BASE, setAuthCookie, setRefreshCookie } from '@/lib/server/backend';

// Public — the link's token is the credential. Trades it for the same session
// a password login produces (httpOnly cookies), for a read-only demo member.
export async function POST(request: NextRequest) {
  try {
    const body = await request.json();
    const headers: Record<string, string> = { 'Content-Type': 'application/json' };
    // The API records who used the link; pass the visitor's address and
    // browser through rather than this server's.
    const ip = request.headers.get('x-forwarded-for');
    if (ip) headers['X-Forwarded-For'] = ip;
    const ua = request.headers.get('user-agent');
    if (ua) headers['User-Agent'] = ua;

    const response = await fetch(`${API_BASE}/api/v1/auth/demo-access`, {
      method: 'POST',
      headers,
      body: JSON.stringify({ token: body?.token }),
    });
    const data = await response.json();
    if (response.ok && data.data?.access_token) {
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
      { success: false, error: { code: 'PROXY_ERROR', message: 'The demo is unavailable right now' } },
      { status: 502 }
    );
  }
}
