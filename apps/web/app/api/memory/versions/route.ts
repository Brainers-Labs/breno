import { NextRequest, NextResponse } from 'next/server';

import { backendUrl, authHeaders } from '@/lib/server/backend';

// Every version of one remembered fact (oldest first, with validity windows).
export async function GET(request: NextRequest) {
  const { searchParams } = new URL(request.url);
  const qs = new URLSearchParams();
  const key = searchParams.get('key');
  const layer = searchParams.get('layer');
  if (key) qs.set('key', key);
  if (layer) qs.set('layer', layer);
  try {
    const response = await fetch(backendUrl(`/intelligence/memory/versions?${qs.toString()}`), {
      method: 'GET',
      headers: authHeaders(request),
    });
    const data = await response.json();
    return NextResponse.json(data, { status: response.status });
  } catch {
    return NextResponse.json(
      { success: false, error: { code: 'PROXY_ERROR', message: 'Failed to fetch memory history' } },
      { status: 502 }
    );
  }
}
