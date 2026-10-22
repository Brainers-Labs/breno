import { NextRequest, NextResponse } from 'next/server';

import { backendUrl, authHeaders } from '@/lib/server/backend';

type Ctx = { params: Promise<{ id: string }> };

// GET /api/meetings/:id/analysis — the meeting's analysis (status and findings).
export async function GET(request: NextRequest, props: Ctx) {
  try {
    const { id } = await props.params;
    const response = await fetch(backendUrl(`/meetings/${id}/analysis`), {
      method: 'GET',
      headers: authHeaders(request),
    });
    const data = await response.json();
    return NextResponse.json(data, { status: response.status });
  } catch {
    return NextResponse.json(
      { success: false, error: { code: 'PROXY_ERROR', message: 'Failed to load the analysis' } },
      { status: 502 }
    );
  }
}

// POST /api/meetings/:id/analysis — start or re-run the analysis.
export async function POST(request: NextRequest, props: Ctx) {
  try {
    const { id } = await props.params;
    const response = await fetch(backendUrl(`/meetings/${id}/analysis`), {
      method: 'POST',
      headers: authHeaders(request),
    });
    const data = await response.json();
    return NextResponse.json(data, { status: response.status });
  } catch {
    return NextResponse.json(
      { success: false, error: { code: 'PROXY_ERROR', message: 'Failed to start the analysis' } },
      { status: 502 }
    );
  }
}
