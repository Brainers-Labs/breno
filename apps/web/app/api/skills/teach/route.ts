import { NextRequest, NextResponse } from 'next/server';
import { backendUrl, authHeaders } from '@/lib/server/backend';
import { forward } from '@/lib/server/proxy';

// POST /api/skills/teach — a demonstration: JSON notes, or a multipart
// upload with a recording (forwarded as-is; fetch sets the boundary).
export async function POST(request: NextRequest) {
  const contentType = request.headers.get('content-type') || '';
  if (!contentType.includes('multipart/form-data')) {
    return forward(request, '/skills/teach', 'POST', 'Failed to start teaching');
  }
  try {
    const form = await request.formData();
    const headers = authHeaders(request);
    delete headers['Content-Type'];
    const response = await fetch(backendUrl('/skills/teach'), { method: 'POST', headers, body: form });
    const data = await response.json().catch(() => ({ success: false, error: { code: 'BAD_GATEWAY', message: 'Failed to start teaching' } }));
    return NextResponse.json(data, { status: response.status });
  } catch {
    return NextResponse.json({ success: false, error: { code: 'PROXY_ERROR', message: 'Failed to upload the recording' } }, { status: 502 });
  }
}
