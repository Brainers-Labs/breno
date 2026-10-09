import { NextRequest, NextResponse } from 'next/server';

import { backendUrl, authHeaders } from '@/lib/server/backend';

// GET /api/knowledge/exports/{id}/download — stream the finished archive. The
// digest header is passed through so the browser can check what it saved.
export async function GET(request: NextRequest, props: { params: Promise<{ id: string }> }) {
  const { id } = await props.params;
  try {
    const response = await fetch(backendUrl(`/knowledge/exports/${encodeURIComponent(id)}/download`), {
      headers: authHeaders(request),
      cache: 'no-store',
    });

    if (!response.ok) {
      // 409 NOT_READY and 404 NOT_FOUND are JSON; pass them through so the
      // page can say which happened rather than showing a broken download.
      const errorJson = await response.json().catch(() => ({}));
      return NextResponse.json(errorJson, { status: response.status });
    }

    const bytes = await response.arrayBuffer();
    const headers: Record<string, string> = {
      'Content-Type': 'application/zip',
      'Content-Disposition':
        response.headers.get('Content-Disposition') || `attachment; filename="breno-export-${id}.zip"`,
    };
    const digest = response.headers.get('X-Export-SHA256');
    if (digest) headers['X-Export-SHA256'] = digest;

    return new NextResponse(bytes, { status: 200, headers });
  } catch {
    return NextResponse.json(
      { success: false, error: { code: 'PROXY_ERROR', message: 'Failed to download the export' } },
      { status: 502 }
    );
  }
}
