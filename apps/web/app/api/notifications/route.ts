import { NextRequest, NextResponse } from 'next/server';

import { backendUrl, authHeaders } from '@/lib/server/backend';

// GET /api/notifications — the caller's notifications (most recent first)
// plus unread count. Available to every account type. The topbar bell calls
// this with no params (backend defaults to 50); the /notifications history
// page passes ?limit=100 for the fuller list.
export async function GET(request: NextRequest) {
  try {
    const qs = request.nextUrl.searchParams.toString();
    const response = await fetch(backendUrl(`/notifications${qs ? `?${qs}` : ''}`), {
      method: 'GET',
      headers: authHeaders(request),
    });
    const data = await response.json();
    return NextResponse.json(data, { status: response.status });
  } catch {
    return NextResponse.json(
      { success: false, error: { code: 'PROXY_ERROR', message: 'Failed to fetch notifications' } },
      { status: 502 }
    );
  }
}
