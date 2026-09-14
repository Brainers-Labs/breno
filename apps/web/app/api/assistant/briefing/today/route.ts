import { NextRequest, NextResponse } from 'next/server';
import { backendUrl, authHeaders } from '@/lib/server/backend';

export async function GET(request: NextRequest) {
  try {
    const { searchParams } = new URL(request.url);
    const date = searchParams.get('date') || '';
    const force = searchParams.get('force') || '';
    const query = new URLSearchParams();
    if (date) query.set('date', date);
    if (force) query.set('force', force);

    const url = backendUrl(`/assistant/briefing/today${query.toString() ? `?${query.toString()}` : ''}`);
    const res = await fetch(url, {
      method: 'GET',
      headers: authHeaders(request),
    });
    const data = await res.json();
    return NextResponse.json(data, { status: res.status });
  } catch {
    return NextResponse.json(
      { success: false, error: { code: 'PROXY_ERROR', message: 'Failed to fetch daily briefing' } },
      { status: 502 }
    );
  }
}
