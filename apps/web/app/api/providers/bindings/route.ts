import { NextRequest, NextResponse } from 'next/server';

import { backendUrl, authHeaders } from '@/lib/server/backend';

export async function GET(request: NextRequest) {
  try {
    const res = await fetch(backendUrl('/providers/bindings'), { headers: authHeaders(request) });
    return NextResponse.json(await res.json(), { status: res.status });
  } catch {
    return NextResponse.json({ success: false, error: { code: 'PROXY_ERROR', message: 'Failed to fetch bindings' } }, { status: 502 });
  }
}

export async function PUT(request: NextRequest) {
  try {
    const body = await request.text();
    const res = await fetch(backendUrl('/providers/bindings'), {
      method: 'PUT',
      headers: authHeaders(request),
      body,
    });
    return NextResponse.json(await res.json(), { status: res.status });
  } catch {
    return NextResponse.json({ success: false, error: { code: 'PROXY_ERROR', message: 'Failed to save binding' } }, { status: 502 });
  }
}
