import { NextRequest, NextResponse } from 'next/server';

import { backendUrl, authHeaders } from '@/lib/server/backend';

// GET /api/meetings — the org's meetings (summaries).
export async function GET(request: NextRequest) {
  try {
    const response = await fetch(backendUrl('/meetings'), {
      method: 'GET',
      headers: authHeaders(request),
    });
    const data = await response.json();
    return NextResponse.json(data, { status: response.status });
  } catch {
    return NextResponse.json(
      { success: false, error: { code: 'PROXY_ERROR', message: 'Failed to list meetings' } },
      { status: 502 }
    );
  }
}

// POST /api/meetings — create minutes from a transcript (JSON) or audio (multipart).
export async function POST(request: NextRequest) {
  try {
    const token = request.cookies.get('token')?.value || '';
    const contentType = request.headers.get('content-type') || '';

    let response: Response;
    if (contentType.includes('multipart/form-data')) {
      // Forward the audio upload as-is; fetch sets the multipart boundary.
      const form = await request.formData();
      response = await fetch(backendUrl('/meetings'), {
        method: 'POST',
        headers: { Authorization: `Bearer ${token}` },
        body: form,
      });
    } else {
      const body = await request.json();
      response = await fetch(backendUrl('/meetings'), {
        method: 'POST',
        headers: authHeaders(request),
        body: JSON.stringify(body),
      });
    }
    const data = await response.json();
    return NextResponse.json(data, { status: response.status });
  } catch {
    return NextResponse.json(
      { success: false, error: { code: 'PROXY_ERROR', message: 'Failed to create meeting' } },
      { status: 502 }
    );
  }
}
