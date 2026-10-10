import { NextRequest, NextResponse } from 'next/server';

import {
  backendUrl,
  authHeaders,
  clearAuthCookie,
  clearRefreshCookie,
  clearEditionCookie,
} from '@/lib/server/backend';

// DELETE /api/me — erase your own account.
//
// The backend does the work (private items purged, workspace items kept with a
// null author, memberships ended, tokens and grants revoked, the user row
// anonymised) and answers with the deletion receipt. What is left for this
// route is the cookie: once the account is gone every token it holds is a
// credential for nobody, so the session ends here rather than on the next
// request that gets refused.
export async function DELETE(request: NextRequest) {
  try {
    const body = await request.text();
    const response = await fetch(backendUrl('/me'), {
      method: 'DELETE',
      headers: { ...authHeaders(request), 'Content-Type': 'application/json' },
      body: body || '{}',
      cache: 'no-store',
    });
    const data = await response.json().catch(() => ({}));
    const res = NextResponse.json(data, { status: response.status });
    if (response.ok) {
      clearAuthCookie(res);
      clearRefreshCookie(res);
      clearEditionCookie(res);
    }
    return res;
  } catch {
    return NextResponse.json(
      { success: false, error: { code: 'PROXY_ERROR', message: 'Failed to delete your account' } },
      { status: 502 }
    );
  }
}
