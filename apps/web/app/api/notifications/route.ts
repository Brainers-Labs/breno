import { NextRequest, NextResponse } from 'next/server';

import { backendUrl, authHeaders } from '@/lib/server/backend';

// GET /api/notifications — the caller's notifications (most recent first)
// plus unread count, for the topbar bell. Available to every account type.
export async function GET(request: NextRequest) {
  try {
    const response = await fetch(backendUrl('/notifications'), {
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
