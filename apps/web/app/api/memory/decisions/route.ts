import { NextRequest, NextResponse } from 'next/server';

import { backendUrl, authHeaders } from '@/lib/server/backend';

// Decision memory: every decision the organization recorded (by hand or
// extracted from a meeting), with its rationale, status and source.
export async function GET(request: NextRequest) {
  try {
    const response = await fetch(backendUrl('/intelligence/memory/decision'), {
      method: 'GET',
      headers: authHeaders(request),
    });
    const data = await response.json();
    return NextResponse.json(data, { status: response.status });
  } catch {
    return NextResponse.json(
      { success: false, error: { code: 'PROXY_ERROR', message: 'Failed to fetch decisions' } },
      { status: 502 }
    );
  }
}
