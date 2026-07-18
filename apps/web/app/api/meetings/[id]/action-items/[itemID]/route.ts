import { NextRequest, NextResponse } from 'next/server';

import { backendUrl, authHeaders } from '@/lib/server/backend';

// PATCH /api/meetings/:id/action-items/:itemID — toggle an action item.
export async function PATCH(
  request: NextRequest,
  props: { params: Promise<{ id: string; itemID: string }> }
) {
  try {
    const { id, itemID } = await props.params;
    const body = await request.json();
    const response = await fetch(backendUrl(`/meetings/${id}/action-items/${itemID}`), {
      method: 'PATCH',
      headers: authHeaders(request),
      body: JSON.stringify(body),
    });
    const data = await response.json();
    return NextResponse.json(data, { status: response.status });
  } catch {
    return NextResponse.json(
      { success: false, error: { code: 'PROXY_ERROR', message: 'Failed to update action item' } },
      { status: 502 }
    );
  }
}
