import { NextRequest, NextResponse } from 'next/server';

import { backendUrl, authHeaders, clearAuthCookie, clearRefreshCookie, clearEditionCookie } from '@/lib/server/backend';

export async function POST(request: NextRequest) {
  try {
    await fetch(backendUrl('/auth/logout'), {
      method: 'POST',
      headers: authHeaders(request),
    });
  } catch {
    // non-fatal — clear local session regardless
  }

  const res = NextResponse.json({ success: true, data: { message: 'Logged out' } });
  clearAuthCookie(res);
  clearRefreshCookie(res);
  clearEditionCookie(res);
  return res;
}
