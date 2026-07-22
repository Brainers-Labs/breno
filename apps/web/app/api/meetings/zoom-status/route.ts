import { NextRequest, NextResponse } from 'next/server';

import { backendUrl, authHeaders } from '@/lib/server/backend';

// GET /api/meetings/zoom-status — whether Zoom Cloud Recording sync is live
// for this deployment, and whether recordings route to the caller's own org.
export async function GET(request: NextRequest) {
  try {
    const response = await fetch(backendUrl('/meetings/zoom-status'), {
      method: 'GET',
      headers: authHeaders(request),
    });
    const data = await response.json();
    return NextResponse.json(data, { status: response.status });
  } catch {
    return NextResponse.json(
      { success: false, error: { code: 'PROXY_ERROR', message: 'Failed to check Zoom status' } },
      { status: 502 }
    );
  }
}
