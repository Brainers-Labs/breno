import { NextRequest, NextResponse } from 'next/server';

import { backendUrl, authHeaders } from '@/lib/server/backend';

export async function POST(request: NextRequest) {
  try {
    const response = await fetch(backendUrl('/auth/resend-verification'), {
      method: 'POST',
      headers: authHeaders(request),
    });
    const data = await response.json();
    return NextResponse.json(data, { status: response.status });
  } catch {
    return NextResponse.json(
      { success: false, error: { code: 'PROXY_ERROR', message: 'Could not resend verification email' } },
      { status: 502 }
    );
  }
}
