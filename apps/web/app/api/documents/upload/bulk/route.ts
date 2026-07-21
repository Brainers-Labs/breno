import { NextRequest, NextResponse } from 'next/server';

import { API_ORIGIN as API_BASE } from '@/lib/server/backend';

// Bulk Markdown import: repeated 'files' fields (.md/.markdown/.txt) or one
// .zip of them. Mirrors the single-upload proxy — multipart passes through
// untouched, so no Content-Type header of our own (fetch derives the
// boundary from the FormData).
export async function POST(request: NextRequest) {
  try {
    const formData = await request.formData();
    const token = request.cookies.get('token')?.value || '';

    const headers: Record<string, string> = {};
    if (token) headers['Authorization'] = `Bearer ${token}`;

    const response = await fetch(`${API_BASE}/api/v1/documents/upload/bulk`, {
      method: 'POST',
      headers,
      body: formData,
    });

    const data = await response.json();
    return NextResponse.json(data, { status: response.status });
  } catch (error) {
    return NextResponse.json(
      { success: false, error: { code: 'PROXY_ERROR', message: 'Failed to reach API' } },
      { status: 502 }
    );
  }
}
