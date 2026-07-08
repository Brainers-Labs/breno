import { NextRequest, NextResponse } from 'next/server';

import { backendUrl, authHeaders } from '@/lib/server/backend';

export async function GET(request: NextRequest) {
  try {
    const { searchParams } = new URL(request.url);
    const id = searchParams.get('id') || '';
    const depth = searchParams.get('depth') || '2';
    if (!id) {
      return NextResponse.json(
        { success: false, error: { code: 'INVALID_REQUEST', message: 'id is required' } },
        { status: 400 }
      );
    }
    const response = await fetch(
      backendUrl(`/graph/subgraph?id=${encodeURIComponent(id)}&depth=${encodeURIComponent(depth)}`),
      { headers: authHeaders(request) }
    );
    const data = await response.json();
    return NextResponse.json(data, { status: response.status });
  } catch {
    return NextResponse.json(
      { success: false, error: { code: 'PROXY_ERROR', message: 'Failed to fetch subgraph' } },
      { status: 502 }
    );
  }
}
