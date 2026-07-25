import { NextRequest, NextResponse } from 'next/server';

import { backendUrl, authHeaders } from '@/lib/server/backend';

// Every param the admin audit page can send: page/per_page pagination plus
// the search/actor/action/outcome/date_from/date_to filters. Forwarding only
// `limit` here (as this route used to) silently drops all of them, so the
// page's filter/search/pagination UI would look functional but never affect
// the actual results.
const FORWARDED_PARAMS = [
  'page', 'per_page', 'limit', 'search', 'actor', 'action', 'outcome', 'date_from', 'date_to',
];

export async function GET(request: NextRequest) {
  try {
    const { searchParams } = new URL(request.url);
    const forwarded = new URLSearchParams();
    for (const key of FORWARDED_PARAMS) {
      const val = searchParams.get(key);
      if (val) forwarded.set(key, val);
    }
    const response = await fetch(backendUrl(`/audit?${forwarded}`), {
      method: 'GET',
      headers: authHeaders(request),
    });
    const data = await response.json();
    return NextResponse.json(data, { status: response.status });
  } catch {
    return NextResponse.json(
      { success: false, error: { code: 'PROXY_ERROR', message: 'Failed to fetch audit trails' } },
      { status: 502 }
    );
  }
}
