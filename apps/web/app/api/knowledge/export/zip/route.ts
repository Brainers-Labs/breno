import { NextRequest, NextResponse } from 'next/server';

import { backendUrl, authHeaders } from '@/lib/server/backend';

// POST /api/knowledge/export/zip — return a portable Markdown ZIP archive.
export async function POST(request: NextRequest) {
  try {
    const body = await request.json().catch(() => ({}));
    const response = await fetch(backendUrl('/knowledge/export/zip'), {
      method: 'POST',
      headers: authHeaders(request),
      body: JSON.stringify(body ?? {}),
    });

    if (!response.ok) {
      const errorJson = await response.json().catch(() => ({}));
      return NextResponse.json(errorJson, { status: response.status });
    }

    const zipBuffer = await response.arrayBuffer();
    const disposition = response.headers.get('Content-Disposition') || 'attachment; filename="breno-brain-export.zip"';

    return new NextResponse(zipBuffer, {
      status: 200,
      headers: {
        'Content-Type': 'application/zip',
        'Content-Disposition': disposition,
      },
    });
  } catch {
    return NextResponse.json(
      { success: false, error: { code: 'PROXY_ERROR', message: 'Failed to export knowledge ZIP archive' } },
      { status: 502 }
    );
  }
}
