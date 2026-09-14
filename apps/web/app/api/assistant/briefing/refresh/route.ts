import { NextRequest, NextResponse } from 'next/server';
import { backendUrl, authHeaders } from '@/lib/server/backend';

export async function POST(request: NextRequest) {
  try {
    const res = await fetch(backendUrl('/assistant/briefing/refresh'), {
      method: 'POST',
      headers: authHeaders(request),
    });
    const data = await res.json();
    return NextResponse.json(data, { status: res.status });
  } catch {
    return NextResponse.json(
      { success: false, error: { code: 'PROXY_ERROR', message: 'Failed to refresh daily briefing' } },
      { status: 502 }
    );
  }
}
