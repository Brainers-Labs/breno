import { NextRequest, NextResponse } from 'next/server';

import { backendUrl, authHeaders } from '@/lib/server/backend';

// Proxies the organizational graph health score (knowledge density, doc
// coverage, freshness, decision confidence, compliance rate + overall). The
// backend metric is org-scoped and computed from real sources, so the
// dashboard can surface it honestly.
export async function GET(request: NextRequest) {
  try {
    const response = await fetch(backendUrl('/graph/health'), {
      headers: authHeaders(request),
    });
    const data = await response.json();
    return NextResponse.json(data, { status: response.status });
  } catch {
    return NextResponse.json(
      { success: false, error: { code: 'PROXY_ERROR', message: 'Failed to fetch graph health' } },
      { status: 502 }
    );
  }
}
