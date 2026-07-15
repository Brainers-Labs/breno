import { NextRequest, NextResponse } from 'next/server';

import { backendUrl, authHeaders } from '@/lib/server/backend';

export async function GET(request: NextRequest) {
  try {
    const res = await fetch(backendUrl('/providers'), { headers: authHeaders(request) });
    return NextResponse.json(await res.json(), { status: res.status });
  } catch {
    return NextResponse.json({ success: false, error: { code: 'PROXY_ERROR', message: 'Failed to fetch providers' } }, { status: 502 });
  }
}

async function upsert(request: NextRequest, method: 'POST' | 'PATCH') {
  try {
    const body = await request.text();
    const res = await fetch(backendUrl('/providers'), { method, headers: authHeaders(request), body });
    return NextResponse.json(await res.json(), { status: res.status });
  } catch {
    return NextResponse.json({ success: false, error: { code: 'PROXY_ERROR', message: 'Failed to save provider' } }, { status: 502 });
  }
}

export const POST = (r: NextRequest) => upsert(r, 'POST');
export const PATCH = (r: NextRequest) => upsert(r, 'PATCH');
