import { NextRequest, NextResponse } from 'next/server';

import { backendUrl, authHeaders } from '@/lib/server/backend';

// POST /api/profile/onboarding-complete — marks the feature tour seen so it
// never shows again for this user, on any device.
export async function POST(request: NextRequest) {
  try {
    const response = await fetch(backendUrl('/me/onboarding-complete'), {
      method: 'POST',
      headers: authHeaders(request),
    });
    const data = await response.json();
    return NextResponse.json(data, { status: response.status });
  } catch {
    return NextResponse.json(
      { success: false, error: { code: 'PROXY_ERROR', message: 'Failed to update onboarding status' } },
      { status: 502 }
    );
  }
}
