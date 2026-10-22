import { NextRequest, NextResponse } from 'next/server';

import { API_ORIGIN as API_BASE } from '@/lib/server/backend';

export async function POST(request: NextRequest) {
  try {
    const formData = await request.formData();
    const token = request.cookies.get('token')?.value || '';

    const headers: Record<string, string> = {};
    if (token) headers['Authorization'] = `Bearer ${token}`;

    const response = await fetch(`${API_BASE}/api/v1/documents/upload`, {
      method: 'POST',
      headers,
      body: formData,
    });

    const data = await response.json();
    const retryAfter = response.headers.get('Retry-After');
    return NextResponse.json(data, {
      status: response.status,
      headers: retryAfter ? { 'Retry-After': retryAfter } : undefined,
    });
  } catch (error) {
    return NextResponse.json(
      { success: false, error: { code: 'PROXY_ERROR', message: 'Failed to reach API' } },
      { status: 502 }
    );
  }
}
