import { NextRequest, NextResponse } from 'next/server';

import { backendUrl, authHeaders } from '@/lib/server/backend';

// DELETE /api/organizations/invitations/:id — revoke an invitation (admin).
export async function DELETE(request: NextRequest, props: { params: Promise<{ id: string }> }) {
  try {
    const { id } = await props.params;
    const response = await fetch(backendUrl(`/organizations/invitations/${id}`), {
      method: 'DELETE',
      headers: authHeaders(request),
    });
    const data = await response.json();
    return NextResponse.json(data, { status: response.status });
  } catch {
    return NextResponse.json(
      { success: false, error: { code: 'PROXY_ERROR', message: 'Failed to revoke invitation' } },
      { status: 502 }
    );
  }
}
