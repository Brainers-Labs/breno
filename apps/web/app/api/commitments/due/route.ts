import { NextRequest, NextResponse } from 'next/server';
import { backendUrl, authHeaders } from '@/lib/server/backend';

export async function GET(request: NextRequest) {
  try {
    const horizon = request.nextUrl.searchParams.get('horizon') || '24h';
    const response = await fetch(backendUrl(`/commitments/due?horizon=${encodeURIComponent(horizon)}`), {
      method: 'GET',
      headers: authHeaders(request),
    });
    const data = await response.json();
    return NextResponse.json(data, { status: response.status });
  } catch {
    return NextResponse.json(
      { success: false, error: { code: 'PROXY_ERROR', message: 'Failed to list commitments' } },
      { status: 502 }
    );
  }
}
