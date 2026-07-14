import { NextRequest, NextResponse } from 'next/server';

import { backendUrl, authHeaders } from '@/lib/server/backend';

// Proxies the org's recent health scores (oldest-first) for the dashboard's
// knowledge-health trend chart.
export async function GET(request: NextRequest) {
  try {
    const { searchParams } = new URL(request.url);
    const limit = searchParams.get('limit') || '30';
    const response = await fetch(backendUrl(`/graph/health/history?limit=${encodeURIComponent(limit)}`), {
      headers: authHeaders(request),
    });
    const data = await response.json();
    return NextResponse.json(data, { status: response.status });
  } catch {
    return NextResponse.json(
      { success: false, error: { code: 'PROXY_ERROR', message: 'Failed to fetch health history' } },
      { status: 502 }
    );
  }
}
