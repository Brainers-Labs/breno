import { NextRequest, NextResponse } from 'next/server';

import { backendUrl, authHeaders } from '@/lib/server/backend';

// GET /api/oauth/grants — apps the caller has authorized over OAuth.
export async function GET(request: NextRequest) {
  try {
    const response = await fetch(backendUrl('/oauth/grants'), {
      method: 'GET',
      headers: authHeaders(request),
      cache: 'no-store',
    });
    const data = await response.json();
    return NextResponse.json(data, { status: response.status });
  } catch {
    return NextResponse.json(
      { success: false, error: { code: 'PROXY_ERROR', message: 'Failed to list authorized apps' } },
      { status: 502 },
    );
  }
}
