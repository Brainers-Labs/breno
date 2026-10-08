import { NextResponse, type NextRequest } from "next/server";

import { authHeaders, backendUrl } from "@/lib/server/backend";

/**
 * Session probe. Middleware uses the `token` cookie to decide whether a
 * visitor already has a session; this route is what can confirm the token is
 * still *valid* against the API rather than merely present.
 */
export async function GET(request: NextRequest) {
  if (!request.cookies.get("token")?.value) {
    return NextResponse.json(
      { success: false, error: { code: "UNAUTHENTICATED", message: "No session." } },
      { status: 401 }
    );
  }

  try {
    const response = await fetch(backendUrl("/me"), {
      headers: authHeaders(request),
      cache: "no-store",
    });
    const data = await response.json().catch(() => null);
    return NextResponse.json(data ?? { success: false }, { status: response.status });
  } catch {
    return NextResponse.json(
      {
        success: false,
        error: { code: "PROXY_ERROR", message: "Could not reach the authentication service." },
      },
      { status: 502 }
    );
  }
}
