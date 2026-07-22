import { NextRequest, NextResponse } from 'next/server';

import { backendUrl, authHeaders } from '@/lib/server/backend';

// POST /api/notifications/read-all — mark all of the caller's notifications
// read (the topbar bell's "mark all read" action).
export async function POST(request: NextRequest) {
  try {
    const response = await fetch(backendUrl('/notifications/read-all'), {
      method: 'POST',
      headers: authHeaders(request),
    });
    const data = await response.json();
    return NextResponse.json(data, { status: response.status });
  } catch {
    return NextResponse.json(
      { success: false, error: { code: 'PROXY_ERROR', message: 'Failed to mark all notifications read' } },
      { status: 502 }
    );
  }
}
