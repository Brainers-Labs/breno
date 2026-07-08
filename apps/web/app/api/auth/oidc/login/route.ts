import { NextRequest, NextResponse } from 'next/server';

import { backendUrl, setAuthCookie, setRefreshCookie } from '@/lib/server/backend';

// Exchanges an IdP-issued ID token for a BrainersOS session — same cookie
// handling as password login.
export async function POST(request: NextRequest) {
  try {
    const body = await request.json();
    const response = await fetch(backendUrl('/auth/oidc/login'), {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(body),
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
      { success: false, error: { code: 'PROXY_ERROR', message: 'SSO login failed' } },
      { status: 502 }
    );
  }
}
