import { NextRequest, NextResponse } from 'next/server';

import { API_ORIGIN as API_BASE } from '@/lib/server/backend';

// A short AI explanation for one answered question — independent of and
// additional to /review's deterministic SM-2 grading.
export async function POST(
  request: NextRequest,
  props: { params: Promise<{ qid: string }> }
) {
  try {
    const { qid } = await props.params;
    const token = request.cookies.get('token')?.value || '';
    const response = await fetch(`${API_BASE}/api/v1/quiz/questions/${qid}/coach`, {
      method: 'POST',
      headers: {
        'Content-Type': 'application/json',
        ...(token ? { Authorization: `Bearer ${token}` } : {}),
      },
      body: await request.text(),
    });
    const data = await response.json();
    return NextResponse.json(data, { status: response.status });
  } catch {
    return NextResponse.json(
      { success: false, error: { code: 'PROXY_ERROR', message: 'Failed to reach API' } },
      { status: 502 }
    );
  }
}
