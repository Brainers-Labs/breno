import { NextRequest, NextResponse } from 'next/server';

import { backendUrl, authHeaders } from '@/lib/server/backend';

// POST /api/users/:id/transfer-ownership — the owner hands the workspace to
// another member (owner-only, enforced by the Go API).
export async function POST(request: NextRequest, props: { params: Promise<{ id: string }> }) {
  try {
    const { id } = await props.params;
    const response = await fetch(backendUrl(`/users/${encodeURIComponent(id)}/transfer-ownership`), {
      method: 'POST',
      headers: authHeaders(request),
    });
    const data = await response.json();
    return NextResponse.json(data, { status: response.status });
  } catch {
    return NextResponse.json(
      { success: false, error: { code: 'PROXY_ERROR', message: 'Failed to transfer ownership' } },
      { status: 502 }
    );
  }
}
