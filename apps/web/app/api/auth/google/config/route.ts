import { NextRequest, NextResponse } from 'next/server';

import { backendUrl } from '@/lib/server/backend';

export async function GET(_request: NextRequest) {
  try {
    const response = await fetch(backendUrl('/auth/google/config'));
    const data = await response.json();
    return NextResponse.json(data, { status: response.status });
  } catch {
    // Google config being unreachable must not break the login/register page.
    return NextResponse.json({ success: true, data: { enabled: false } }, { status: 200 });
  }
}
