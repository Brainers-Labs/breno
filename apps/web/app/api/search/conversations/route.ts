import { NextRequest, NextResponse } from 'next/server';

import { backendUrl, authHeaders } from '@/lib/server/backend';

// GET /api/search/conversations — the caller's own chat threads, most
// recently active first, for the chat-history sidebar.
export async function GET(request: NextRequest) {
  try {
    const qs = request.nextUrl.searchParams.toString();
    const response = await fetch(backendUrl(`/search/conversations${qs ? `?${qs}` : ''}`), {
      method: 'GET',
      headers: authHeaders(request),
    });
    const data = await response.json();
    return NextResponse.json(data, { status: response.status });
  } catch {
    return NextResponse.json(
      { success: false, error: { code: 'PROXY_ERROR', message: 'Failed to list conversations' } },
      { status: 502 }
    );
  }
}
