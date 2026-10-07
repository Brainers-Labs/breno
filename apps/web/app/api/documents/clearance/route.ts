import { NextRequest, NextResponse } from 'next/server';
import { backendUrl, authHeaders } from '@/lib/server/backend';

// GET /api/documents/clearance — the sensitivity labels the caller may set.
export async function GET(request: NextRequest) {
  try {
    const res = await fetch(backendUrl('/documents/clearance'), { headers: authHeaders(request) });
    const data = await res.json();
    return NextResponse.json(data, { status: res.status });
  } catch {
    return NextResponse.json(
      { success: false, error: { code: 'PROXY_ERROR', message: 'Failed to reach API' } },
      { status: 502 }
    );
  }
}
