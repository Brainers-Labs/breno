import { NextRequest, NextResponse } from 'next/server';

import { API_ORIGIN as API_BASE } from '@/lib/server/backend';

// Public — the token itself is the credential, same shape as reset-password,
// so this works even without an active session in this browser.
export async function POST(request: NextRequest) {
  try {
    const body = await request.json();
    const response = await fetch(`${API_BASE}/api/v1/auth/verify-email`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(body),
    });
    const data = await response.json();
    return NextResponse.json(data, { status: response.status });
  } catch {
    return NextResponse.json(
      { success: false, error: { code: 'PROXY_ERROR', message: 'Email verification service unavailable' } },
      { status: 502 }
    );
  }
}
