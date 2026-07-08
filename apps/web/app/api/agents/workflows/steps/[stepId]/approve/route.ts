import { NextRequest, NextResponse } from 'next/server';

import { backendUrl, authHeaders } from '@/lib/server/backend';

export async function POST(
  request: NextRequest,
  props: { params: Promise<{ stepId: string }> }
) {
  try {
    const { stepId } = await props.params;
    const response = await fetch(backendUrl(`/agents/workflows/steps/${stepId}/approve`), {
      method: 'POST',
      headers: authHeaders(request),
    });
    const data = await response.json();
    return NextResponse.json(data, { status: response.status });
  } catch {
    return NextResponse.json(
      { success: false, error: { code: 'PROXY_ERROR', message: 'Failed to approve step' } },
      { status: 502 }
    );
  }
}
