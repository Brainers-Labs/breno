import { NextRequest, NextResponse } from 'next/server';

import { backendUrl, authHeaders } from '@/lib/server/backend';

// GET /api/audit/export — proxies the CSV download. Unlike the other BFF
// routes this can't parse the backend response as JSON and re-wrap it: the
// backend streams real CSV bytes with a Content-Disposition header, so this
// passes the body and those two headers straight through instead.
export async function GET(request: NextRequest) {
  try {
    const { search } = new URL(request.url);
    const response = await fetch(backendUrl(`/audit/export${search}`), {
      method: 'GET',
      headers: authHeaders(request),
    });

    if (!response.ok) {
      const data = await response.json().catch(() => null);
      return NextResponse.json(
        data ?? { success: false, error: { code: 'EXPORT_FAILED', message: 'Failed to export audit logs' } },
        { status: response.status }
      );
    }

    const body = await response.arrayBuffer();
    return new NextResponse(body, {
      status: 200,
      headers: {
        'Content-Type': response.headers.get('Content-Type') || 'text/csv',
        'Content-Disposition': response.headers.get('Content-Disposition') || 'attachment; filename="audit-export.csv"',
      },
    });
  } catch {
    return NextResponse.json(
      { success: false, error: { code: 'PROXY_ERROR', message: 'Failed to export audit logs' } },
      { status: 502 }
    );
  }
}
