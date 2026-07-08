import { NextRequest, NextResponse } from 'next/server';

import { backendUrl, authHeaders } from '@/lib/server/backend';

export async function GET(
  request: NextRequest,
  props: { params: Promise<{ id: string }> }
) {
  try {
    const { id } = await props.params;
    const type = new URL(request.url).searchParams.get('type') || 'chunk';
    const response = await fetch(backendUrl(`/trust/entity/${id}?type=${encodeURIComponent(type)}`), {
      headers: authHeaders(request),
    });
    const data = await response.json();
    return NextResponse.json(data, { status: response.status });
  } catch {
    return NextResponse.json(
      { success: false, error: { code: 'PROXY_ERROR', message: 'Failed to fetch entity trust score' } },
      { status: 502 }
    );
  }
}
