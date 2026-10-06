import { NextRequest, NextResponse } from 'next/server';

import { backendUrl, authHeaders } from '@/lib/server/backend';

// GET /api/compliance/audit-export?days=90 — the workspace's audit trail for
// the window as JSON (admin-gated on the Go side: users:write).
export async function GET(request: NextRequest) {
  try {
    const days = request.nextUrl.searchParams.get('days');
    const qs = days ? `?days=${encodeURIComponent(days)}` : '';
    const response = await fetch(backendUrl(`/compliance/audit-export${qs}`), {
      method: 'GET',
      headers: authHeaders(request),
      cache: 'no-store',
    });
    const data = await response.json();
    return NextResponse.json(data, { status: response.status });
  } catch {
    return NextResponse.json(
      { success: false, error: { code: 'PROXY_ERROR', message: 'Failed to export the audit trail' } },
      { status: 502 }
    );
  }
}
