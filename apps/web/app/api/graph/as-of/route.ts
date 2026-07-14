import { NextRequest, NextResponse } from 'next/server';

import { API_ORIGIN as API_BASE, authHeaders } from '@/lib/server/backend';

export async function GET(req: NextRequest) {
  try {
    const t = req.nextUrl.searchParams.get('t');
    const qs = t ? `?t=${encodeURIComponent(t)}` : '';
    const res = await fetch(`${API_BASE}/api/v1/graph/relationships/as-of${qs}`, {
      headers: authHeaders(req),
    });
    return NextResponse.json(await res.json(), { status: res.status });
  } catch {
    return NextResponse.json(
      { success: false, error: { code: 'PROXY_ERROR', message: 'Failed to fetch temporal graph state' } },
      { status: 502 }
    );
  }
}
