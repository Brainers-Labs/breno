import { NextRequest, NextResponse } from 'next/server';

import { API_ORIGIN as API_BASE } from '@/lib/server/backend';

export async function DELETE(
  request: NextRequest,
  props: { params: Promise<{ id: string; target_id: string }> }
) {
  try {
    const { id, target_id } = await props.params;
    const token = request.cookies.get('token')?.value || '';
    const response = await fetch(`${API_BASE}/api/v1/documents/${id}/links/${target_id}`, {
      method: 'DELETE',
      headers: { ...(token ? { 'Authorization': `Bearer ${token}` } : {}) },
    });
    const data = await response.json();
    return NextResponse.json(data, { status: response.status });
  } catch {
    return NextResponse.json(
      { success: false, error: { code: 'PROXY_ERROR', message: 'Failed to reach API' } },
      { status: 502 }
    );
  }
}
