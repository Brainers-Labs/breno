import { NextRequest, NextResponse } from 'next/server';

import { backendUrl, authHeaders } from '@/lib/server/backend';

// GET /api/usage/users — per-member usage breakdown for the enterprise
// usage dashboard's "users" view.
export async function GET(request: NextRequest) {
  try {
    const days = new URL(request.url).searchParams.get('days') || '30';
    const response = await fetch(backendUrl(`/usage/users?days=${encodeURIComponent(days)}`), {
      headers: authHeaders(request),
    });
    const data = await response.json();
    return NextResponse.json(data, { status: response.status });
  } catch {
    return NextResponse.json(
      { success: false, error: { code: 'PROXY_ERROR', message: 'Failed to fetch per-user usage' } },
      { status: 502 }
    );
  }
}
