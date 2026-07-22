import { NextRequest, NextResponse } from 'next/server';

import { backendUrl, authHeaders } from '@/lib/server/backend';

// Streams a generated task file (e.g. ReportAgent's .docx) straight through —
// unlike every other agents/* route this must NOT parse the body as JSON,
// since a successful response here is raw file bytes with a Content-
// Disposition header the browser needs to trigger a real download.
export async function GET(
  request: NextRequest,
  props: { params: Promise<{ id: string }> }
) {
  try {
    const { id } = await props.params;
    const response = await fetch(backendUrl(`/agents/tasks/${id}/download`), {
      headers: authHeaders(request),
    });

    if (!response.ok) {
      const data = await response.json().catch(() => null);
      return NextResponse.json(
        data ?? { success: false, error: { code: 'DOWNLOAD_FAILED', message: 'Failed to download the file' } },
        { status: response.status }
      );
    }

    const headers = new Headers();
    const contentType = response.headers.get('content-type');
    const contentDisposition = response.headers.get('content-disposition');
    if (contentType) headers.set('Content-Type', contentType);
    if (contentDisposition) headers.set('Content-Disposition', contentDisposition);

    return new NextResponse(response.body, { status: response.status, headers });
  } catch {
    return NextResponse.json(
      { success: false, error: { code: 'PROXY_ERROR', message: 'Failed to reach the API' } },
      { status: 502 }
    );
  }
}
