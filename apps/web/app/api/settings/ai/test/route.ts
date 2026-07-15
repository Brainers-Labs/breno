import { NextRequest, NextResponse } from 'next/server';

import { backendUrl, authHeaders } from '@/lib/server/backend';

export async function POST(request: NextRequest) {
  try {
    const body = await request.text();
    const res = await fetch(backendUrl('/settings/ai/test'), {
      method: 'POST',
      headers: authHeaders(request),
      body,
    });
    return NextResponse.json(await res.json(), { status: res.status });
  } catch {
    return NextResponse.json(
      { success: false, error: { code: 'PROXY_ERROR', message: 'Failed to test AI connection' } },
      { status: 502 }
    );
  }
}
