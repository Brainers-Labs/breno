import { NextRequest, NextResponse } from 'next/server';

import { backendUrl, authHeaders } from '@/lib/server/backend';

// GET /api/meetings/:id/analysis/export — the findings as a CSV download.
export async function GET(request: NextRequest, props: { params: Promise<{ id: string }> }) {
  try {
    const { id } = await props.params;
    const response = await fetch(backendUrl(`/meetings/${id}/analysis/export.csv`), {
      method: 'GET',
      headers: authHeaders(request),
    });
    if (!response.ok) {
      const data = await response.json().catch(() => ({}));
      return NextResponse.json(data, { status: response.status });
    }
    return new NextResponse(response.body, {
      status: 200,
      headers: {
        'Content-Type': 'text/csv; charset=utf-8',
        'Content-Disposition': response.headers.get('Content-Disposition') || 'attachment; filename="meeting-analysis.csv"',
      },
    });
  } catch {
    return NextResponse.json(
      { success: false, error: { code: 'PROXY_ERROR', message: 'Failed to export the analysis' } },
      { status: 502 }
    );
  }
}
