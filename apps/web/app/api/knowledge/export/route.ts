import { NextRequest, NextResponse } from 'next/server';

import { backendUrl, authHeaders } from '@/lib/server/backend';

// POST /api/knowledge/export — return a portable bundle of the caller's org.
export async function POST(request: NextRequest) {
  try {
    const body = await request.json().catch(() => ({}));
    const response = await fetch(backendUrl('/knowledge/export'), {
      method: 'POST',
      headers: authHeaders(request),
      body: JSON.stringify(body ?? {}),
    });
    const data = await response.json();
    return NextResponse.json(data, { status: response.status });
  } catch {
    return NextResponse.json(
      { success: false, error: { code: 'PROXY_ERROR', message: 'Failed to export knowledge' } },
      { status: 502 }
    );
  }
}
