import { NextRequest, NextResponse } from 'next/server';
import { backendUrl, authHeaders } from '@/lib/server/backend';

export async function DELETE(
  request: NextRequest,
  { params }: { params: Promise<{ id: string }> }
) {
  try {
    const { id } = await params;
    const res = await fetch(backendUrl(`/calendar/events/${id}`), {
      method: 'DELETE',
      headers: authHeaders(request),
    });
    const data = await res.json();
    return NextResponse.json(data, { status: res.status });
  } catch {
    return NextResponse.json(
      { success: false, error: { code: 'PROXY_ERROR', message: 'Failed to delete calendar event' } },
      { status: 502 }
    );
  }
}
