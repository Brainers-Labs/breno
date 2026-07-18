import { NextRequest, NextResponse } from 'next/server';

import { backendUrl, authHeaders } from '@/lib/server/backend';

// POST /api/invitations/:token/accept — accept an email invitation.
export async function POST(request: NextRequest, props: { params: Promise<{ token: string }> }) {
  try {
    const { token } = await props.params;
    const response = await fetch(backendUrl(`/invitations/${token}/accept`), {
      method: 'POST',
      headers: authHeaders(request),
    });
    const data = await response.json();
    return NextResponse.json(data, { status: response.status });
  } catch {
    return NextResponse.json(
      { success: false, error: { code: 'PROXY_ERROR', message: 'Failed to accept invitation' } },
      { status: 502 }
    );
  }
}
