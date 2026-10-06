import { NextRequest, NextResponse } from 'next/server';

import { backendUrl, authHeaders } from '@/lib/server/backend';

// Accepted upload formats, the per-file size limit, and which provider-backed
// formats (audio, images, scanned PDFs) this server can currently read.
export async function GET(request: NextRequest) {
  try {
    const res = await fetch(backendUrl('/documents/upload/limits'), {
      headers: authHeaders(request),
      cache: 'no-store',
    });
    return NextResponse.json(await res.json(), { status: res.status });
  } catch {
    return NextResponse.json(
      { success: false, error: { code: 'PROXY_ERROR', message: 'Failed to reach API' } },
      { status: 502 }
    );
  }
}
