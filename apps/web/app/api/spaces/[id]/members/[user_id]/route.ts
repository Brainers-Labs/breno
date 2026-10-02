import { NextRequest, NextResponse } from 'next/server';

import { backendUrl, authHeaders } from '@/lib/server/backend';

export async function DELETE(request: NextRequest, { params }: { params: Promise<{ id: string; user_id: string }> }) {
  const { id, user_id } = await params;
  try {
    const response = await fetch(backendUrl(`/spaces/${encodeURIComponent(id)}/members/${encodeURIComponent(user_id)}`), {
      method: 'DELETE',
      headers: authHeaders(request),
    });
    const data = await response.json();
    return NextResponse.json(data, { status: response.status });
  } catch {
    return NextResponse.json(
      { success: false, error: { code: 'PROXY_ERROR', message: 'Failed to remove space member' } },
      { status: 502 }
    );
  }
}
