import { NextRequest, NextResponse } from 'next/server';

import { API_ORIGIN as API_BASE } from '@/lib/server/backend';

// Public — no cookie/auth forwarded. Mirrors the backend's own
// unauthenticated /documents/shared/{token} route (migration 058 + bootstrap.go).
export async function GET(
  request: NextRequest,
  props: { params: Promise<{ token: string }> }
) {
  try {
    const { token } = await props.params;
    const response = await fetch(`${API_BASE}/api/v1/documents/shared/${token}`, { cache: 'no-store' });
    const data = await response.json();
    return NextResponse.json(data, { status: response.status });
  } catch {
    return NextResponse.json(
      { success: false, error: { code: 'PROXY_ERROR', message: 'Failed to reach API' } },
      { status: 502 }
    );
  }
}
