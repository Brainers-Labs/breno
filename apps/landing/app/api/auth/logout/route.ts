import { NextResponse, type NextRequest } from "next/server";

import {
  authHeaders,
  backendUrl,
  clearAuthCookie,
  clearEditionCookie,
  clearRefreshCookie,
  refreshTokenFromRequest,
} from "@/lib/server/backend";

/**
 * Ends the session. The backend call is best-effort — if the API is
 * unreachable the local cookies are still cleared, because leaving a stale
 * session in the browser after the visitor asked to sign out is the worse
 * failure.
 */
export async function POST(request: NextRequest) {
  const refreshToken = refreshTokenFromRequest(request);

  try {
    await fetch(backendUrl("/auth/logout"), {
      method: "POST",
      headers: authHeaders(request),
      body: JSON.stringify(refreshToken ? { refresh_token: refreshToken } : {}),
      cache: "no-store",
    });
  } catch {
    // Intentionally ignored — see above.
  }

  const res = NextResponse.json({ success: true }, { status: 200 });
  clearAuthCookie(res);
  clearRefreshCookie(res);
  clearEditionCookie(res);
  return res;
}
