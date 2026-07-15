import { NextRequest, NextResponse } from 'next/server';

import { backendUrl, authHeaders } from '@/lib/server/backend';

// Live provider connection test. Accepts { provider_name } to test a stored key
// or { api_key, endpoint } to test a candidate before saving.
export async function POST(request: NextRequest) {
  try {
    const body = await request.text();
    const res = await fetch(backendUrl('/providers/test'), {
      method: 'POST',
      headers: authHeaders(request),
      body,
    });
    return NextResponse.json(await res.json(), { status: res.status });
  } catch {
    return NextResponse.json({ success: false, error: { code: 'PROXY_ERROR', message: 'Failed to test provider' } }, { status: 502 });
  }
}
