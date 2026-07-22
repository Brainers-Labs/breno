import { NextRequest, NextResponse } from 'next/server';

import { backendUrl, authHeaders } from '@/lib/server/backend';

// POST /api/profile/card-tour-complete — marks the library-item (card
// detail page) tour seen, independent of the main onboarding tour.
export async function POST(request: NextRequest) {
  try {
    const response = await fetch(backendUrl('/me/card-tour-complete'), {
      method: 'POST',
      headers: authHeaders(request),
    });
    const data = await response.json();
    return NextResponse.json(data, { status: response.status });
  } catch {
    return NextResponse.json(
      { success: false, error: { code: 'PROXY_ERROR', message: 'Failed to update card tour status' } },
      { status: 502 }
    );
  }
}
