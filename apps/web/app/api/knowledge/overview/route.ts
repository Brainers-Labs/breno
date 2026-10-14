import { NextRequest, NextResponse } from 'next/server';

import { backendUrl, authHeaders } from '@/lib/server/backend';

// GET /api/knowledge/overview — the Home figures. Computed by the API under
// the shared read rule; this route only forwards them.
export async function GET(request: NextRequest) {
  try {
    const response = await fetch(backendUrl('/knowledge/overview'), {
      headers: authHeaders(request),
      cache: 'no-store',
    });
    const data = await response.json().catch(() => ({}));
    return NextResponse.json(data, { status: response.status });
  } catch {
    return NextResponse.json(
      { success: false, error: { code: 'PROXY_ERROR', message: 'Failed to load the overview' } },
      { status: 502 },
    );
  }
}
