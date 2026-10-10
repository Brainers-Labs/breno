import { NextRequest, NextResponse } from 'next/server';

import { backendUrl, authHeaders } from '@/lib/server/backend';

// POST /api/me/data-export — "Download my data": a personal export job that
// also carries the caller's own account data (profile, sign-in history,
// sessions, notifications) as account.json. Member-callable on purpose:
// asking for a copy of your own data is not an administrative act.
export async function POST(request: NextRequest) {
  try {
    const response = await fetch(backendUrl('/me/data-export'), {
      method: 'POST',
      headers: authHeaders(request),
      cache: 'no-store',
    });
    const data = await response.json().catch(() => ({}));
    return NextResponse.json(data, { status: response.status });
  } catch {
    return NextResponse.json(
      { success: false, error: { code: 'PROXY_ERROR', message: 'Failed to start your data export' } },
      { status: 502 }
    );
  }
}
